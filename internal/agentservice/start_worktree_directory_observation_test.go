package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func worktreeDirectoryStartFixture(t *testing.T) (Registration, *Manager, *nativeStartWorkspaceFixture, []string) {
	t.Helper()
	reg, manager, w := nativeStartPlanFixture(t)
	paths := []string{filepath.Join(reg.Workspace.Path, "first"), filepath.Join(reg.Workspace.Path, "second")}
	var worktrees []integration.AgentStartWorktree
	for i, path := range paths {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		branch := []string{"first", "second"}[i]
		// These deliberately nonexistent repositories and plain directories
		// demonstrate that this fact cannot attest Git or copied-file outcomes.
		worktrees = append(worktrees, integration.AgentStartWorktree{Repository: filepath.Join(t.TempDir(), "PRIVATE-repository"), Path: path, BranchMode: integration.WorkspaceBranchNew, Branch: branch, Base: "HEAD"})
	}
	var err error
	w.plan.worktrees, err = integration.NewAgentStartWorktreePreview(reg.Workspace.Path, worktrees)
	if err != nil {
		t.Fatal(err)
	}
	return reg, manager, w, paths
}

func TestNativeStartWorktreeDirectoryObservationPresent(t *testing.T) {
	reg, manager, _, _ := worktreeDirectoryStartFixture(t)
	p := prepareNativeStart(t, manager, reg, allowStartGuard)
	got := p.capture.observeStart(context.Background(), captureStopFiles, observeRunner)
	if got.WorktreeDirectories != integration.AgentStartWorktreeDirectoriesPresent {
		t.Fatal("independent original worktree-directory metadata fact missing")
	}
}

func mutateStartWorktreeDirectory(t *testing.T, path, change string) {
	t.Helper()
	var err error
	switch change {
	case "missing", "file", "fifo":
		err = os.RemoveAll(path)
		if err == nil && change == "file" {
			err = os.WriteFile(path, []byte("PRIVATE"), 0600)
		}
		if err == nil && change == "fifo" {
			err = syscall.Mkfifo(path, 0600)
		}
	case "mode":
		var info os.FileInfo
		info, err = os.Lstat(path)
		if err == nil {
			err = os.Chmod(path, info.Mode().Perm()^0010)
		}
	case "replacement", "symlink":
		err = os.Rename(path, path+".retained")
		if err == nil && change == "replacement" {
			err = os.Mkdir(path, 0700)
		}
		if err == nil && change == "symlink" {
			err = os.Symlink(path+".retained", path)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestNativeStartWorktreeDirectoryReadIsMetadataOnlyAndFailClosed(t *testing.T) {
	for _, target := range []string{"anchor", "first", "second"} {
		for _, change := range []string{"unchanged", "unrelated_fifo", "missing", "file", "fifo", "symlink", "replacement", "mode", "cancelled", "deadline", "missing_policy", "empty_policy", "wrong_anchor"} {
			t.Run(target+"/"+change, func(t *testing.T) {
				reg, manager, w, paths := worktreeDirectoryStartFixture(t)
				p := prepareNativeStart(t, manager, reg, allowStartGuard)
				preview := p.Preview()
				before, err := p.capture.observeWorktreeDirectories(context.Background())
				if err != nil || !sameStartWorktreeDirectories(before, before) {
					t.Fatal("original metadata unavailable", err)
				}
				path := reg.Workspace.Path
				if target == "first" {
					path = paths[0]
				} else if target == "second" {
					path = paths[1]
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				switch change {
				case "cancelled":
					cancel()
				case "deadline":
					ctx = delayedDeadlineContext{Context: ctx, deadline: time.Now().Add(-time.Second)}
				case "missing_policy":
					p.capture.worktrees = integration.AgentStartWorktreePreview{}
				case "empty_policy":
					p.capture.worktrees, _ = integration.NewAgentStartWorktreePreview(reg.Workspace.Path, nil)
				case "wrong_anchor":
					p.capture.worktrees, _ = integration.NewAgentStartWorktreePreview(t.TempDir(), nil)
				case "unrelated_fifo":
					if err := syscall.Mkfifo(filepath.Join(path, "PRIVATE-content"), 0600); err != nil {
						t.Fatal(err)
					}
				default:
					mutateStartWorktreeDirectory(t, path, change)
				}
				after, err := p.capture.observeWorktreeDirectories(ctx)
				readable := change == "unchanged" || change == "unrelated_fifo" || change == "mode" || change == "replacement" && target != "anchor"
				if (err == nil) != readable {
					t.Fatal("unsafe target accepted or directory rejected", err)
				}
				if sameStartWorktreeDirectories(before, after) != (change == "unchanged" || change == "unrelated_fifo") {
					t.Fatal("replacement/mode drift hidden or unrelated contents inspected")
				}
				if change != "missing_policy" && change != "empty_policy" && change != "wrong_anchor" && p.Preview() != preview || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
					t.Fatal("observation executed or refreshed original disclosure")
				}
				if change == "missing" {
					if _, err := os.Lstat(path); !os.IsNotExist(err) {
						t.Fatal("observation created missing directory", err)
					}
				}
			})
		}
	}
	if sameStartWorktreeDirectories(startWorktreeDirectoryFiles{}, startWorktreeDirectoryFiles{}) {
		t.Fatal("unknown matched unknown")
	}
}

func TestNativeStartWorktreeDirectoryObservationIndependentAcrossProbe(t *testing.T) {
	for _, kind := range []string{"present", "provider_policy_changed", "external_created", "existing_permissions", "unrelated_write", "runner_unknown", "log_drift", "missing_policy", "empty_policy", "anchor_symlink", "first_symlink", "second_missing", "first_replacement", "second_replacement", "anchor_replacement", "first_mode", "second_mode", "anchor_mode", "late_second_replacement", "late_anchor_mode", "cancel_before", "cancel_during_probe", "expired_before", "expired_during_probe"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, paths := worktreeDirectoryStartFixture(t)
			if kind == "external_created" {
				for _, path := range paths {
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			preview := p.Preview()
			reads := w.plan.worktreeReads.Load()
			w.plan.onWorktree = func() { t.Fatal("observation requeried native worktree policy") }
			if kind == "provider_policy_changed" {
				w.plan.worktrees = integration.AgentStartWorktreePreview{}
			}
			if kind == "external_created" {
				for _, path := range paths {
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "existing_permissions" {
				mutateStartWorktreeDirectory(t, paths[0], "mode")
			}
			if kind == "missing_policy" {
				p.capture.worktrees = integration.AgentStartWorktreePreview{}
			}
			if kind == "empty_policy" {
				p.capture.worktrees, _ = integration.NewAgentStartWorktreePreview(reg.Workspace.Path, nil)
			}
			mutate := func(kind string) {
				target, change, _ := strings.Cut(kind, "_")
				path := reg.Workspace.Path
				if target == "first" {
					path = paths[0]
				} else if target == "second" {
					path = paths[1]
				}
				mutateStartWorktreeDirectory(t, path, change)
			}
			if kind == "first_symlink" || kind == "anchor_symlink" {
				mutate(kind)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancel_before" {
				cancel()
			}
			if kind == "expired_before" {
				p.capture.expires = time.Now().Add(-time.Second)
			}
			captures, probes := 0, 0
			capture := func(id string) (stopFiles, Registration, error) {
				files, r, err := captureStopFiles(id)
				captures++
				if captures == 2 && strings.HasPrefix(kind, "late_") {
					mutate(strings.TrimPrefix(kind, "late_"))
				}
				return files, r, err
			}
			got := p.capture.observeStart(ctx, capture, func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				probes++
				status, err := observeRunner(ctx, r)
				switch kind {
				case "runner_unknown":
					return status, errors.New("PRIVATE-runner-error")
				case "unrelated_write":
					for _, path := range paths {
						if err := os.WriteFile(filepath.Join(path, "PRIVATE"), []byte("PRIVATE"), 0600); err != nil {
							t.Fatal(err)
						}
					}
				case "log_drift":
					dir, _ := instanceDir(reg.ID)
					if err := os.Symlink(filepath.Join(dir, "config.json"), filepath.Join(dir, "runner.log")); err != nil {
						t.Fatal(err)
					}
				case "cancel_during_probe":
					cancel()
				case "expired_during_probe":
					p.capture.expires = time.Now().Add(-time.Second)
				case "second_missing", "first_replacement", "second_replacement", "anchor_replacement", "first_mode", "second_mode", "anchor_mode":
					mutate(kind)
				}
				return status, err
			})
			cancelled := strings.HasPrefix(kind, "cancel_") || strings.HasPrefix(kind, "expired_")
			if cancelled {
				if got != (integration.AgentStartObservation{}) {
					t.Fatal("cancelled/expired reads retained evidence", got)
				}
			} else {
				want := integration.AgentStartWorktreeDirectoriesUnknown
				switch kind {
				case "present", "provider_policy_changed", "external_created", "existing_permissions", "unrelated_write", "runner_unknown", "log_drift":
					want = integration.AgentStartWorktreeDirectoriesPresent
				}
				if got.WorktreeDirectories != want || got.Registration != integration.AgentStartRegistrationOriginal || got.ObservedAt.IsZero() {
					t.Fatal("directory uncertainty erased independent facts or fabricated presence", got, want)
				}
				if kind == "runner_unknown" && got.Runner != integration.AgentStartRunnerUnknown {
					t.Fatal("directory fact fabricated readiness")
				}
				if kind == "log_drift" && got.RunnerLog != integration.AgentStartRunnerLogUnknown {
					t.Fatal("directory fact fabricated log outcome")
				}
			}
			if (kind == "cancel_before" || kind == "expired_before") && (captures != 0 || probes != 0) {
				t.Fatal("expired observation did I/O")
			}
			if kind != "missing_policy" && kind != "empty_policy" && p.Preview() != preview || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 || w.plan.worktreeReads.Load() != reads {
				t.Fatal("observation executed/replanned")
			}
			raw, _ := json.Marshal(got)
			if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), reg.Workspace.Path) {
				t.Fatal("private directory evidence escaped")
			}
		})
	}
}

func TestNativeStartWorktreeDirectoryObservationAfterPartialFailureIsImmutable(t *testing.T) {
	for _, kind := range []string{"present", "missing_second", "created_then_error", "denied", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, paths := worktreeDirectoryStartFixture(t)
			if kind == "missing_second" || kind == "created_then_error" {
				if err := os.Remove(paths[1]); err != nil {
					t.Fatal(err)
				}
			}
			p := prepareNativeStart(t, manager, reg, func(_ context.Context, execute func() error) error {
				if kind == "denied" {
					return errors.New("PRIVATE denied")
				}
				return execute()
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				if kind == "created_then_error" {
					if err := os.Mkdir(paths[1], 0700); err != nil {
						t.Fatal(err)
					}
				}
				if kind == "cancelled" {
					cancel()
				}
				return reg.Workspace, errors.New("PRIVATE native error")
			}
			if p.Execute(ctx) == nil {
				t.Fatal("partial failure/denial became success")
			}
			got := p.Observation()
			want := integration.AgentStartWorktreeDirectoriesUnknown
			if kind == "present" || kind == "created_then_error" {
				want = integration.AgentStartWorktreeDirectoriesPresent
			}
			if got.WorktreeDirectories != want || (kind == "denied" || kind == "cancelled") && got != (integration.AgentStartObservation{}) || kind != "denied" && kind != "cancelled" && got.Registration != integration.AgentStartRegistrationOriginal {
				t.Fatal("handler status or approval became directory proof", got)
			}
			copy, frozen := p, got
			got.WorktreeDirectories = "PRIVATE mutation"
			if err := os.RemoveAll(reg.Workspace.Path); err != nil {
				t.Fatal(err)
			}
			calls := w.plan.calls.Load()
			if copy.Execute(context.Background()) == nil || p.Observation() != frozen || copy.Observation() != frozen || w.plan.calls.Load() != calls {
				t.Fatal("inspection reread filesystem or renewed authority")
			}
		})
	}
}
