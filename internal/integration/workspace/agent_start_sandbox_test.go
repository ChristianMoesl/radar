package workspace

import (
	"context"
	"encoding/json"
	"radar/internal/integration"
	"radar/internal/protocol"
	"strings"
	"testing"
)

func TestAgentWorkspaceStartSandboxPreviewOriginalEffect(t *testing.T) {
	for _, tc := range []struct {
		kind   string
		effect integration.AgentStartSandboxEffect
	}{
		{"running", integration.AgentStartSandboxRetain}, {"stopped", integration.AgentStartSandboxResume}, {"missing", integration.AgentStartSandboxCreate}, {"mismatched_mounts", integration.AgentStartSandboxRecreate},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			options, req, r := workspaceStartPlanFixture(t)
			actual := r.live[req.Expected.Sandbox]
			switch tc.kind {
			case "stopped":
				actual.Status = "stopped"
				r.live[actual.Name] = actual
			case "missing":
				delete(r.live, actual.Name)
			case "mismatched_mounts":
				actual.Workspaces = append(actual.Workspaces, "/private/unrelated")
				r.live[actual.Name] = actual
			}
			before := workspaceStartEffects(r)
			p := mustWorkspaceStartPlan(t, options, req, r)
			want := integration.AgentStartSandboxPreview{Name: req.Expected.Sandbox, Effect: tc.effect}
			if p.SandboxPreview() != want || !want.ValidFor(*req.Expected) {
				t.Fatal("wrong original sandbox effect", p.SandboxPreview(), want)
			}
			assertWorkspaceStartNoEffects(t, r, before)
			calls := len(r.calls)
			shown := p.SandboxPreview()
			shown.Name = "other"
			shown.Effect = "private"
			if p.SandboxPreview() != want || len(r.calls) != calls {
				t.Fatal("mutable/effectful sandbox inspection")
			}
			raw, _ := json.Marshal(p)
			if string(raw) != "{}" {
				t.Fatal("private capture serialized")
			}
			raw, _ = json.Marshal(p.SandboxPreview())
			if strings.Contains(string(raw), req.Expected.Path) || actual.ID != "" && strings.Contains(string(raw), `"`+actual.ID+`"`) {
				t.Fatal("sandbox disclosure exposed private path/lifetime", string(raw))
			}
			// Real native execution keeps the original snapshot after intentional effects
			// (including creation/resumption), not a freshly observed prospective effect.
			completed := 0
			if b, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil }); err != nil || b != *req.Expected || completed != 1 {
				t.Fatal("original native effect did not complete", b, err)
			}
			if p.SandboxPreview() != want {
				t.Fatal("execution refreshed original disclosure")
			}
			calls = len(r.calls)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("snapshot restored admission")
				return nil
			})
			if p.SandboxPreview() != want || len(r.calls) != calls {
				t.Fatal("replay refreshed or executed")
			}
		})
	}
}
func TestAgentWorkspaceStartSandboxPreviewLocalNoneAndChangedRefusal(t *testing.T) {
	options, req, r, _ := startSetupFixture(t, nil)
	p := captureStartSetup(t, options, req, r)
	want := integration.AgentStartSandboxPreview{Effect: integration.AgentStartSandboxNone}
	if p.SandboxPreview() != want || !want.ValidFor(*req.Expected) {
		t.Fatal("local plan lost known none")
	}
	var zero agentWorkspaceStartPlan
	if zero.SandboxPreview().ValidFor(*req.Expected) {
		t.Fatal("zero capture claimed known none")
	}
	options.Sandbox = true
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
		t.Fatal("changed options completed")
		return nil
	})
	if p.SandboxPreview() != want {
		t.Fatal("refusal refreshed original effect")
	}
}
func TestAgentWorkspaceStartSandboxPreviewIgnoresGenericChanges(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	plan := p.capture.native.plan
	want := p.SandboxPreview()
	calls := len(r.calls)
	plan.Changes = []WorkspaceChange{{Resource: "sandbox", Action: "private-command", Summary: "not authority"}}
	if got := workspaceStartSandboxPreview(plan); got != want || len(r.calls) != calls {
		t.Fatal("generic public display became original effect authority", got)
	}
}
