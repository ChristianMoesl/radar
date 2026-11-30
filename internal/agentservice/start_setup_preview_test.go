package agentservice

import (
	"context"
	"path/filepath"
	"testing"

	"radar/internal/integration"
)

func TestNativeStartPlanSetupPreviewOriginalSnapshotAndRefusal(t *testing.T) {
	for _, kind := range []string{"none", "host", "sandbox", "unknown", "private", "impossible", "counts_only", "mismatched_location", "underreported_bytes", "registration_during_read"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			commands := []integration.AgentStartSetupCommand{{Repository: "/private/repository-a", Path: "/private/member-a", Command: "printf original-first"}, {Repository: "/private/repository-a", Path: "/private/member-a", Command: "printf original-second"}, {Repository: "/private/repository-b", Path: "/private/member-b", Command: "printf original-third"}}
			if kind == "sandbox" {
				reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture"
				dir, _ := instanceDir(reg.ID)
				if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
					t.Fatal(err)
				}
				w.binding, w.plan.binding = reg.Workspace, reg.Workspace
				w.plan.sandbox = integration.AgentStartSandboxPreview{Name: "fixture", Effect: integration.AgentStartSandboxRetain}
				w.plan.mounts, _ = integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: reg.Workspace.Path}})
				w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
			}
			switch kind {
			case "host":
				w.plan.setup, _ = integration.NewAgentStartSetupPreview(integration.AgentStartSetupHost, commands)
			case "sandbox":
				w.plan.setup, _ = integration.NewAgentStartSetupPreview(integration.AgentStartSetupSandbox, commands)
			case "unknown":
				w.plan.setup = integration.AgentStartSetupPreview{}
			case "private":
				w.plan.setup = integration.AgentStartSetupPreview{Location: "private-command", Members: 1, Commands: 1}
			case "counts_only":
				w.plan.setup = integration.AgentStartSetupPreview{Location: integration.AgentStartSetupHost, Members: 2, Commands: 3}
			case "mismatched_location":
				w.plan.setup, _ = integration.NewAgentStartSetupPreview(integration.AgentStartSetupSandbox, commands)
			case "underreported_bytes":
				w.plan.setup, _ = integration.NewAgentStartSetupPreview(integration.AgentStartSetupHost, commands)
				w.plan.size = w.plan.setup.RetainedBytes() - 1
			case "registration_during_read":
				w.plan.setup, _ = integration.NewAgentStartSetupPreview(integration.AgentStartSetupHost, commands)
				w.plan.onSetup = func() {
					changed := reg
					changed.Entrypoint = "private-change"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			case "impossible":
				w.plan.setup = integration.AgentStartSetupPreview{Location: integration.AgentStartSetupHost, Members: 2, Commands: 1}
			}
			want := w.plan.setup
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if !want.ValidFor(reg.Workspace) || kind == "underreported_bytes" || kind == "registration_during_read" {
				requireStartRefusal(t, err)
				if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 {
					t.Fatal("invalid setup preview admitted effects")
				}
				return
			}
			if err != nil || p.Preview().Setup != want || w.plan.reads.Load() != 1 {
				t.Fatal("missing original setup preview", err)
			}
			view := p.Preview()
			view.Setup.Commands = 999
			if want.Commands > 0 {
				c, ok := p.Preview().Setup.Command(1)
				if !ok || c.Command != commands[1].Command {
					t.Fatal("manager lost original ordered command")
				}
				c.Command = "private mutation"
			}
			w.plan.setup = integration.AgentStartSetupPreview{Location: integration.AgentStartSetupNone}
			if p.Preview().Setup != want || w.plan.reads.Load() != 1 {
				t.Fatal("mutable or reread setup preview")
			}
			_ = p.Execute(context.Background()) // Original guard withholds effects.
			if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().Setup != want || w.plan.reads.Load() != 1 {
				t.Fatal("denial refreshed disclosure or executed")
			}
		})
	}
}
