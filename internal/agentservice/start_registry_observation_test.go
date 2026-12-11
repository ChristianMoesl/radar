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

func (*nativeStartWorkspaceFixture) ObserveAgentStartRegistryRecord(ctx context.Context, registryPath, workspaceID, workspacePath string) (string, error) {
	if ctx.Err() != nil || registryPath != workspacegroup.Path(filepath.Dir(registryPath)) {
		return "", startPlanUnavailable()
	}
	registry, err := workspacegroup.DiagnosticLoad(filepath.Dir(registryPath))
	if err != nil || ctx.Err() != nil {
		return "", startPlanUnavailable()
	}
	actual, found := workspacegroup.FindByID(registry, workspaceID)
	if !found || actual.Path != workspacePath {
		return "", startPlanUnavailable()
	}
	raw, err := json.Marshal(actual)
	if err != nil {
		return "", startPlanUnavailable()
	}
	return string(raw), nil
}

func registryStartObservationFixture(t *testing.T) (Registration, *Manager, *nativeStartWorkspaceFixture, string, workspacegroup.Workspace, workspacegroup.Workspace) {
	t.Helper()
	reg, manager, w := nativeStartPlanFixture(t)
	reg.Workspace.ID = workspacegroup.ID(reg.Workspace.Path)
	dir, _ := instanceDir(reg.ID)
	if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
		t.Fatal(err)
	}
	w.binding, w.plan.binding = reg.Workspace, reg.Workspace
	original := workspacegroup.Workspace{ID: reg.Workspace.ID, Name: "fixture", Path: reg.Workspace.Path, Members: []workspacegroup.Member{}}
	final := original
	final.Model = "PRIVATE-final-model"
	encode := func(record workspacegroup.Workspace) string {
		t.Helper()
		record, err := workspacegroup.RegistrationSnapshot(record)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	root := filepath.Join(t.TempDir(), "registry")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	var err error
	w.plan.registry, err = integration.NewAgentStartRegistryPreview(reg.Workspace.Path,
		integration.AgentStartRegistryTarget{Path: workspacegroup.Path(root), WorkspaceID: reg.Workspace.ID, Record: encode(original)},
		[]integration.AgentStartRegistryWrite{{Phase: integration.AgentStartRegistryBeforeRuntime, Record: encode(original)}, {Phase: integration.AgentStartRegistryAfterSetup, Record: encode(final)}})
	if err != nil {
		t.Fatal(err)
	}
	return reg, manager, w, root, original, final
}

func writeStartObservationRegistry(t *testing.T, root string, records ...workspacegroup.Workspace) {
	t.Helper()
	// Use the native persisted representation, without creating coordination files.
	if err := atomicJSON(workspacegroup.Path(root), workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: records}); err != nil {
		t.Fatal(err)
	}
}

func TestNativeStartRegistryIndependentObservation(t *testing.T) {
	for _, kind := range []string{"final", "external_final", "already_equal", "formatting", "unrelated_root_write", "other_record", "original", "changed_target", "missing_target", "missing_file", "missing_root", "file_symlink", "root_symlink", "fifo", "directory", "invalid", "oversized", "unsupported", "duplicate_target", "unknown_policy", "wrong_registry_filename", "root_replaced_during_probe", "root_mode_during_probe", "file_replaced_during_probe", "file_mode_during_probe", "record_changed_during_probe", "after_registration_drift", "runner_unknown", "log_drift", "cancel_before", "cancel_during_probe", "expired_before", "expired_during_probe"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, root, original, final := registryStartObservationFixture(t)
			path := workspacegroup.Path(root)
			writeStartObservationRegistry(t, root, final)
			if kind == "already_equal" {
				target, _ := w.plan.registry.Target()
				last, _ := w.plan.registry.Write(1)
				target.Record = last.Record
				var err error
				w.plan.registry, err = integration.NewAgentStartRegistryPreview(reg.Workspace.Path, target, []integration.AgentStartRegistryWrite{{Phase: integration.AgentStartRegistryBeforeRuntime, Record: last.Record}, last})
				if err != nil {
					t.Fatal(err)
				}
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			preview := p.Preview()
			switch kind {
			case "original":
				writeStartObservationRegistry(t, root, original)
			case "changed_target":
				final.Model = "PRIVATE-changed-model"
				writeStartObservationRegistry(t, root, final)
			case "missing_target":
				writeStartObservationRegistry(t, root)
			case "other_record":
				other := original
				other.Path = filepath.Join(root, "other")
				other.ID = workspacegroup.ID(other.Path)
				writeStartObservationRegistry(t, root, final, other)
			case "duplicate_target":
				writeStartObservationRegistry(t, root, final, final)
			case "unknown_policy":
				p.capture.registry = integration.AgentStartRegistryPreview{}
			case "wrong_registry_filename":
				target, _ := p.capture.registry.Target()
				target.Path = filepath.Join(root, "PRIVATE-other.json")
				a, _ := p.capture.registry.Write(0)
				b, _ := p.capture.registry.Write(1)
				p.capture.registry, _ = integration.NewAgentStartRegistryPreview(reg.Workspace.Path, target, []integration.AgentStartRegistryWrite{a, b})
			case "missing_file", "fifo", "directory", "file_symlink":
				if err := os.Rename(path, path+".retained"); err != nil {
					t.Fatal(err)
				}
				var err error
				switch kind {
				case "fifo":
					err = syscall.Mkfifo(path, 0600)
				case "directory":
					err = os.Mkdir(path, 0700)
				case "file_symlink":
					err = os.Symlink(path+".retained", path)
				}
				if err != nil {
					t.Fatal(err)
				}
			case "missing_root", "root_symlink":
				if err := os.Rename(root, root+".retained"); err != nil {
					t.Fatal(err)
				}
				if kind == "root_symlink" {
					if err := os.Symlink(root+".retained", root); err != nil {
						t.Fatal(err)
					}
				}
			case "invalid", "oversized", "unsupported", "formatting":
				raw := []byte("PRIVATE-invalid")
				if kind == "oversized" {
					raw = []byte(strings.Repeat(" ", (1<<20)+1))
				} else if kind == "unsupported" {
					raw = []byte(`{"version":-1,"workspaces":[]}`)
				} else if kind == "formatting" {
					raw, _ = json.MarshalIndent(workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{final}}, "", "  ")
				}
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "external_final" {
				// Observed equality is not attribution to the native writer.
				writeStartObservationRegistry(t, root, final)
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
					writeStartObservationRegistry(t, root, original)
				}
				return files, registration, err
			}
			got := p.capture.observeStart(ctx, capture, func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				probes++
				status, err := observeRunner(ctx, r)
				switch kind {
				case "cancel_during_probe":
					cancel()
				case "expired_during_probe":
					p.capture.expires = time.Now().Add(-time.Second)
				case "root_replaced_during_probe":
					if err := os.Rename(root, root+".retained"); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(root, 0700); err != nil {
						t.Fatal(err)
					}
					writeStartObservationRegistry(t, root, final)
				case "root_mode_during_probe":
					if err := os.Chmod(root, 0750); err != nil {
						t.Fatal(err)
					}
				case "file_replaced_during_probe":
					writeStartObservationRegistry(t, root, final)
				case "file_mode_during_probe":
					if err := os.Chmod(path, 0640); err != nil {
						t.Fatal(err)
					}
				case "record_changed_during_probe":
					writeStartObservationRegistry(t, root, original)
				case "unrelated_root_write":
					if err := os.WriteFile(filepath.Join(root, "PRIVATE-unrelated"), []byte("PRIVATE"), 0600); err != nil {
						t.Fatal(err)
					}
				case "runner_unknown":
					return status, errors.New("PRIVATE-runner-error")
				case "log_drift":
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
				want := integration.AgentStartRegistryUnknown
				switch kind {
				case "final", "external_final", "already_equal", "formatting", "unrelated_root_write", "other_record", "runner_unknown", "log_drift":
					want = integration.AgentStartRegistryFinalPresent
				}
				runner := integration.AgentStartRunnerAbsent
				if kind == "runner_unknown" {
					runner = integration.AgentStartRunnerUnknown
				}
				if got.Registry != want || got.Registration != integration.AgentStartRegistrationOriginal || got.Runner != runner || got.ObservedAt.IsZero() {
					t.Fatal("registry uncertainty erased independent facts or became false resource evidence", got, want)
				}
			}
			wantProbes := 1
			if kind == "cancel_before" || kind == "expired_before" {
				wantProbes = 0
			}
			if probes != wantProbes || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("observation executed/replanned or bypassed cancellation")
			}
			if kind != "unknown_policy" && kind != "wrong_registry_filename" && p.Preview() != preview {
				t.Fatal("observation mutated original disclosure")
			}
			if _, err := os.Lstat(filepath.Join(root, ".radar-workspaces.lock")); !os.IsNotExist(err) {
				t.Fatal("observation created native coordination file")
			}
			if kind == "missing_root" {
				if _, err := os.Lstat(root); !os.IsNotExist(err) {
					t.Fatal("observation created missing registry root")
				}
			}
			raw, _ := json.Marshal(got)
			if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), root) || strings.Contains(string(raw), reg.Workspace.Path) {
				t.Fatal("private registry evidence escaped")
			}
		})
	}
}

func TestNativeStartRegistryObservationAfterPartialFailureIsImmutable(t *testing.T) {
	for _, kind := range []string{"final", "original", "written_then_error", "denied"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, root, original, final := registryStartObservationFixture(t)
			record := original
			if kind == "final" || kind == "denied" {
				record = final
			}
			writeStartObservationRegistry(t, root, record)
			p := prepareNativeStart(t, manager, reg, func(_ context.Context, execute func() error) error {
				if kind == "denied" {
					return errors.New("PRIVATE-denied")
				}
				return execute()
			})
			w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				if kind == "written_then_error" {
					writeStartObservationRegistry(t, root, final)
				}
				return reg.Workspace, errors.New("PRIVATE-native-error")
			}
			if p.Execute(context.Background()) == nil {
				t.Fatal("partial failure or denied approval became success")
			}
			got := p.Observation()
			want := integration.AgentStartRegistryUnknown
			if kind == "final" || kind == "written_then_error" {
				want = integration.AgentStartRegistryFinalPresent
			}
			if got.Registry != want || kind == "denied" && got != (integration.AgentStartObservation{}) || kind != "denied" && got.Registration != integration.AgentStartRegistrationOriginal {
				t.Fatal("handler status/approval confused with registry evidence", got)
			}
			copy, frozen := p, got
			got.Registry = "PRIVATE-mutation"
			if err := os.RemoveAll(root); err != nil {
				t.Fatal(err)
			}
			calls := w.plan.calls.Load()
			if copy.Execute(context.Background()) == nil || p.Observation() != frozen || copy.Observation() != frozen || w.plan.calls.Load() != calls {
				t.Fatal("inspection reread filesystem, mutated shared facts or restored authority")
			}
		})
	}
}
