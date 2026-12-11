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

func TestNativeStartListenerDirectoryObservationPresent(t *testing.T) {
	reg, manager, _ := nativeStartPlanFixture(t)
	p := prepareNativeStart(t, manager, reg, allowStartGuard)
	got := p.capture.observeStart(context.Background(), captureStopFiles, observeRunner)
	if got.ListenerDirectory != integration.AgentStartListenerDirectoryPresent || got.ObservedAt.IsZero() {
		t.Fatal("independent listener-directory metadata fact missing", got)
	}
}

func listenerDirectoryStartFixture(t *testing.T) (Registration, *Manager, *nativeStartWorkspaceFixture, string) {
	t.Helper()
	reg, manager, w := nativeStartPlanFixture(t)
	directory := filepath.Join(filepath.Dir(os.Getenv("RADAR_SOCKET")), "l", "n")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RADAR_SOCKET", filepath.Join(directory, "radar.sock"))
	return reg, manager, w, directory
}

func mutateStartListenerDirectory(t *testing.T, directory, target, change string) {
	t.Helper()
	name := directory
	if target == "parent" {
		name = filepath.Dir(directory)
	}
	var err error
	switch change {
	case "missing", "file", "fifo":
		err = os.RemoveAll(name)
		if err == nil && change == "file" {
			err = os.WriteFile(name, []byte("PRIVATE"), 0600)
		}
		if err == nil && change == "fifo" {
			err = syscall.Mkfifo(name, 0600)
		}
	case "mode":
		err = os.Chmod(name, 0755)
	case "symlink", "replacement":
		err = os.Rename(name, name+".retained")
		if err == nil && change == "symlink" {
			err = os.Symlink(name+".retained", name)
		}
		if err == nil && change == "replacement" {
			err = os.MkdirAll(directory, 0700)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestNativeStartListenerDirectoryReadIsMetadataOnlyAndFailClosed(t *testing.T) {
	for _, target := range []string{"parent", "directory"} {
		for _, change := range []string{"unchanged", "unrelated_write", "mode", "missing", "file", "fifo", "symlink", "replacement", "cancelled", "deadline", "missing_policy", "wrong_target"} {
			t.Run(target+"/"+change, func(t *testing.T) {
				reg, manager, w, directory := listenerDirectoryStartFixture(t)
				p := prepareNativeStart(t, manager, reg, allowStartGuard)
				preview := p.Preview()
				before, err := p.capture.observeListenerDirectory(context.Background())
				if err != nil || !sameStartListenerDirectory(before, before) {
					t.Fatal("original metadata unavailable", err)
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				switch change {
				case "cancelled":
					cancel()
				case "deadline":
					ctx = delayedDeadlineContext{Context: ctx, deadline: time.Now().Add(-time.Second)}
				case "missing_policy":
					p.capture.runner = integration.AgentStartRunnerPreview{}
				case "wrong_target":
					original, _ := p.capture.runner.Declaration()
					original.ListenerSocket += ".other"
					p.capture.runner, err = integration.NewAgentStartRunnerPreview(original)
					if err != nil {
						t.Fatal(err)
					}
				case "unrelated_write":
					// Contents may even be unreadable/blocking. Observation never opens them.
					if err := syscall.Mkfifo(filepath.Join(directory, "PRIVATE-content"), 0600); err != nil {
						t.Fatal(err)
					}
				default:
					mutateStartListenerDirectory(t, directory, target, change)
				}
				after, err := p.capture.observeListenerDirectory(ctx)
				readable := change == "unchanged" || change == "unrelated_write" || change == "mode" || change == "replacement"
				if (err == nil) != readable {
					t.Fatal("unsafe target accepted or real directory rejected", err)
				}
				if sameStartListenerDirectory(before, after) != (change == "unchanged" || change == "unrelated_write") {
					t.Fatal("interval replacement/mode drift hidden or unrelated content rejected")
				}
				if change != "missing_policy" && change != "wrong_target" && p.Preview() != preview || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
					t.Fatal("metadata read changed disclosure or executed work")
				}
				if change == "missing" {
					name := directory
					if target == "parent" {
						name = filepath.Dir(directory)
					}
					if _, err := os.Lstat(name); !os.IsNotExist(err) {
						t.Fatal("observation created missing directory", err)
					}
				}
			})
		}
	}
	if sameStartListenerDirectory(startListenerDirectoryFiles{}, startListenerDirectoryFiles{}) {
		t.Fatal("unknown matched unknown")
	}
}

func TestNativeStartListenerDirectoryObservationIndependentAcrossProbe(t *testing.T) {
	for _, kind := range []string{"present", "external_created", "existing_permissions", "unrelated_write", "runner_unknown", "log_drift", "missing_policy", "directory_symlink", "parent_symlink", "directory_missing", "directory_replacement", "parent_replacement", "directory_mode", "parent_mode", "late_directory_replacement", "late_parent_mode", "cancel_before", "cancel_during_probe", "expired_before", "expired_during_probe"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, directory := listenerDirectoryStartFixture(t)
			if kind == "external_created" {
				if err := os.RemoveAll(directory); err != nil {
					t.Fatal(err)
				}
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			preview := p.Preview()
			if kind == "external_created" {
				if err := os.MkdirAll(directory, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "existing_permissions" {
				mutateStartListenerDirectory(t, directory, "directory", "mode")
			}
			if kind == "missing_policy" {
				p.capture.runner = integration.AgentStartRunnerPreview{}
			}
			if kind == "directory_symlink" {
				mutateStartListenerDirectory(t, directory, "directory", "symlink")
			}
			if kind == "parent_symlink" {
				mutateStartListenerDirectory(t, directory, "parent", "symlink")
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
					target, change, _ := strings.Cut(strings.TrimPrefix(kind, "late_"), "_")
					mutateStartListenerDirectory(t, directory, target, change)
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
					if err := os.WriteFile(filepath.Join(directory, "PRIVATE-content"), []byte("PRIVATE"), 0600); err != nil {
						t.Fatal(err)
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
				case "directory_missing", "directory_replacement", "parent_replacement", "directory_mode", "parent_mode":
					target, change, _ := strings.Cut(kind, "_")
					mutateStartListenerDirectory(t, directory, target, change)
				}
				return status, err
			})
			cancelled := strings.HasPrefix(kind, "cancel_") || strings.HasPrefix(kind, "expired_")
			if cancelled {
				if got != (integration.AgentStartObservation{}) {
					t.Fatal("cancelled/expired reads retained evidence", got)
				}
			} else {
				want := integration.AgentStartListenerDirectoryUnknown
				switch kind {
				case "present", "external_created", "existing_permissions", "unrelated_write", "runner_unknown", "log_drift":
					want = integration.AgentStartListenerDirectoryPresent
				}
				if got.ListenerDirectory != want || got.Registration != integration.AgentStartRegistrationOriginal || got.ObservedAt.IsZero() {
					t.Fatal("directory uncertainty erased independent facts or directory metadata fabricated", got, want)
				}
				if kind == "runner_unknown" && got.Runner != integration.AgentStartRunnerUnknown {
					t.Fatal("directory fact fabricated readiness")
				}
				if kind == "log_drift" && got.RunnerLog != integration.AgentStartRunnerLogUnknown {
					t.Fatal("directory fact fabricated runner log outcome")
				}
			}
			if (kind == "cancel_before" || kind == "expired_before") && (captures != 0 || probes != 0) {
				t.Fatal("expired observation did I/O")
			}
			// Only the missing-policy test deliberately changes the retained runner.
			if kind != "missing_policy" && p.Preview() != preview || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("observation executed or replanned")
			}
			raw, _ := json.Marshal(got)
			if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), directory) {
				t.Fatal("private directory evidence escaped")
			}
		})
	}
}
