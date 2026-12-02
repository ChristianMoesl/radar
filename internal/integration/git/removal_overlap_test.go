package git

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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

// Stall a real subprocess boundary, not a synthetic cleanup provider or the
// private member-scan callback. All unselected commands execute native Git.
func pauseRemovalGit(t *testing.T, phase string) (func(), string, string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	pattern := "*'worktree remove '*"
	switch phase {
	case "planning", "planning-result":
		pattern = "'worktree list --porcelain'"
	case "planning-head", "planning-head-result":
		pattern = "'rev-parse --verify refs/heads/feature'"
	case "validation":
		pattern = "'rev-parse --show-toplevel'"
	case "validation-result":
		pattern = "'rev-parse --path-format=absolute --git-dir'"
	case "status":
		pattern = "*'status --porcelain'"
	case "observation":
		pattern = "'worktree list --porcelain -z'"
	case "branch-result":
		pattern = "'update-ref -d refs/heads/feature '*"
	}
	gate := fmt.Sprintf(": > %q\nwhile [ ! -e %q ]; do sleep 0.01; done\n", filepath.Join(bin, "entered"), filepath.Join(bin, "resume"))
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\n", filepath.Join(bin, "calls"))
	if phase == "remove-result" || phase == "branch-result" || phase == "validation-result" || phase == "planning-result" || phase == "planning-head-result" {
		script += fmt.Sprintf("%q \"$@\"\nresult=$?\ncase \"$*\" in %s) %s;; esac\nexit $result\n", real, pattern, gate)
	} else {
		script += fmt.Sprintf("case \"$*\" in %s) %s;; esac\nexec %q \"$@\"\n", pattern, gate, real)
	}
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var once sync.Once
	return func() {
		once.Do(func() {
			if err := os.WriteFile(filepath.Join(bin, "resume"), nil, 0600); err != nil {
				t.Error(err)
			}
		})
	}, bin, real
}

func startRemovalCleanup(t *testing.T, f *cleanupExpiryFixture, target protocol.CleanupTarget, mode integration.CleanupMode, service bool, bin string, unblock func(), later ...integration.CleanupProvider) <-chan error {
	t.Helper()
	result, done := make(chan error, 1), make(chan struct{})
	go func() {
		var err error
		if service {
			providers := append([]integration.CleanupProvider{Source{}}, later...)
			targets := []protocol.CleanupTarget{target}
			for _, provider := range later {
				targets = append(targets, protocol.CleanupTarget{Source: provider.Descriptor().Name})
			}
			_, err = cleanup.New(providers).Execute(f.ctx, protocol.CleanupPreview{Targets: targets}, cleanup.ExecuteOptions{Mode: mode})
		} else {
			_, err = (Source{}).Cleanup(f.ctx, integration.CleanupRequest{Target: target, Mode: mode})
		}
		result <- err
		close(done)
	}()
	t.Cleanup(func() { unblock(); <-done })
	deadline := time.After(8 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(bin, "entered")); err == nil {
			return result
		}
		select {
		case err := <-result:
			t.Fatal("actual Git removal boundary not reached", err)
		case <-deadline:
			t.Fatal("actual Git removal boundary not reached")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestGitRemovalAllowsUnrelatedRecovery(t *testing.T) {
	for _, mode := range []integration.CleanupMode{integration.CleanupSafe, integration.CleanupConfirmed, integration.CleanupExpired} {
		for _, service := range []bool{false, true} {
			for _, entry := range []string{"open", "create-existing"} {
				for _, phase := range []string{"remove", "observation"} {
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
							t.Fatal("unrelated recovery stalled in actual managed Git removal subprocess")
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

func TestGitRemovalRevalidatesNativeBoundaries(t *testing.T) {
	for _, phase := range []string{"status", "observation", "branch-result"} {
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
						if phase == "status" {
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

func TestGitRemovalRejectsChangedFilesystemBinding(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, kind := range []string{"root", "anchor", "member", "member-symlink", "repository", "repository-git", "git-pointer", "large-pointer"} {
			t.Run(fmt.Sprintf("service=%t/%s", service, kind), func(t *testing.T) {
				f := newCleanupExpiryFixture(t, "feature")
				t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
				t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
				target := f.preview(t, integration.CleanupConfirmed)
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

func TestGitRemovalRetainsMatchingRecoveryAndBranchAdmission(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, phase := range []string{"remove", "observation"} {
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
					plan := workspace.WorktreePlan{Repo: f.repo, BranchMode: integration.WorkspaceBranchExisting, Branch: f.branch, Name: "other", Path: filepath.Join(f.root, "other"), Root: f.root}
					if _, err := workspace.EnsureWorktree(f.ctx, workspace.ExecRunner{}, plan); err == nil || !strings.Contains(err.Error(), "git branch mutation is in use") {
						t.Fatal("competing branch writer bypassed native removal lease", err)
					}
					if release, err := workspacelease.AcquireGitBranchMutation(filepath.Join(f.repo, ".git"), "unrelated"); err != nil {
						t.Fatal("unrelated branch blocked", err)
					} else {
						release()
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

func TestGitRemovalRetainsNativeBareRepositoryLayout(t *testing.T) {
	for _, mode := range []integration.CleanupMode{integration.CleanupConfirmed, integration.CleanupExpired} {
		t.Run(fmt.Sprintf("mode=%d", mode), func(t *testing.T) {
			f := newCleanupExpiryFixture(t, "feature")
			runGit(t, f.ctx, f.repo, "worktree", "remove", f.path)
			bare := filepath.Join(f.home, "bare.git")
			runGit(t, f.ctx, f.home, "clone", "--bare", f.repo, bare)
			runGit(t, f.ctx, bare, "worktree", "add", f.path, f.branch)
			f.repo = bare
			f.group.Members[0].Repository = bare
			f.save(t)
			target := f.preview(t, mode)
			if _, err := (Source{}).Cleanup(f.ctx, integration.CleanupRequest{Target: target, Mode: mode}); err != nil {
				t.Fatal(err)
			}
			f.assertRemoved(t)
		})
	}
}

func TestGitRemovalNativeErrorsPreserveRegistration(t *testing.T) {
	for _, service := range []bool{false, true} {
		for _, outcome := range []string{"remove-error", "remove-no-effect", "observation-error", "branch-error", "branch-no-effect", "branch-observation-error"} {
			t.Run(fmt.Sprintf("service=%t/%s", service, outcome), func(t *testing.T) {
				f := newCleanupExpiryFixture(t, "feature")
				target := f.preview(t, integration.CleanupConfirmed)
				before, err := os.ReadFile(workspacegroup.Path(f.root))
				if err != nil {
					t.Fatal(err)
				}
				real, err := exec.LookPath("git")
				if err != nil {
					t.Fatal(err)
				}
				pattern := "*'worktree remove '*"
				switch outcome {
				case "observation-error":
					pattern = "'worktree list --porcelain -z'"
				case "branch-error", "branch-no-effect":
					pattern = "'update-ref -d refs/heads/feature '*"
				case "branch-observation-error":
					pattern = "'for-each-ref --format=%(refname) -- refs/heads/feature'"
				}
				code := 23
				if strings.HasSuffix(outcome, "no-effect") {
					code = 0
				}
				bin := t.TempDir()
				script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\ncase \"$*\" in %s) exit %d;; esac\nexec %q \"$@\"\n", filepath.Join(bin, "calls"), pattern, code, real)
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
					t.Fatal("native failure/false success discarded registration or reached later provider", err, laterCalls)
				}
				after, err := os.ReadFile(workspacegroup.Path(f.root))
				if err != nil || string(after) != string(before) {
					t.Fatal("native failure discarded registration", err)
				}
				_, err = os.Lstat(f.path)
				removed := outcome != "remove-error" && outcome != "remove-no-effect"
				if os.IsNotExist(err) != removed {
					t.Fatal("unexpected native path effect", err)
				}
				calls, err := os.ReadFile(filepath.Join(bin, "calls"))
				if err != nil || strings.Count(string(calls), "worktree remove ") != 1 || strings.Count(string(calls), "update-ref -d ") > 1 {
					t.Fatal("failed native effects were retried", string(calls), err)
				}
				assertGitOwnerPathsReleased(t, f)
			})
		}
	}
}

func TestGitRemovalRejectsExpiredPublicationProof(t *testing.T) {
	f := newCleanupExpiryFixture(t, "feature")
	var binding *cleanupRemoval
	err := workspacegroup.WithNoteLock(f.root, func() error {
		if err := validateCleanupMember(f.ctx, f.root, f.group.Members[0]); err != nil {
			return err
		}
		publication, err := newCleanupPublication(f.ctx, cleanupValidationRunner{}, f.root, f.group, f.group.Members[0])
		if err != nil {
			return err
		}
		if err := publication.verify(f.ctx); err != nil {
			return err
		}
		binding, err = newCleanupRemoval(f.root, f.group, f.group.Members[0], nil, publication)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The native planner must not replace the proven head with an unpublished
	// one in the gap between the last note callback and branch admission.
	runGit(t, f.ctx, f.path, "commit", "--allow-empty", "-m", "unpublished")
	before, head := f.snapshot(t)
	if err := binding.execute(f.ctx, integration.CleanupSafe, true); err == nil {
		t.Fatal("expired publication proof authorized branch deletion")
	}
	f.assertPreserved(t, before, head)
}
