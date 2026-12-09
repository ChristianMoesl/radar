package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartLogObservationIndependentTargetMetadata(t *testing.T) {
	for _, kind := range []string{"absent", "original", "original_growth", "original_growth_during_probe", "large_sparse", "accepted_created", "created_then_removed", "external_created", "original_removed", "original_replaced", "permission", "symlink", "fifo", "directory", "replaced_during_probe", "removed_during_probe", "appeared_during_probe", "permission_during_probe", "symlink_during_probe", "fifo_during_probe", "cancel_during_probe", "expired_during_probe", "runner_unknown", "missing_declaration"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "runner.log")
			present := kind == "original" || strings.HasPrefix(kind, "original_") || kind == "large_sparse" || kind == "permission" || kind == "replaced_during_probe" || kind == "removed_during_probe" || kind == "permission_during_probe" || kind == "symlink_during_probe" || kind == "fifo_during_probe"
			write := func() {
				t.Helper()
				if err := os.WriteFile(path, []byte("PRIVATE-log-contents"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			grow := func() {
				t.Helper()
				f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				_, err = f.WriteString("PRIVATE-external-growth")
				closeErr := f.Close()
				if err != nil || closeErr != nil {
					t.Fatal(err, closeErr)
				}
			}
			if present {
				write()
			}
			if kind == "large_sparse" {
				if err := os.Truncate(path, 1<<30); err != nil {
					t.Fatal(err)
				}
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			original := p.Preview()
			if kind == "accepted_created" || kind == "created_then_removed" {
				f, err := p.capture.openLog(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			}
			mutate := func(what string) {
				t.Helper()
				switch what {
				case "replaced":
					if err := os.Rename(path, path+".original"); err != nil {
						t.Fatal(err)
					}
					write()
				case "removed":
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				case "permission":
					if err := os.Chmod(path, 0640); err != nil {
						t.Fatal(err)
					}
				case "created", "appeared":
					write()
				case "symlink", "fifo", "directory":
					if present {
						if err := os.Remove(path); err != nil {
							t.Fatal(err)
						}
					}
					var err error
					switch what {
					case "symlink":
						err = os.Symlink(filepath.Join(dir, "config.json"), path)
					case "fifo":
						err = syscall.Mkfifo(path, 0600)
					case "directory":
						err = os.Mkdir(path, 0700)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			switch kind {
			case "original_growth":
				grow()
			case "created_then_removed", "original_removed":
				mutate("removed")
			case "original_replaced":
				mutate("replaced")
			case "external_created":
				mutate("created")
			case "permission", "symlink", "fifo", "directory":
				mutate(kind)
			case "missing_declaration":
				p.capture.runner = integration.AgentStartRunnerPreview{}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			probes := 0
			got := p.capture.observeStart(ctx, captureStopFiles, func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				probes++
				s, err := observeRunner(ctx, r)
				if strings.HasSuffix(kind, "_during_probe") {
					what := strings.TrimSuffix(kind, "_during_probe")
					switch what {
					case "original_growth":
						grow()
					case "cancel":
						cancel()
					case "expired":
						p.capture.expires = time.Now().Add(-time.Second)
					default:
						mutate(what)
					}
				}
				if kind == "runner_unknown" {
					return s, errors.New("PRIVATE-runner-error")
				}
				return s, err
			})
			if kind == "cancel_during_probe" || kind == "expired_during_probe" {
				if got != (integration.AgentStartObservation{}) {
					t.Fatal("late log/other observations survived cancellation", got)
				}
			} else {
				want := integration.AgentStartRunnerLogUnknown
				switch kind {
				case "absent", "runner_unknown":
					want = integration.AgentStartRunnerLogAbsent
				case "original", "original_growth", "original_growth_during_probe", "large_sparse":
					want = integration.AgentStartRunnerLogOriginal
				case "accepted_created":
					want = integration.AgentStartRunnerLogCreated
				}
				runner := integration.AgentStartRunnerAbsent
				if kind == "runner_unknown" {
					runner = integration.AgentStartRunnerUnknown
				}
				if got.RunnerLog != want || got.Registration != integration.AgentStartRegistrationOriginal || got.Runner != runner || got.ObservedAt.IsZero() {
					t.Fatal("log uncertainty erased independent facts or adopted unsafe target", got, want)
				}
			}
			if probes != 1 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 || kind != "missing_declaration" && p.Preview() != original {
				t.Fatal("observation executed/replanned or replaced original disclosure")
			}
			raw, _ := json.Marshal(got)
			for _, private := range []string{"PRIVATE", dir, reg.Entrypoint, "runner.log"} {
				if strings.Contains(string(raw), private) {
					t.Fatal("log target observation disclosed private metadata")
				}
			}
		})
	}
}

func TestNativeStartLogObservationAfterRealChildFailure(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal("native log outcome requires sandbox Node", err)
	}
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "created", true: "original"}[existing], func(t *testing.T) {
			reg, manager, w := nativeStartPlanFixture(t)
			host := filepath.Join(t.TempDir(), "exit.cjs")
			if err := os.WriteFile(host, []byte("process.exitCode = 23;\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", host)
			dir, _ := instanceDir(reg.ID)
			if existing {
				if err := os.WriteFile(filepath.Join(dir, "runner.log"), []byte("PRIVATE"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			requireStartRefusal(t, p.Execute(context.Background()))
			got := p.Observation()
			want := integration.AgentStartRunnerLogCreated
			if existing {
				want = integration.AgentStartRunnerLogOriginal
			}
			if got.Registration != integration.AgentStartRegistrationDesired || got.Runner != integration.AgentStartRunnerAbsent || got.RunnerLog != want || got.ObservedAt.IsZero() {
				t.Fatal("real failed child lost accepted log/intent or became successful startup", got)
			}
			if declaration, _ := p.Preview().Runner.Declaration(); declaration.LogExists != existing {
				t.Fatal("newly observed log replaced original approval policy")
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			if p.Observation() != got || w.plan.calls.Load() != 1 || w.ordinary.Load() != 0 {
				t.Fatal("partial log/intent restored authority or triggered fallback")
			}
		})
	}
}

func TestNativeStartLogObservationSurvivesActualNativeErrorWithoutReplay(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "original"}[existing], func(t *testing.T) {
			reg, manager, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			if existing {
				if err := os.WriteFile(filepath.Join(dir, "runner.log"), []byte("PRIVATE"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				return w.binding, errors.New("PRIVATE-native-error")
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			requireStartRefusal(t, p.Execute(context.Background()))
			got := p.Observation()
			want := integration.AgentStartRunnerLogAbsent
			if existing {
				want = integration.AgentStartRunnerLogOriginal
			}
			if got.RunnerLog != want || got.Registration != integration.AgentStartRegistrationOriginal || got.ObservedAt.IsZero() {
				t.Fatal("native failure erased independently observed log target", got)
			}
			if err := os.Rename(dir, dir+".retained"); err != nil {
				t.Fatal(err)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			if copy := p; copy.Observation() != got || w.plan.calls.Load() != 1 {
				t.Fatal("frozen observation reread state or restored admission")
			}
		})
	}
}
