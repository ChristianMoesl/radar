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

func TestPendingGitRemovalAllowsUnrelatedRecovery(t *testing.T) {
	for _, mode := range []integration.CleanupMode{integration.CleanupSafe, integration.CleanupConfirmed} {
		for _, service := range []bool{false, true} {
			for _, entry := range []string{"open", "create-existing"} {
				for _, phase := range []string{"status", "remove"} {
					t.Run(fmt.Sprintf("mode=%d/service=%t/%s/%s", mode, service, entry, phase), func(t *testing.T) {
						f := newCleanupExpiryFixture(t, "feature")
						t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
						t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
						f.group.Members = nil
						f.save(t)
						head := f.branchHead(t)
						target := protocol.CleanupTarget{Source: "git", Kind: "worktree", Path: f.path}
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
							t.Fatal("unrelated recovery stalled in actual pending Git native subprocess")
						}
						if calls := strings.Join(runner.calls, "\n"); !strings.Contains(calls, "tmux new-session") || !strings.Contains(calls, "tmux switch-client") {
							t.Fatal("missing recovery effects", calls)
						}
						unblock()
						if err := <-result; err != nil {
							t.Fatal(err)
						}
						f.assertRemoved(t)
						if got := f.branchHead(t); got != head {
							t.Fatal("unregistered branch changed", got, head)
						}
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

func TestPendingGitRemovalRevalidatesNativeBoundaries(t *testing.T) {
	for _, phase := range []string{"validation", "status", "remove-result"} {
		for _, service := range []bool{false, true} {
			for _, kind := range []string{"unrelated-update", "owner", "member", "note", "configured-root", "cancelled", "agent-appeared"} {
				t.Run(fmt.Sprintf("%s/service=%t/%s", phase, service, kind), func(t *testing.T) {
					f := newCleanupExpiryFixture(t, "feature")
					t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
					t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
					ctx, cancel := context.WithCancel(f.ctx)
					defer cancel()
					f.ctx = ctx
					member := f.group.Members[0]
					f.group.Members = nil
					f.save(t)
					target := protocol.CleanupTarget{Source: "git", Kind: "worktree", Path: f.path}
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
								r.Workspaces[0].Members = []workspacegroup.Member{member}
							case "note":
								r.Workspaces[0].NotePath = filepath.Join(f.home, "changed.md")
							case "unrelated-update":
								path := filepath.Join(f.root, "other")
								other := workspacegroup.Workspace{ID: workspacegroup.ID(path), Name: "other", Path: path}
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
					wantRemoves, wantDeletes := 1, 0
					if kind != "unrelated-update" {
						if phase != "remove-result" {
							wantRemoves = 0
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

func TestPendingGitRemovalRejectsChangedFilesystemBinding(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, kind := range []string{"root", "anchor", "member", "member-symlink", "repository", "repository-git", "git-pointer", "large-pointer"} {
			t.Run(fmt.Sprintf("service=%t/%s", service, kind), func(t *testing.T) {
				f := newCleanupExpiryFixture(t, "feature")
				t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
				t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
				f.group.Members = nil
				f.save(t)
				target := protocol.CleanupTarget{Source: "git", Kind: "worktree", Path: f.path}
				unblock, bin, _ := pauseRemovalGit(t, "status")
				result := startRemovalCleanup(t, f, target, integration.CleanupConfirmed, service, bin, unblock)
				if kind == "git-pointer" || kind == "large-pointer" {
					data := []byte("gitdir: /unavailable\n")
					if kind == "large-pointer" {
						data = []byte(strings.Repeat("x", 4097))
					}
					if err := os.WriteFile(filepath.Join(f.path, ".git"), data, 0600); err != nil {
						t.Fatal(err)
					}
				} else {
					path := map[string]string{"root": f.root, "anchor": f.group.Path, "member": f.path, "member-symlink": f.path, "repository": f.repo, "repository-git": filepath.Join(f.repo, ".git")}[kind]
					if err := os.Rename(path, path+"-original"); err != nil {
						t.Fatal(err)
					}
					if kind == "member-symlink" {
						if err := os.Symlink(path+"-original", path); err != nil {
							t.Fatal(err)
						}
					} else if err := os.MkdirAll(path, 0755); err != nil {
						t.Fatal(err)
					}
					if kind == "root" {
						f.save(t)
					}
				}
				before, err := os.ReadFile(workspacegroup.Path(f.root))
				if err != nil {
					t.Fatal(err)
				}
				unblock()
				if err := <-result; err == nil {
					t.Fatal("changed native filesystem binding authorized effects")
				}
				assertNoMemberDeletion(t, filepath.Join(bin, "calls"))
				after, err := os.ReadFile(workspacegroup.Path(f.root))
				if err != nil || string(after) != string(before) {
					t.Fatal("refusal changed registry", err)
				}
				assertGitOwnerPathsReleased(t, f)
			})
		}
	}
}

func TestPendingGitRemovalRetainsMatchingRecoveryAdmission(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, phase := range []string{"status", "remove-result"} {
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
					f.group.Members = nil
					f.save(t)
					target := protocol.CleanupTarget{Source: "git", Kind: "worktree", Path: f.path}
					unblock, bin, _ := pauseRemovalGit(t, phase)
					result := startRemovalCleanup(t, f, target, integration.CleanupSafe, service, bin, unblock)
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

func TestPendingGitRemovalPreservesNativeSemanticsAndOutcomes(t *testing.T) {
	for _, mode := range []integration.CleanupMode{integration.CleanupSafe, integration.CleanupConfirmed} {
		for _, service := range []bool{false, true} {
			for _, kind := range []string{"success", "dirty", "status-error", "remove-error", "remove-no-effect", "admin-residue", "false-identity", "identity-error"} {
				t.Run(fmt.Sprintf("mode=%d/service=%t/%s", mode, service, kind), func(t *testing.T) {
					f := newCleanupExpiryFixture(t, "feature")
					f.group.Members = nil
					f.save(t)
					target := protocol.CleanupTarget{Source: "git", Kind: "worktree", Path: f.path}
					if kind == "dirty" {
						if err := os.WriteFile(filepath.Join(f.path, "local.txt"), []byte("local data"), 0600); err != nil {
							t.Fatal(err)
						}
					}
					before, head := f.snapshot(t)
					real, err := exec.LookPath("git")
					if err != nil {
						t.Fatal(err)
					}
					bin := t.TempDir()
					script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\n", filepath.Join(bin, "calls"))
					switch kind {
					case "status-error":
						script += "case \"$*\" in *'status --porcelain') exit 23;; esac\n"
					case "remove-error":
						script += "case \"$*\" in *'worktree remove '*) exit 23;; esac\n"
					case "remove-no-effect":
						script += "case \"$*\" in *'worktree remove '*) exit 0;; esac\n"
					case "admin-residue":
						script += fmt.Sprintf("case \"$*\" in *'worktree remove '*) rm -rf -- %q; exit $?;; esac\n", f.path)
					case "false-identity":
						script += "case \"$*\" in 'rev-parse --show-toplevel') printf '/unrelated\\n'; exit 0;; esac\n"
					case "identity-error":
						script += "case \"$*\" in 'rev-parse --show-toplevel') exit 23;; esac\n"
					}
					script += fmt.Sprintf("exec %q \"$@\"\n", real)
					if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); err != nil {
						t.Fatal(err)
					}
					t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
					laterCalls := 0
					if service {
						later := ownerAdmissionProbe{run: func() error { laterCalls++; return nil }}
						_, err = cleanup.New([]integration.CleanupProvider{Source{}, later}).Execute(f.ctx, protocol.CleanupPreview{Targets: []protocol.CleanupTarget{target, {Source: later.Descriptor().Name}}}, cleanup.ExecuteOptions{Mode: mode})
					} else {
						_, err = (Source{}).Cleanup(f.ctx, integration.CleanupRequest{Target: target, Mode: mode})
					}
					success := kind == "success" || (mode == integration.CleanupConfirmed && (kind == "dirty" || kind == "status-error"))
					if (err == nil) != success || (service && laterCalls != map[bool]int{false: 0, true: 1}[success]) {
						t.Fatal("wrong native/partial result", err, laterCalls)
					}
					after, gotHead := f.snapshot(t)
					if string(after) != string(before) || gotHead != head {
						t.Fatal("pending cleanup modified registry or branch")
					}
					_, pathErr := os.Lstat(f.path)
					if os.IsNotExist(pathErr) != (success || kind == "admin-residue") {
						t.Fatal("wrong path outcome", pathErr)
					}
					data, err := os.ReadFile(filepath.Join(bin, "calls"))
					if err != nil {
						t.Fatal(err)
					}
					wantRemoves := 1
					if kind == "false-identity" || kind == "identity-error" || (mode == integration.CleanupSafe && (kind == "dirty" || kind == "status-error")) {
						wantRemoves = 0
					}
					if strings.Contains(string(data), "update-ref -d ") || strings.Count(string(data), "worktree remove ") != wantRemoves {
						t.Fatal("pending cleanup deleted a ref or repeated native effects", string(data))
					}
					assertGitOwnerPathsReleased(t, f)
				})
			}
		}
	}
}

func TestPendingGitRemovalDetachedAndBareLayouts(t *testing.T) {
	for _, bare := range []bool{false, true} {
		for _, detached := range []bool{false, true} {
			for _, mode := range []integration.CleanupMode{integration.CleanupSafe, integration.CleanupConfirmed} {
				t.Run(fmt.Sprintf("bare=%t/detached=%t/mode=%d", bare, detached, mode), func(t *testing.T) {
					f := newCleanupExpiryFixture(t, "feature")
					if bare {
						runGit(t, f.ctx, f.repo, "worktree", "remove", f.path)
						repo := filepath.Join(f.home, "bare.git")
						runGit(t, f.ctx, f.home, "clone", "--bare", f.repo, repo)
						runGit(t, f.ctx, repo, "worktree", "add", f.path, f.branch)
						f.repo = repo
					}
					if detached {
						runGit(t, f.ctx, f.path, "switch", "--detach")
					}
					f.group.Members = nil
					f.save(t)
					before, head := f.snapshot(t)
					_, err := (Source{}).Cleanup(f.ctx, integration.CleanupRequest{Target: protocol.CleanupTarget{Source: "git", Kind: "worktree", Path: f.path}, Mode: mode})
					if err != nil {
						t.Fatal(err)
					}
					f.assertRemoved(t)
					after, gotHead := f.snapshot(t)
					if string(after) != string(before) || gotHead != head {
						t.Fatal("pending cleanup changed registry or branch")
					}
					assertGitOwnerPathsReleased(t, f)
				})
			}
		}
	}
}
