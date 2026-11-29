package agentservice

import (
	"context"
	"testing"

	"radar/internal/integration"
)

func TestNativeStartPlanSetupPreviewOriginalSnapshotAndRefusal(t *testing.T) {
	for _, kind := range []string{"none", "host", "sandbox", "unknown", "private", "impossible"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			switch kind {
			case "host":
				w.plan.setup = integration.AgentStartSetupPreview{Location: integration.AgentStartSetupHost, Members: 2, Commands: 3}
			case "sandbox":
				w.plan.setup = integration.AgentStartSetupPreview{Location: integration.AgentStartSetupSandbox, Members: 1, Commands: 2}
			case "unknown":
				w.plan.setup = integration.AgentStartSetupPreview{}
			case "private":
				w.plan.setup = integration.AgentStartSetupPreview{Location: "private-command", Members: 1, Commands: 1}
			case "impossible":
				w.plan.setup = integration.AgentStartSetupPreview{Location: integration.AgentStartSetupHost, Members: 2, Commands: 1}
			}
			want := w.plan.setup
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if !want.Valid() {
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
