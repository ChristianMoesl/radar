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

	"radar/internal/protocol"
)

func TestNativeStartPlanRejectsOriginalConfigDriftBeforeGuard(t *testing.T) {
	for _, kind := range []string{"changed_bytes", "same_bytes_replacement", "changed_metadata", "same_metadata_bytes", "formatting"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "config.json")
			original := []byte(`{"private":"original"}`)
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			guards := 0
			p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error { guards++; return errors.New("fixture denied") })
			switch kind {
			case "changed_bytes":
				if err := os.WriteFile(path, []byte(`{"private":"modified"}`), 0600); err != nil {
					t.Fatal(err)
				}
			case "same_bytes_replacement":
				if err := os.WriteFile(path+".replacement", original, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(path+".replacement", path); err != nil {
					t.Fatal(err)
				}
			case "changed_metadata":
				if err := os.Chmod(path, 0640); err != nil {
					t.Fatal(err)
				}
			case "same_metadata_bytes":
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(`{"private":"modified"}`), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "formatting":
				if err := os.WriteFile(path, append(original, '\n'), 0600); err != nil {
					t.Fatal(err)
				}
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			if guards != 0 || w.plan.calls.Load() != 0 {
				t.Fatal("changed original config reached startup guard or native preparation", guards, w.plan.calls.Load())
			}
			assertNativeStartUnchanged(t, reg, before, m)
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

func TestNativeStartConfigCaptureBoundedPrivateAndEffectFree(t *testing.T) {
	for _, kind := range []string{"valid", "maximum", "missing", "fifo", "directory", "symlink", "oversized", "changed_during_capture", "absolute_deadline"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "config.json")
			content := []byte(`{"private_config":"PRIVATE_CONFIG_VALUE"}`)
			if kind == "maximum" {
				content = append(content, []byte(strings.Repeat(" ", protocol.AgentMaxFrameBytes-len(content)))...)
			}
			if err := os.WriteFile(path, content, 0600); err != nil {
				t.Fatal(err)
			}
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			ctx := context.Context(context.Background())
			if kind == "absolute_deadline" {
				ctx = startPlanDeadlineContext{Context: ctx, at: time.Now().Add(-time.Second)}
			}
			if kind == "changed_during_capture" {
				w.plan.onSetup = func() {
					if err := os.WriteFile(path, []byte(`{"changed":true}`), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "missing" || kind == "fifo" || kind == "directory" || kind == "symlink" {
				if err := os.Rename(path, path+".original"); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "fifo":
					if err := syscall.Mkfifo(path, 0600); err != nil {
						t.Fatal(err)
					}
				case "directory":
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				case "symlink":
					if err := os.Symlink(path+".original", path); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "oversized" {
				if err := os.WriteFile(path, []byte(strings.Repeat(" ", protocol.AgentMaxFrameBytes+1)), 0600); err != nil {
					t.Fatal(err)
				}
			}
			guards := 0
			p, err := m.PrepareStart(ctx, reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind == "valid" || kind == "maximum" {
				if err != nil || p.capture == nil || p.capture.config.info == nil || p.RetainedBytes() > w.plan.size+128*1024 {
					t.Fatal("valid bounded config capture refused", err)
				}
				for _, v := range []any{p, p.Preview()} {
					raw, err := json.Marshal(v)
					if err != nil || strings.Contains(string(raw), "PRIVATE_CONFIG_VALUE") || strings.Contains(string(raw), path) {
						t.Fatal("private config evidence exposed", err)
					}
				}
				after, err := os.ReadFile(path)
				if err != nil || string(after) != string(content) {
					t.Fatal("capture rewrote config", err)
				}
			} else {
				requireStartRefusal(t, err)
				if p.capture != nil {
					t.Fatal("unsafe/missing config retained")
				}
			}
			if guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("config capture executed")
			}
			assertNativeStartUnchanged(t, reg, before, m)
		})
	}
}

func TestNativeStartConfigRecheckedAfterGuardAndNativePreparation(t *testing.T) {
	for _, boundary := range []string{"guard", "preparation"} {
		t.Run(boundary, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "config.json")
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			change := func() {
				if err := os.WriteFile(path, []byte(`{"PRIVATE":"changed"}`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			guards := 0
			p := prepareNativeStart(t, m, reg, func(_ context.Context, e func() error) error {
				guards++
				if boundary == "guard" {
					change()
				}
				return e()
			})
			marker := filepath.Join(dir, "accepted-preparation-effect")
			w.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				if err := os.WriteFile(marker, []byte("partial"), 0600); err != nil {
					t.Fatal(err)
				}
				change()
				return reg.Workspace, complete(ctx, reg.Workspace)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			assertNativeStartUnchanged(t, reg, before, m)
			wantCalls := int32(0)
			if boundary == "preparation" {
				wantCalls = 1
			}
			if guards != 1 || w.plan.calls.Load() != wantCalls {
				t.Fatal("wrong admission boundary", guards, w.plan.calls.Load())
			}
			_, err := os.Stat(marker)
			if boundary == "preparation" && err != nil || boundary == "guard" && !os.IsNotExist(err) {
				t.Fatal("partial native effects rolled back or guard refusal dispatched", err)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

func TestNativeStartConfigFinalLaunchAdmissionPreservesAcceptedIntent(t *testing.T) {
	for _, kind := range []string{"bytes", "replacement", "unrelated"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "config.json")
			marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
			quoted, _ := json.Marshal(marker)
			if err := os.WriteFile(host, []byte("require('node:fs').writeFileSync("+string(quoted)+", 'launched');\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", host)
			m.retry[reg.ID] = retryState{attempts: 3}
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			injected := false
			w.lookup = func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
				if !injected {
					if _, err := os.Stat(filepath.Join(dir, "runner.log")); err == nil {
						injected = true
						switch kind {
						case "bytes":
							if err := os.WriteFile(path, []byte(`{"PRIVATE":"changed"}`), 0600); err != nil {
								t.Fatal(err)
							}
						case "replacement":
							if err := os.WriteFile(path+".replacement", []byte(`{}`), 0600); err != nil {
								t.Fatal(err)
							}
							if err := os.Rename(path+".replacement", path); err != nil {
								t.Fatal(err)
							}
						case "unrelated":
							if err := os.WriteFile(filepath.Join(dir, "unrelated"), []byte("safe"), 0600); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
				return reg.Workspace, nil
			}
			requireStartRefusal(t, p.Execute(context.Background())) // Fixture child exits before readiness.
			if !injected {
				t.Fatal("final launch check not reached")
			}
			_, err := os.Stat(marker)
			if kind == "unrelated" && err != nil || kind != "unrelated" && !os.IsNotExist(err) {
				t.Fatal("changed config launched or unrelated write blocked child", err)
			}
			current, err := load(reg.ID)
			if err != nil || !current.Desired {
				t.Fatal("late config refusal rolled back accepted desired intent", err)
			}
			if _, ok := m.retry[reg.ID]; ok {
				t.Fatal("late refusal restored retry")
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}
