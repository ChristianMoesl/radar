package agentservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/agentruntime"
	"radar/internal/integration"
)

func TestNativeStartRunnerOriginalDeclarationEffectFreeAndBounded(t *testing.T) {
	for _, kind := range []string{"supplied", "override", "relative_entrypoint", "empty_entrypoint", "control_entrypoint", "oversized_entrypoint"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_AGENT_HOST", "")
			if kind == "override" {
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/original runner.js")
			}
			switch kind {
			case "relative_entrypoint":
				reg.Entrypoint = "relative/original entry.ts"
			case "empty_entrypoint":
				reg.Entrypoint = ""
			case "control_entrypoint":
				reg.Entrypoint = "private\nentry"
			case "oversized_entrypoint":
				reg.Entrypoint = strings.Repeat("a", 4097)
			}
			dir, _ := instanceDir(reg.ID)
			if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
				t.Fatal(err)
			}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind == "empty_entrypoint" || kind == "control_entrypoint" || kind == "oversized_entrypoint" {
				requireStartRefusal(t, err)
				if p.capture != nil {
					t.Fatal("invalid runner declaration retained")
				}
			} else {
				if err != nil || !p.Preview().Runner.ValidFor(reg.ID, reg.Workspace) {
					t.Fatal("missing original runner policy", err)
				}
				want := integration.AgentStartRunnerDeclaration{ID: reg.ID, Workspace: reg.Workspace, Node: p.capture.launch.node, HostOverride: os.Getenv("RADAR_AGENT_HOST"), Entrypoint: reg.Entrypoint, WorkingDirectory: p.capture.directory, LogPath: filepath.Join(dir, "runner.log"), DaemonSocket: p.capture.control.socket, RadarBinary: p.capture.control.binary, RadarBinaryOverride: p.capture.control.binaryOverride, DataDirectory: dir, ConfigPath: filepath.Join(dir, "config.json"), ListenerSocket: p.capture.files.socketPath}
				if want.HostOverride == "" {
					want.SuppliedRuntime, err = agentruntime.RunnerPath(filepath.Dir(dir))
					if err != nil {
						t.Fatal(err)
					}
				}
				got, ok := p.Preview().Runner.Declaration()
				if !ok || got != want || p.RetainedBytes() < w.plan.size+p.Preview().Runner.RetainedBytes()+p.capture.launch.retainedBytes() {
					t.Fatal("wrong/unbudgeted original runner declaration")
				}
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/replacement.js")
				frozen, _ := p.Preview().Runner.Declaration()
				got.Node, got.Entrypoint = "mutated", "mutated"
				if frozen != want {
					t.Fatal("inspection reread or adopted current selectors")
				}
				raw, _ := json.Marshal(p.Preview())
				if strings.Contains(string(raw), reg.Entrypoint) || strings.Contains(string(raw), want.Node) || strings.Contains(string(raw), "PRIVATE") {
					t.Fatal("runner declaration leaked to JSON")
				}
			}
			if guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("runner disclosure executed effects")
			}
		})
	}
}
