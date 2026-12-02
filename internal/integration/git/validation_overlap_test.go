package git

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/agentservice"
	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/integration/workspace"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
	"radar/internal/workspacelease"
)

func TestGitValidationAllowsUnrelatedRecovery(t *testing.T) {
	for _, mode := range []integration.CleanupMode{integration.CleanupSafe, integration.CleanupConfirmed, integration.CleanupExpired} {
		for _, service := range []bool{false, true} {
			for _, entry := range []string{"open", "create-existing"} {
				for _, phase := range []string{"validation", "validation-result"} {
					t.Run(fmt.Sprintf("mode=%d/service=%t/%s/%s", mode, service, entry, phase), func(t *testing.T) {
						f := newCleanupExpiryFixture(t, "feature")
						t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
						t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
						target := f.preview(t, mode)
						other := addMemberRecoveryWorkspace(t, f)
						unblock, bin, _ := pauseRemovalGit(t, phase)
						result := startRemovalCleanup(t, f, target, mode, service, bin, unblock)
						runner := &memberRecoveryRunner{}
						recovered, recoveryDone := make(chan error, 1), make(chan struct{})
						go func() {
							var err error
							if entry == "open" {
								_, err = workspace.OpenRegisteredWorkspace(f.ctx, runner, other.Path, true)
							} else {
								_, err = workspace.Create(f.ctx, runner, workspace.CreateOptions{WorkspaceRoot: f.root, TaskLinkingKey: other.NoteKey(), Switch: true})
							}
							recovered <- err
							close(recoveryDone)
						}()
						t.Cleanup(func() { unblock(); <-recoveryDone })
						select {
						case err := <-recovered:
							if err != nil {
								t.Fatal("recovery fixture failed", err)
							}
						case <-time.After(3 * time.Second):
							unblock()
							<-recoveryDone
							if err := <-recovered; err != nil {
								t.Fatal("recovery fixture failed after release", err)
							}
							t.Fatal("unrelated recovery stalled in actual Git member identity validation subprocess")
						}
						if calls := strings.Join(runner.calls, "\n"); !strings.Contains(calls, "tmux new-session") || !strings.Contains(calls, "tmux switch-client") {
							t.Fatal("missing recovery effects", calls)
						}
						unblock()
						if err := <-result; err != nil {
							t.Fatal(err)
						}
						f.assertRemoved(t)
						assertGitOwnerPathsReleased(t, f)
						registry, err := workspacegroup.Load(f.root)
						if _, found := workspacegroup.FindByID(registry, other.ID); err != nil || !found {
							t.Fatal("unrelated registration lost", err)
						}
					})
				}
			}
		}
	}
}

func TestGitValidationRevalidatesNativeBoundaries(t *testing.T) {
	for _, phase := range []string{"validation", "validation-result"} {
		for _, service := range []bool{false, true} {
			for _, kind := range []string{"unrelated-update", "owner", "member", "note", "configured-root", "cancelled", "agent-appeared", "new-reference"} {
				t.Run(fmt.Sprintf("%s/service=%t/%s", phase, service, kind), func(t *testing.T) {
					f := newCleanupExpiryFixture(t, "feature")
					t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
					t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
					ctx, cancel := context.WithCancel(f.ctx)
					defer cancel()
					f.ctx = ctx
					target := f.preview(t, integration.CleanupConfirmed)
					unblock, bin, real := pauseRemovalGit(t, phase)
					laterCalls := 0
					later := ownerAdmissionProbe{run: func() error { laterCalls++; return nil }}
					result := startRemovalCleanup(t, f, target, integration.CleanupConfirmed, service, bin, unblock, later)
					if kind == "configured-root" {
						config := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "radar", "config.yaml")
						if err := os.WriteFile(config, fmt.Appendf(nil, "workspace: {root_dir: %q}\n", filepath.Join(f.home, "changed-root")), 0600); err != nil {
							t.Fatal(err)
						}
					} else if kind == "cancelled" {
						cancel()
					} else if kind == "agent-appeared" {
						dir := filepath.Join(os.Getenv("RADAR_AGENT_ROOT"), "fixture")
						if err := os.MkdirAll(dir, 0700); err != nil {
							t.Fatal(err)
						}
						data, err := json.Marshal(agentservice.Registration{Version: 1, ID: "fixture", Workspace: protocol.AgentWorkspaceBinding{ID: f.group.ID, Path: f.group.Path, Mode: "local"}})
						if err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(filepath.Join(dir, "registration.json"), data, 0600); err != nil {
							t.Fatal(err)
						}
					} else if err := workspacegroup.WithNoteLock(f.root, func() error {
						return workspacegroup.Update(f.root, func(r *workspacegroup.Registry) error {
							switch kind {
							case "owner":
								r.Workspaces[0].Name = "changed"
							case "member":
								r.Workspaces[0].Members[0].SetupScheduled = true
							case "note":
								r.Workspaces[0].NotePath = filepath.Join(f.home, "changed.md")
							case "unrelated-update", "new-reference":
								path := filepath.Join(f.root, "other")
								other := workspacegroup.Workspace{ID: workspacegroup.ID(path), Name: "other", Path: path}
								if kind == "new-reference" {
									other.NotePath = filepath.Join(f.path, "README.md")
								}
								r.Workspaces = append(r.Workspaces, other)
							}
							return nil
						})
					}); err != nil {
						t.Fatal(err)
					}
					registryBefore, err := os.ReadFile(workspacegroup.Path(f.root))
					if err != nil {
						t.Fatal(err)
					}
					unblock()
					err = <-result
					if kind == "unrelated-update" {
						if err != nil || service && laterCalls != 1 {
							t.Fatal("unrelated metadata blocked native removal", err, laterCalls)
						}
						f.assertRemoved(t)
						r, err := workspacegroup.Load(f.root)
						other, found := workspacegroup.FindByID(r, workspacegroup.ID(filepath.Join(f.root, "other")))
						if err != nil || len(r.Workspaces) != 2 || !found || other.Name != "other" {
							t.Fatal("unrelated registry update lost", r, err)
						}
					} else {
						if err == nil || laterCalls != 0 {
							t.Fatal("drift reported success or reached later provider", err, laterCalls)
						}
						after, e := os.ReadFile(workspacegroup.Path(f.root))
						if e != nil || string(after) != string(registryBefore) {
							t.Fatal("drift discarded or overwrote member registration", e)
						}
					}
					calls, err := os.ReadFile(filepath.Join(bin, "calls"))
					if err != nil {
						t.Fatal(err)
					}
					removes, deletes := strings.Count(string(calls), "worktree remove "), strings.Count(string(calls), "update-ref -d ")
					wantRemoves, wantDeletes := 1, 1
					if kind != "unrelated-update" {
						if phase == "validation" || phase == "validation-result" {
							wantRemoves = 0
						}
						if phase != "branch-result" {
							wantDeletes = 0
						}
					}
					if removes != wantRemoves || deletes != wantDeletes {
						t.Fatalf("unsafe effect/retry counts = %d/%d, want %d/%d: %s", removes, deletes, wantRemoves, wantDeletes, calls)
					}
					// Use native Git directly, not the paused wrapper or cancelled
					// context, to inspect which branch outcome actually occurred.
					cmd := exec.Command(real, "show-ref", "--verify", "--quiet", "refs/heads/feature")
					cmd.Dir = f.repo
					if err := cmd.Run(); (err != nil) != (wantDeletes == 1) {
						t.Fatal("branch outcome does not match native effects", err)
					}
					assertGitOwnerPathsReleased(t, f)
				})
			}
		}
	}
}

func TestGitValidationRejectsChangedAdministration(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, phase := range []string{"validation", "validation-result"} {
			for _, kind := range []string{"HEAD-content", "HEAD-replaced", "commondir-content", "commondir-replaced", "gitdir-content", "gitdir-replaced", "admin-replaced", "locked", "HEAD-symlink", "HEAD-large"} {
				t.Run(fmt.Sprintf("service=%t/%s/%s", service, phase, kind), func(t *testing.T) {
					f := newCleanupExpiryFixture(t, "feature")
					target := f.preview(t, integration.CleanupConfirmed)
					dir, err := gitOutput(f.ctx, f.path, "rev-parse", "--path-format=absolute", "--git-dir")
					if err != nil {
						t.Fatal(err)
					}
					dir = strings.TrimSpace(dir)
					unblock, bin, real := pauseRemovalGit(t, phase)
					result := startRemovalCleanup(t, f, target, integration.CleanupConfirmed, service, bin, unblock)
					switch kind {
					case "admin-replaced":
						if err := os.Rename(dir, dir+"-original"); err != nil {
							t.Fatal(err)
						}
						if err := os.MkdirAll(dir, 0755); err != nil {
							t.Fatal(err)
						}
						for _, name := range []string{"HEAD", "commondir", "gitdir"} {
							data, err := os.ReadFile(filepath.Join(dir+"-original", name))
							if err != nil {
								t.Fatal(err)
							}
							if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
								t.Fatal(err)
							}
						}
					case "locked":
						if err := os.WriteFile(filepath.Join(dir, "locked"), []byte("appeared\n"), 0600); err != nil {
							t.Fatal(err)
						}
					default:
						name, change, _ := strings.Cut(kind, "-")
						path := filepath.Join(dir, name)
						data, err := os.ReadFile(path)
						if err != nil {
							t.Fatal(err)
						}
						switch change {
						case "content":
							data = []byte("changed\n")
						case "replaced":
							if err := os.Rename(path, path+"-original"); err != nil {
								t.Fatal(err)
							}
						case "large":
							data = []byte(strings.Repeat("x", 4097))
						case "symlink":
							if err := os.Rename(path, path+"-original"); err != nil {
								t.Fatal(err)
							}
							if err := os.Symlink(path+"-original", path); err != nil {
								t.Fatal(err)
							}
						}
						if change != "symlink" {
							if err := os.WriteFile(path, data, 0600); err != nil {
								t.Fatal(err)
							}
						}
					}
					before, err := os.ReadFile(workspacegroup.Path(f.root))
					if err != nil {
						t.Fatal(err)
					}
					unblock()
					if err := <-result; err == nil {
						t.Fatal("changed Git administration authorized cleanup")
					}
					assertNoMemberDeletion(t, filepath.Join(bin, "calls"))
					after, err := os.ReadFile(workspacegroup.Path(f.root))
					if err != nil || string(after) != string(before) {
						t.Fatal("refusal changed registry", err)
					}
					if _, err := os.Lstat(f.path); err != nil {
						t.Fatal("identity validation removed member", err)
					}
					cmd := exec.Command(real, "show-ref", "--verify", "--quiet", "refs/heads/feature")
					cmd.Dir = f.repo
					if err := cmd.Run(); err != nil {
						t.Fatal("identity validation removed branch", err)
					}
					assertGitOwnerPathsReleased(t, f)
				})
			}
		}
	}
}

func TestGitValidationRetainsMatchingRecoveryAdmission(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, phase := range []string{"validation", "validation-result"} {
			for _, entry := range []string{"open", "create-existing"} {
				t.Run(fmt.Sprintf("service=%t/%s/%s", service, phase, entry), func(t *testing.T) {
					f := newCleanupExpiryFixture(t, "feature")
					t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
					t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
					f.group.TaskLinkingKey = "obsidian:task:cleanup"
					f.group.SessionName = "cleanup-session"
					f.group.NotePath = filepath.Join(f.home, "owner.md")
					if err := os.WriteFile(f.group.NotePath, []byte("canonical owner\n"), 0600); err != nil {
						t.Fatal(err)
					}
					f.save(t)
					target := f.preview(t, integration.CleanupConfirmed)
					unblock, bin, _ := pauseRemovalGit(t, phase)
					result := startRemovalCleanup(t, f, target, integration.CleanupConfirmed, service, bin, unblock)
					runner := &memberRecoveryRunner{}
					var err error
					if entry == "open" {
						_, err = workspace.OpenRegisteredWorkspace(f.ctx, runner, f.group.Path, true)
					} else {
						_, err = workspace.Create(f.ctx, runner, workspace.CreateOptions{WorkspaceRoot: f.root, TaskLinkingKey: f.group.NoteKey(), Switch: true})
					}
					if err == nil || !strings.Contains(err.Error(), "in use by another operation") || len(runner.calls) != 0 {
						t.Fatal("matching recovery bypassed retained admission", err, runner.calls)
					}
					alias := filepath.Join(f.home, "anchor-alias")
					if err := os.Symlink(f.group.Path, alias); err != nil {
						t.Fatal(err)
					}
					for _, path := range []string{f.group.Path, alias, f.path} {
						if release, err := workspacelease.Acquire(path, false); err == nil {
							release()
							t.Fatal("canonical owner/member admission dropped", path)
						}
					}
					if release, err := workspacelease.AcquireReferences(f.ctx, filepath.Join(f.path, "note.md")); err == nil {
						release()
						t.Fatal("protected reference admission dropped")
					}
					unblock()
					if err := <-result; err != nil {
						t.Fatal(err)
					}
					f.assertRemoved(t)
					assertGitOwnerPathsReleased(t, f)
					if got, err := os.ReadFile(f.group.NotePath); err != nil || string(got) != "canonical owner\n" {
						t.Fatal("canonical note changed", err)
					}
				})
			}
		}
	}
}

func TestGitValidationNativeReadFailuresHaveNoEffects(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, kind := range []string{"error", "false-toplevel", "false-branch", "false-gitdir"} {
			t.Run(fmt.Sprintf("service=%t/%s", service, kind), func(t *testing.T) {
				f := newCleanupExpiryFixture(t, "feature")
				target := f.preview(t, integration.CleanupConfirmed)
				before, head := f.snapshot(t)
				real, err := exec.LookPath("git")
				if err != nil {
					t.Fatal(err)
				}
				pattern, action := "'rev-parse --show-toplevel'", "exit 23"
				switch kind {
				case "false-toplevel":
					action = "printf '/different\\n'; exit 0"
				case "false-branch":
					pattern = "'symbolic-ref --quiet --short HEAD'"
					action = "printf 'different\\n'; exit 0"
				case "false-gitdir":
					pattern = "'rev-parse --path-format=absolute --git-dir'"
					action = "printf '/different\\n'; exit 0"
				}
				bin := t.TempDir()
				script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\ncase \"$*\" in %s) %s;; esac\nexec %q \"$@\"\n", filepath.Join(bin, "calls"), pattern, action, real)
				if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				laterCalls := 0
				if service {
					later := ownerAdmissionProbe{run: func() error { laterCalls++; return nil }}
					_, err = cleanup.New([]integration.CleanupProvider{Source{}, later}).Execute(f.ctx, protocol.CleanupPreview{Targets: []protocol.CleanupTarget{target, {Source: later.Descriptor().Name}}}, cleanup.ExecuteOptions{Mode: integration.CleanupConfirmed})
				} else {
					_, err = (Source{}).Cleanup(f.ctx, integration.CleanupRequest{Target: target, Mode: integration.CleanupConfirmed})
				}
				if err == nil || laterCalls != 0 {
					t.Fatal("identity read failure reached deletion/later provider", err, laterCalls)
				}
				assertNoMemberDeletion(t, filepath.Join(bin, "calls"))
				f.assertPreserved(t, before, head)
				assertGitOwnerPathsReleased(t, f)
			})
		}
	}
}
