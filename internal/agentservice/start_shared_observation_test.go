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
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func sharedStartObservationFixture(t *testing.T) (Registration, *Manager, *nativeStartWorkspaceFixture, string) {
	t.Helper()
	reg, manager, w := nativeStartPlanFixture(t)
	reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture-sandbox"
	dir, _ := instanceDir(reg.ID)
	if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
		t.Fatal(err)
	}
	w.binding, w.plan.binding = reg.Workspace, reg.Workspace
	w.plan.sandbox = integration.AgentStartSandboxPreview{Name: reg.Workspace.Sandbox, Effect: integration.AgentStartSandboxRetain}
	w.plan.mounts, _ = integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: reg.Workspace.Path}})
	w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
	path := filepath.Join(t.TempDir(), workspacegroup.SharedDirectoryParent, workspacegroup.ID(reg.Workspace.Path))
	var err error
	w.plan.sharedDirectory, err = integration.NewAgentStartSharedDirectoryPreview(reg.Workspace.Path, path)
	if err != nil {
		t.Fatal(err)
	}
	return reg, manager, w, path
}

func TestNativeStartSharedDirectoryIndependentObservation(t *testing.T) {
	for _, kind := range []string{"present", "external_created", "unrelated_write", "contents_changed", "parent_missing", "child_missing", "parent_file", "child_file", "parent_fifo", "child_fifo", "parent_symlink", "child_symlink", "parent_mode", "child_mode", "parent_replaced_during_probe", "child_replaced_during_probe", "parent_symlink_during_probe", "child_symlink_during_probe", "parent_mode_during_probe", "child_mode_during_probe", "parent_missing_during_probe", "child_missing_during_probe", "after_registration_drift", "no_policy", "none", "cancel_before", "cancel_during_probe", "expired_before", "expired_during_probe", "runner_unknown", "log_drift"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, path := sharedStartObservationFixture(t)
			parent := filepath.Dir(path)
			create := func() {
				t.Helper()
				if err := os.MkdirAll(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if kind != "external_created" {
				create()
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			if kind == "no_policy" {
				p.capture.sharedDirectory = integration.AgentStartSharedDirectoryPreview{}
			} else if kind == "none" {
				p.capture.sharedDirectory, _ = integration.NewAgentStartSharedDirectoryPreview(reg.Workspace.Path, "")
			}
			original := p.Preview()
			mutate := func(target, change string) {
				t.Helper()
				name := path
				if target == "parent" {
					name = parent
				}
				var err error
				switch change {
				case "missing", "file", "fifo":
					err = os.RemoveAll(name)
					if err == nil && change == "file" {
						err = os.WriteFile(name, []byte("PRIVATE-file"), 0600)
					} else if err == nil && change == "fifo" {
						err = syscall.Mkfifo(name, 0600)
					}
				case "mode":
					err = os.Chmod(name, 0750)
				case "symlink", "replaced":
					err = os.Rename(name, name+".retained")
					if err == nil && change == "symlink" {
						err = os.Symlink(name+".retained", name)
					} else if err == nil {
						create()
					}
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if kind == "external_created" {
				create() // Presence never attributes creation to admitted native work.
			} else if !strings.HasSuffix(kind, "_during_probe") {
				if target, change, ok := strings.Cut(kind, "_"); ok && (target == "parent" || target == "child") {
					mutate(target, change)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancel_before" {
				cancel()
			} else if kind == "expired_before" {
				p.capture.expires = time.Now().Add(-time.Second)
			}
			captures, probes := 0, 0
			capture := func(id string) (stopFiles, Registration, error) {
				files, registration, err := captureStopFiles(id)
				captures++
				if captures == 2 && kind == "after_registration_drift" {
					mutate("child", "mode")
				}
				return files, registration, err
			}
			got := p.capture.observeStart(ctx, capture, func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				probes++
				status, err := observeRunner(ctx, r)
				if kind == "cancel_during_probe" {
					cancel()
				} else if kind == "expired_during_probe" {
					p.capture.expires = time.Now().Add(-time.Second)
				} else if target, change, ok := strings.Cut(strings.TrimSuffix(kind, "_during_probe"), "_"); ok && strings.HasSuffix(kind, "_during_probe") {
					mutate(target, change)
				}
				if kind == "unrelated_write" || kind == "contents_changed" {
					name := filepath.Join(parent, "PRIVATE-unrelated")
					if kind == "contents_changed" {
						name = filepath.Join(path, "PRIVATE-contents")
					}
					if err := os.WriteFile(name, []byte("PRIVATE-contents"), 0600); err != nil {
						t.Fatal(err)
					}
				} else if kind == "runner_unknown" {
					return status, errors.New("PRIVATE-runner-error")
				} else if kind == "log_drift" {
					dir, _ := instanceDir(reg.ID)
					if err := os.Symlink(filepath.Join(dir, "config.json"), filepath.Join(dir, "runner.log")); err != nil {
						t.Fatal(err)
					}
				}
				return status, err
			})
			cancelled := strings.HasPrefix(kind, "cancel_") || strings.HasPrefix(kind, "expired_")
			if cancelled {
				if got != (integration.AgentStartObservation{}) {
					t.Fatal("cancelled/expired observation retained facts", got)
				}
			} else {
				want := ""
				switch kind {
				case "present", "external_created", "unrelated_write", "contents_changed", "runner_unknown", "log_drift":
					want = "private_directory_pair_present"
				}
				runner := integration.AgentStartRunnerAbsent
				if kind == "runner_unknown" {
					runner = integration.AgentStartRunnerUnknown
				}
				if string(got.SharedDirectory) != want || got.Registration != integration.AgentStartRegistrationOriginal || got.Runner != runner || got.ObservedAt.IsZero() {
					t.Fatal("shared-directory uncertainty erased independent facts or became false resource evidence", got, want)
				}
			}
			wantProbes := 1
			if kind == "cancel_before" || kind == "expired_before" {
				wantProbes = 0
			}
			if probes != wantProbes || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 || p.Preview() != original {
				t.Fatal("observation executed/replanned, changed disclosure or bypassed cancellation")
			}
			raw, _ := json.Marshal(got)
			if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), parent) {
				t.Fatal("private directory evidence escaped")
			}
		})
	}
}

func TestNativeStartSharedDirectoryObservationAfterPartialFailureIsImmutable(t *testing.T) {
	for _, kind := range []string{"present", "missing", "created_then_error", "denied"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, path := sharedStartObservationFixture(t)
			if kind == "present" || kind == "denied" {
				if err := os.MkdirAll(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			p := prepareNativeStart(t, manager, reg, func(_ context.Context, execute func() error) error {
				if kind == "denied" {
					return errors.New("PRIVATE-denied")
				}
				return execute()
			})
			w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				if kind == "created_then_error" {
					if err := os.MkdirAll(path, 0700); err != nil {
						t.Fatal(err)
					}
				}
				return reg.Workspace, errors.New("PRIVATE-native-error")
			}
			if p.Execute(context.Background()) == nil {
				t.Fatal("partial failure or denied approval became success")
			}
			got := p.Observation()
			want := integration.AgentStartSharedDirectoryUnknown
			if kind == "present" || kind == "created_then_error" {
				want = integration.AgentStartSharedDirectoryPresent
			}
			if got.SharedDirectory != want || kind == "denied" && got != (integration.AgentStartObservation{}) || kind != "denied" && got.Registration != integration.AgentStartRegistrationOriginal {
				t.Fatal("handler status/approval confused with resource evidence", got)
			}
			copy, frozen := p, got
			got.SharedDirectory = "PRIVATE-mutation"
			if err := os.RemoveAll(filepath.Dir(path)); err != nil {
				t.Fatal(err)
			}
			calls := w.plan.calls.Load()
			if copy.Execute(context.Background()) == nil || p.Observation() != frozen || copy.Observation() != frozen || w.plan.calls.Load() != calls {
				t.Fatal("inspection reread filesystem, mutated shared facts or restored authority")
			}
		})
	}
}
