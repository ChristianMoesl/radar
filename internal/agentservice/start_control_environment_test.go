package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func TestNativeStartControlEnvironmentDriftConsumesBeforeEffects(t *testing.T) {
	for _, phase := range []string{"before_apply", "inside_guard", "during_workspace"} {
		for _, kind := range []string{"binary_changed", "binary_added", "binary_removed", "binary_same_path_selector_changed", "daemon_socket_changed"} {
			t.Run(phase+"/"+kind, func(t *testing.T) {
				reg, m, w := nativeStartPlanFixture(t)
				t.Setenv("RADAR_BINARY", "/PRIVATE/original/radar")
				if kind == "binary_added" || kind == "binary_same_path_selector_changed" {
					t.Setenv("RADAR_BINARY", "")
				}
				socket := os.Getenv("RADAR_SOCKET")
				executable, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				change := func() {
					switch kind {
					case "binary_changed", "binary_added":
						t.Setenv("RADAR_BINARY", "/PRIVATE/replacement/radar")
					case "binary_removed":
						t.Setenv("RADAR_BINARY", "")
					case "binary_same_path_selector_changed":
						t.Setenv("RADAR_BINARY", executable)
					case "daemon_socket_changed":
						t.Setenv("RADAR_SOCKET", filepath.Join(filepath.Dir(socket), "PRIVATE-replacement.sock"))
					}
				}
				before := startFixtureRegistration(t, reg)
				m.retry[reg.ID] = retryState{attempts: 3}
				// Trap even the unfixed continuation: no runner or desired write.
				w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
					return w.binding, errors.New("private workspace trap")
				}
				guards := 0
				p := prepareNativeStart(t, m, reg, func(_ context.Context, execute func() error) error {
					guards++
					if phase == "inside_guard" {
						change()
					}
					return execute()
				})
				if phase == "before_apply" {
					change()
				}
				if phase == "during_workspace" {
					w.plan.execute = func(ctx context.Context, _ func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
						change()
						if p.capture.current(ctx) {
							t.Error("changed original control environment remains admitted")
						}
						return w.binding, errors.New("private workspace trap")
					}
				}
				requireStartRefusal(t, p.Execute(context.Background()))
				wantGuards, wantCalls := 1, int32(0)
				if phase == "before_apply" {
					wantGuards = 0
				}
				if phase == "during_workspace" {
					wantCalls = 1
				}
				if guards != wantGuards || w.plan.calls.Load() != wantCalls || w.ordinary.Load() != 0 {
					t.Fatal("control drift reached effects or fallback", guards, w.plan.calls.Load())
				}
				assertNativeStartUnchanged(t, reg, before, m)
				requireStartRefusal(t, p.Execute(context.Background()))
				if guards != wantGuards || w.plan.calls.Load() != wantCalls {
					t.Fatal("control drift restored retry admission")
				}
			})
		}
	}
}

func TestNativeStartControlEnvironmentUnsafeCaptureRefuses(t *testing.T) {
	for _, kind := range []string{"binary_relative", "binary_unclean", "binary_control", "binary_utf8", "binary_oversized", "socket_control", "socket_utf8", "socket_oversized"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_BINARY", "")
			// Establish that unrelated native prerequisites are available.
			_ = prepareNativeStart(t, m, reg, allowStartGuard)
			socketDirectory := filepath.Dir(os.Getenv("RADAR_SOCKET"))
			switch kind {
			case "binary_relative":
				t.Setenv("RADAR_BINARY", "relative/radar")
			case "binary_unclean":
				t.Setenv("RADAR_BINARY", "/PRIVATE/../radar")
			case "binary_control":
				t.Setenv("RADAR_BINARY", "/PRIVATE/ra\ndar")
			case "binary_utf8":
				t.Setenv("RADAR_BINARY", "/PRIVATE/\xffradar")
			case "binary_oversized":
				t.Setenv("RADAR_BINARY", "/"+strings.Repeat("a", 4096))
			case "socket_control":
				t.Setenv("RADAR_SOCKET", filepath.Join(socketDirectory, "PRIVATE\n.sock"))
			case "socket_utf8":
				t.Setenv("RADAR_SOCKET", filepath.Join(socketDirectory, "PRIVATE\xff.sock"))
			case "socket_oversized":
				t.Setenv("RADAR_SOCKET", filepath.Join(socketDirectory, strings.Repeat("a", 4096)))
			}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			requireStartRefusal(t, err)
			if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("unsafe control environment retained or executed")
			}
		})
	}
}

func TestNativeStartControlEnvironmentOriginalDisclosureAndNativeChild(t *testing.T) {
	for _, kind := range []string{"default_binary", "override_binary", "unrelated_environment", "binary_drift", "daemon_socket_drift"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_BINARY", "")
			if kind == "override_binary" {
				t.Setenv("RADAR_BINARY", "/PRIVATE/original/radar")
			}
			t.Setenv("RADAR_TEST_NATIVE_CONTROL_CONTEXT", "original")
			dir, _ := instanceDir(reg.ID)
			marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
			quoted, _ := json.Marshal(marker)
			// Write only explicit non-secret fixture selectors, never an env dump.
			script := "require('node:fs').writeFileSync(" + string(quoted) + ",JSON.stringify({socket:process.env.RADAR_SOCKET,binary:process.env.RADAR_BINARY,other:process.env.RADAR_TEST_NATIVE_CONTROL_CONTEXT}));\n"
			if err := os.WriteFile(host, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", host)
			m.retry[reg.ID] = retryState{attempts: 3}
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			original, known := p.Preview().Runner.Declaration()
			executable, err := os.Executable()
			wantBinary := executable
			if kind == "override_binary" {
				wantBinary = "/PRIVATE/original/radar"
			}
			if err != nil || !known || original.RadarBinary != wantBinary || original.RadarBinaryOverride != (kind == "override_binary") || original.DaemonSocket != os.Getenv("RADAR_SOCKET") {
				t.Fatal("original control declaration missing", err)
			}
			raw, err := json.Marshal(p.Preview())
			if err != nil || strings.Contains(string(raw), original.DaemonSocket) || strings.Contains(string(raw), original.RadarBinary) {
				t.Fatal("control paths leaked to JSON", err)
			}
			injected := false
			w.lookup = func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
				if !injected {
					if _, err := os.Stat(filepath.Join(dir, "runner.log")); err == nil {
						injected = true
						switch kind {
						case "binary_drift":
							t.Setenv("RADAR_BINARY", "/PRIVATE/replacement/radar")
						case "daemon_socket_drift":
							t.Setenv("RADAR_SOCKET", filepath.Join(filepath.Dir(original.DaemonSocket), "PRIVATE-replacement.sock"))
						case "unrelated_environment":
							t.Setenv("RADAR_TEST_NATIVE_CONTROL_CONTEXT", "changed")
						}
					}
				}
				return reg.Workspace, nil
			}
			requireStartRefusal(t, p.Execute(context.Background())) // Fixture exits before readiness.
			if !injected {
				t.Fatal("final control admission was not reached")
			}
			data, err := os.ReadFile(marker)
			if kind == "binary_drift" || kind == "daemon_socket_drift" {
				if !os.IsNotExist(err) {
					t.Fatal("changed control selector launched a child", err)
				}
			} else {
				var child struct{ Socket, Binary, Other string }
				other := "original"
				if kind == "unrelated_environment" {
					other = "changed"
				}
				if err != nil || json.Unmarshal(data, &child) != nil || child.Socket != original.DaemonSocket || child.Binary != original.RadarBinary || child.Other != other {
					t.Fatal("native child lost original selectors or ordinary inherited context", err)
				}
			}
			current, err := load(reg.ID)
			if err != nil || !current.Desired {
				t.Fatal("late control refusal rolled back accepted intent", err)
			}
			if _, exists := m.retry[reg.ID]; exists {
				t.Fatal("late control refusal restored retry")
			}
			if got, ok := p.Preview().Runner.Declaration(); !ok || got != original {
				t.Fatal("control inspection adopted new environment")
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

func TestNativeStartControlEnvironmentOrdinaryRelativeBinaryUnchanged(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	m.workspace = nativeStartDirectoryOrdinaryWorkspace{nativeStartWorkspaceFixture: w, change: func() { t.Setenv("RADAR_BINARY", "relative/radar") }}
	marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
	quoted, _ := json.Marshal(marker)
	if err := os.WriteFile(host, []byte("require('node:fs').writeFileSync("+string(quoted)+",process.env.RADAR_BINARY);\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RADAR_AGENT_HOST", host)
	if err := m.start(context.Background(), reg, protocol.AgentRequest{}); err == nil {
		t.Fatal("fixture unexpectedly became ready")
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "relative/radar" {
		t.Fatal("ordinary binary override policy changed", err)
	}
}
