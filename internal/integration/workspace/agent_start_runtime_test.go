package workspace

import (
	"context"
	"testing"

	"radar/internal/protocol"
)

// Equal names, mounts, ports and public changes must not admit a replacement
// lifetime (or disappearance) under the original retained native startup.
func TestAgentWorkspaceStartRuntimeOriginalLifetimeBeforeAdmission(t *testing.T) {
	for _, kind := range []string{"replaced", "disappeared", "appeared"} {
		t.Run(kind, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			original := runner.live[req.Expected.Sandbox]
			if kind == "appeared" {
				delete(runner.live, req.Expected.Sandbox)
			}
			p := mustWorkspaceStartPlan(t, options, req, runner)
			switch kind {
			case "replaced":
				changed := original
				changed.ID = "private-replacement-lifetime"
				runner.live[req.Expected.Sandbox] = changed
			case "disappeared":
				delete(runner.live, req.Expected.Sandbox)
			case "appeared":
				runner.live[req.Expected.Sandbox] = original
			}
			before := workspaceStartEffects(runner)
			completes := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completes++; return nil })
			if err == nil || binding != (protocol.AgentWorkspaceBinding{}) || completes != 0 {
				t.Fatal("changed original sandbox lifetime admitted startup", binding, completes, err)
			}
			assertWorkspaceStartNoEffects(t, runner, before)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("runtime refusal restored admission")
				return nil
			})
		})
	}
}
