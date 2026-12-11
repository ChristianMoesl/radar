package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartObservationRejectsUnsafeAndIntervalDrift(t *testing.T) {
	for _, kind := range []string{"original", "desired", "private_extension", "registration_missing", "registration_fifo", "registration_symlink", "registration_oversized", "registration_ambiguous", "changed_definition", "owner_live", "owner_invalid", "owner_fifo", "socket_symlink", "probe_error", "listener_present", "wrong_peer", "private_files", "probe_bound", "registration_replaced_during_probe", "owner_replaced_during_probe", "listener_appears_during_probe", "root_replaced_during_probe", "instance_replaced_during_probe", "cancel_during_probe", "absolute_deadline", "expire_during_capture", "expire_during_probe", "caller_deadline", "native_deadline", "expire_during_final_capture"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, _ := nativeStartPlanFixture(t)
			plan, err := manager.PrepareStart(context.Background(), reg.ID, reg.Workspace, allowStartGuard)
			if err != nil {
				t.Fatal(err)
			}
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "registration.json")
			desired := reg
			desired.Desired = true
			if kind != "original" {
				if err := atomicJSON(path, desired); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var observationCtx context.Context = ctx
			if kind == "native_deadline" {
				plan.capture.expires = time.Now().Add(time.Second)
			}
			if kind == "caller_deadline" {
				var done context.CancelFunc
				observationCtx, done = context.WithDeadline(ctx, time.Now().Add(time.Second))
				defer done()
			}
			if kind == "absolute_deadline" {
				observationCtx = delayedDeadlineContext{Context: ctx, deadline: time.Now().Add(-time.Second)}
			}
			switch kind {
			case "private_extension":
				raw, _ := json.Marshal(desired)
				raw = append(raw[:len(raw)-1], []byte(`,"private_extension":{"body":"private-value"}}`)...)
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "registration_missing", "registration_fifo", "registration_symlink":
				if err := os.Rename(path, path+".retained"); err != nil {
					t.Fatal(err)
				}
				if kind == "registration_fifo" {
					if err := syscall.Mkfifo(path, 0600); err != nil {
						t.Fatal(err)
					}
				} else if kind == "registration_symlink" {
					if err := os.Symlink(path+".retained", path); err != nil {
						t.Fatal(err)
					}
				}
			case "registration_oversized":
				if err := os.WriteFile(path, []byte(strings.Repeat(" ", (1<<20)+1)), 0600); err != nil {
					t.Fatal(err)
				}
			case "registration_ambiguous":
				if err := os.WriteFile(path, ambiguousRegistrationMembers(desired)["registration_desired_duplicate"], 0600); err != nil {
					t.Fatal(err)
				}
			case "changed_definition":
				desired.Entrypoint = "private-replacement"
				if err := atomicJSON(path, desired); err != nil {
					t.Fatal(err)
				}
			case "listener_present":
				nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"worker"}`, nativeStatusSnapshot(reg))
			case "wrong_peer":
				nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"other"}`, nativeStatusSnapshot(reg))
			case "private_files":
				if err := os.Remove(filepath.Join(dir, "config.json")); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"snapshot.json", "ingress.token", "collection.json", "schedules.json", "config.json"} {
					if err := syscall.Mkfifo(filepath.Join(dir, name), 0600); err != nil {
						t.Fatal(err)
					}
				}
			case "owner_live":
				if err := os.WriteFile(filepath.Join(dir, "pid"), []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
					t.Fatal(err)
				}
			case "owner_invalid":
				if err := os.WriteFile(filepath.Join(dir, "pid"), []byte("private-invalid-owner"), 0600); err != nil {
					t.Fatal(err)
				}
			case "owner_fifo":
				if err := syscall.Mkfifo(filepath.Join(dir, "pid"), 0600); err != nil {
					t.Fatal(err)
				}
			case "socket_symlink":
				socket, _ := socketPath(reg.ID)
				if err := os.Symlink(path, socket); err != nil {
					t.Fatal(err)
				}
			}
			captures, probes := 0, 0
			capture := func(id string) (stopFiles, Registration, error) {
				captures++
				files, reg, err := captureStopFiles(id)
				if kind == "expire_during_capture" || kind == "expire_during_final_capture" && captures == 2 {
					plan.capture.expires = time.Now().Add(-time.Second)
				}
				return files, reg, err
			}
			probe := func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				probes++
				deadline, ok := ctx.Deadline()
				if !ok || deadline.After(time.Now().Add(5*time.Second)) {
					t.Fatal("observation renewed/bypassed five-second cap")
				}
				if (kind == "caller_deadline" || kind == "native_deadline") && deadline.After(time.Now().Add(time.Second)) {
					t.Fatal("observation renewed caller deadline")
				}
				s, err := observeRunner(ctx, r)
				switch kind {
				case "probe_bound":
					return s, nil
				case "probe_error":
					return s, errors.New("private-peer-error")
				case "registration_replaced_during_probe":
					if err := atomicJSON(path, desired); err != nil {
						t.Fatal(err)
					}
				case "owner_replaced_during_probe":
					if err := os.WriteFile(filepath.Join(dir, "pid"), []byte("987654"), 0600); err != nil {
						t.Fatal(err)
					}
				case "listener_appears_during_probe":
					nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"worker"}`, nativeStatusSnapshot(reg))
				case "root_replaced_during_probe", "instance_replaced_during_probe":
					target := dir
					if kind == "root_replaced_during_probe" {
						target = filepath.Dir(dir)
					}
					if err := os.Rename(target, target+".retained"); err != nil {
						t.Fatal(err)
					}
					if err := os.MkdirAll(dir, 0700); err != nil {
						t.Fatal(err)
					}
					old := filepath.Join(target+".retained", "registration.json")
					if kind == "root_replaced_during_probe" {
						old = filepath.Join(target+".retained", reg.ID, "registration.json")
					}
					if err := os.Link(old, path); err != nil {
						t.Fatal(err)
					}
				case "expire_during_probe":
					plan.capture.expires = time.Now().Add(-time.Second)
				case "cancel_during_probe":
					cancel()
				}
				return s, err
			}
			got := plan.capture.observeStart(observationCtx, capture, probe)
			switch kind {
			case "original", "desired", "private_extension", "owner_live", "owner_invalid", "probe_error", "listener_present", "wrong_peer", "private_files", "probe_bound", "caller_deadline", "native_deadline":
				registration, runner := integration.AgentStartRegistrationDesired, integration.AgentStartRunnerAbsent
				if kind == "original" {
					registration = integration.AgentStartRegistrationOriginal
				}
				if kind == "owner_live" || kind == "owner_invalid" || kind == "probe_error" || kind == "wrong_peer" {
					runner = integration.AgentStartRunnerUnknown
				}
				if kind == "listener_present" {
					runner = integration.AgentStartRunnerPresent
				}
				if got.Registration != registration || got.Runner != runner || got.ObservedAt.IsZero() {
					t.Fatal("unsafe/unknown owner evidence became absence or valid fact lost", got)
				}
			default:
				if got != (integration.AgentStartObservation{}) {
					t.Fatal("unsafe/changed/cancelled evidence remained usable", got)
				}
			}
			if kind == "absolute_deadline" && (captures != 0 || probes != 0) || kind == "expire_during_capture" && (captures != 1 || probes != 0) {
				t.Fatal("observation crossed absolute expiry", captures, probes)
			}
		})
	}
}

func TestNativeStartObservationImmutableOneUseAndConcurrentCopies(t *testing.T) {
	if (StartPlan{}).Observation() != (integration.AgentStartObservation{}) {
		t.Fatal("zero plan fabricated evidence")
	}
	for _, kind := range []string{"cancelled", "expired", "busy", "denied", "skipped", "drift", "concurrent", "native_error", "guard_error"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w := nativeStartPlanFixture(t)
			entered, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			defer unblock()
			plan := prepareNativeStart(t, manager, reg, func(_ context.Context, execute func() error) error {
				if kind == "denied" {
					return errors.New("private-denied")
				}
				if kind == "skipped" {
					return nil
				}
				if kind == "concurrent" {
					close(entered)
					<-release
				}
				err := execute()
				if kind == "guard_error" {
					return errors.New("private-guard-error")
				}
				return err
			})
			w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				return reg.Workspace, errors.New("private-native-error")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch kind {
			case "cancelled":
				cancel()
			case "expired":
				plan.capture.expires = time.Now().Add(-time.Second)
			case "busy":
				manager.mu.Lock()
				defer manager.mu.Unlock()
			case "drift":
				registrationAdmissionDrift(t, reg, "extension")
			case "concurrent":
				done := make(chan error, 1)
				go func() { done <- plan.Execute(ctx) }()
				select {
				case <-entered:
				case <-time.After(3 * time.Second):
					t.Fatal("guard never entered")
				}
				var wg sync.WaitGroup
				for range 8 {
					wg.Go(func() {
						copy := plan
						if copy.Observation() != (integration.AgentStartObservation{}) || copy.Execute(ctx) == nil {
							t.Error("in-flight copy fabricated evidence/replayed")
						}
					})
				}
				wg.Wait()
				unblock()
				if <-done == nil {
					t.Fatal("native failure became success")
				}
			}
			if kind != "concurrent" && plan.Execute(ctx) == nil {
				t.Fatal("refused/failed execution succeeded")
			}
			got := plan.Observation()
			attempted := kind == "concurrent" || kind == "native_error" || kind == "guard_error"
			if attempted {
				if got.Registration != integration.AgentStartRegistrationOriginal || got.Runner != integration.AgentStartRunnerAbsent || got.RunnerLog != integration.AgentStartRunnerLogAbsent || got.ListenerDirectory != integration.AgentStartListenerDirectoryPresent || got.ObservedAt.IsZero() {
					t.Fatal("handler failure erased independent reads", got)
				}
			} else if got != (integration.AgentStartObservation{}) {
				t.Fatal("pre-native refusal fabricated evidence", got)
			}
			copy, frozen := plan, got
			got.Runner = integration.AgentStartRunnerPresent
			got.RunnerLog = integration.AgentStartRunnerLogCreated
			got.ListenerDirectory = integration.AgentStartListenerDirectoryUnknown
			cancel()
			dir, _ := instanceDir(reg.ID)
			if err := os.Rename(dir, dir+".retained"); err != nil {
				t.Fatal(err)
			}
			calls := w.plan.calls.Load()
			if copy.Execute(context.Background()) == nil || plan.Observation() != frozen || copy.Observation() != frozen || w.plan.calls.Load() != calls {
				t.Fatal("observation inspected disk, mutated shared facts or restored authority")
			}
			raw, _ := json.Marshal(plan)
			if string(raw) != "{}" {
				t.Fatal("serialized authority")
			}
			raw, _ = json.Marshal(frozen)
			for _, private := range []string{reg.ID, dir, reg.Entrypoint, "private", "987654"} {
				if private != "" && strings.Contains(string(raw), private) {
					t.Fatal("private observation leaked", string(raw))
				}
			}
		})
	}
}
