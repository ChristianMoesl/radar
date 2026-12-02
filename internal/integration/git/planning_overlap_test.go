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

func TestGitPlanningAllowsUnrelatedRecovery(t *testing.T) {
	for _, mode := range []integration.CleanupMode{integration.CleanupSafe} {
		for _, service := range []bool{false, true} {
			for _, entry := range []string{"open", "create-existing"} {
				for _, phase := range []string{"planning", "planning-head"} {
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
							t.Fatal("unrelated recovery stalled in actual safe Git branch planning/publication-head subprocess")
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

func TestGitPlanningRevalidatesNativeBoundaries(t *testing.T) {
	for _, phase := range []string{"planning", "planning-result", "planning-head", "planning-head-result"} {
		for _, service := range []bool{false, true} {
			for _, kind := range []string{"unrelated-update", "owner", "member", "note", "configured-root", "cancelled", "agent-appeared", "HEAD-changed", "admin-replaced", "member-replaced", "locked"} {
				t.Run(fmt.Sprintf("%s/service=%t/%s", phase, service, kind), func(t *testing.T) {
					f := newCleanupExpiryFixture(t, "feature")
					t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
					t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
					ctx, cancel := context.WithCancel(f.ctx)
					defer cancel()
					f.ctx = ctx
					target := f.preview(t, integration.CleanupSafe)
					unblock, bin, real := pauseRemovalGit(t, phase)
					laterCalls := 0
					later := ownerAdmissionProbe{run: func() error { laterCalls++; return nil }}
					result := startRemovalCleanup(t, f, target, integration.CleanupSafe, service, bin, unblock, later)
					if kind == "HEAD-changed" {
						if err := os.WriteFile(filepath.Join(f.repo, ".git", "worktrees", filepath.Base(f.path), "HEAD"), []byte("ref: refs/heads/changed\n"), 0600); err != nil {
							t.Fatal(err)
						}
					} else if kind == "admin-replaced" {
						dir := filepath.Join(f.repo, ".git", "worktrees", filepath.Base(f.path))
						if err := os.Rename(dir, dir+"-original"); err != nil {
							t.Fatal(err)
						}
						if err := os.Mkdir(dir, 0755); err != nil {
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
					} else if kind == "member-replaced" {
						if err := os.Rename(f.path, f.path+"-original"); err != nil {
							t.Fatal(err)
						}
						if err := os.Mkdir(f.path, 0755); err != nil {
							t.Fatal(err)
						}
					} else if kind == "locked" {
						if err := os.WriteFile(filepath.Join(f.repo, ".git", "worktrees", filepath.Base(f.path), "locked"), []byte("appeared\n"), 0600); err != nil {
							t.Fatal(err)
						}
					} else if kind == "configured-root" {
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
					wantRemoves, wantDeletes := 1, 1
					if kind != "unrelated-update" {
						wantRemoves, wantDeletes = 0, 0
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

func TestGitPlanningRetainsMatchingRecoveryAdmission(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, phase := range []string{"planning", "planning-head"} {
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
					target := f.preview(t, integration.CleanupSafe)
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

func TestGitPlanningKeepsBranchWhenObservedSharingEnds(t *testing.T) {
	for _, service := range []bool{false, true} {
		t.Run(fmt.Sprintf("service=%t", service), func(t *testing.T) {
			f := newCleanupExpiryFixture(t, "feature")
			target := f.preview(t, integration.CleanupSafe)
			if target.Operation["delete_branch"] == "" {
				t.Fatal("preview did not permit deletion")
			}
			other := filepath.Join(f.home, "other")
			runGit(t, f.ctx, f.repo, "worktree", "add", "--force", other, "feature")
			unblock, bin, real := pauseRemovalGit(t, "planning-result")
			result := startRemovalCleanup(t, f, target, integration.CleanupSafe, service, bin, unblock)
			cmd := exec.Command(real, "worktree", "remove", other)
			cmd.Dir = f.repo
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			unblock()
			if err := <-result; err != nil {
				t.Fatal(err)
			}
			f.assertRemoved(t)
			cmd = exec.Command(real, "show-ref", "--verify", "--quiet", "refs/heads/feature")
			cmd.Dir = f.repo
			if err := cmd.Run(); err != nil {
				t.Fatal("safe keep decision was upgraded after sharing ended", err)
			}
			calls, err := os.ReadFile(filepath.Join(bin, "calls"))
			if err != nil || strings.Contains(string(calls), "update-ref -d ") || strings.Contains(string(calls), "fetch --prune origin") {
				t.Fatal("keep planning result was not binding", err, string(calls))
			}
			assertGitOwnerPathsReleased(t, f)
		})
	}
}

func TestGitPlanningRejectsHeadChangeAfterCapture(t *testing.T) {
	for _, service := range []bool{false, true} {
		t.Run(fmt.Sprintf("service=%t", service), func(t *testing.T) {
			f := newCleanupExpiryFixture(t, "feature")
			target := f.preview(t, integration.CleanupSafe)
			unblock, bin, real := pauseRemovalGit(t, "planning-head-result")
			result := startRemovalCleanup(t, f, target, integration.CleanupSafe, service, bin, unblock)
			cmd := exec.Command(real, "commit", "--allow-empty", "-m", "unpublished")
			cmd.Dir = f.path
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			before, err := os.ReadFile(workspacegroup.Path(f.root))
			if err != nil {
				t.Fatal(err)
			}
			cmd = exec.Command(real, "rev-parse", "--verify", "refs/heads/feature")
			cmd.Dir = f.repo
			head, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			unblock()
			if err := <-result; err == nil {
				t.Fatal("expired captured head authorized effects")
			}
			assertNoMemberDeletion(t, filepath.Join(bin, "calls"))
			f.assertPreserved(t, before, strings.TrimSpace(string(head)))
			assertGitOwnerPathsReleased(t, f)
		})
	}
}

func TestGitPlanningNativeReadErrorsHaveNoEffects(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, phase := range []string{"planning", "planning-head"} {
			t.Run(fmt.Sprintf("service=%t/%s", service, phase), func(t *testing.T) {
				f := newCleanupExpiryFixture(t, "feature")
				target := f.preview(t, integration.CleanupSafe)
				before, head := f.snapshot(t)
				real, err := exec.LookPath("git")
				if err != nil {
					t.Fatal(err)
				}
				pattern := "'worktree list --porcelain'"
				if phase == "planning-head" {
					pattern = "'rev-parse --verify refs/heads/feature'"
				}
				bin := t.TempDir()
				script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\ncase \"$*\" in %s) exit 23;; esac\nexec %q \"$@\"\n", filepath.Join(bin, "calls"), pattern, real)
				if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
				nativePath := os.Getenv("PATH")
				t.Setenv("PATH", bin+string(os.PathListSeparator)+nativePath)
				laterCalls := 0
				if service {
					later := ownerAdmissionProbe{run: func() error { laterCalls++; return nil }}
					_, err = cleanup.New([]integration.CleanupProvider{Source{}, later}).Execute(f.ctx, protocol.CleanupPreview{Targets: []protocol.CleanupTarget{target, {Source: later.Descriptor().Name}}}, cleanup.ExecuteOptions{Mode: integration.CleanupSafe})
				} else {
					_, err = (Source{}).Cleanup(f.ctx, integration.CleanupRequest{Target: target, Mode: integration.CleanupSafe})
				}
				if err == nil || laterCalls != 0 {
					t.Fatal("failed safe planning reached effects or later provider", err, laterCalls)
				}
				assertNoMemberDeletion(t, filepath.Join(bin, "calls"))
				t.Setenv("PATH", nativePath)
				f.assertPreserved(t, before, head)
				assertGitOwnerPathsReleased(t, f)
			})
		}
	}
}
