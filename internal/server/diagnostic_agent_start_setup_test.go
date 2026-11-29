package server

import (
	"context"
	"testing"

	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalSetupDisclosureAndApproval(t *testing.T) {
	for _, location := range []integration.AgentStartSetupLocation{integration.AgentStartSetupNone, integration.AgentStartSetupHost, integration.AgentStartSetupSandbox} {
		t.Run(string(location), func(t *testing.T) {
			s, _, _, w, q, _, _ := startAdapterFixture(t, "origin")
			w.setup = integration.AgentStartSetupPreview{Location: location}
			if location != integration.AgentStartSetupNone {
				w.setup.Members, w.setup.Commands = 2, 3
			}
			want := w.setup
			v := mustStartPreview(t, s, q)
			if v.setup != want || w.effects != 0 {
				t.Fatal("setup disclosure missing/effectful", v)
			}
			w.setup = integration.AgentStartSetupPreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				if shown.setup != want || shown != v || w.effects != 0 {
					t.Fatal("approval not exact original setup")
				}
				shown.setup.Commands = 999
				return nil
			})
			if err != nil || approvals != 1 || !got.dispatched || got.setup != want || w.effects != 1 {
				t.Fatal("setup disclosure changed/replanned", got, err)
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateRefusesUnknownOrInvalidSetupDisclosure(t *testing.T) {
	for _, bad := range []integration.AgentStartSetupPreview{{}, {Location: "private-command", Members: 1, Commands: 1}, {Location: integration.AgentStartSetupHost, Members: 2, Commands: 1}, {Location: integration.AgentStartSetupNone, Commands: 1}} {
		s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
		v := mustStartPreview(t, s, q)
		provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
			return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes(), preview: func(v integration.AgentStartPreview) integration.AgentStartPreview { v.Setup = bad; return v }}
		}
		if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
			t.Fatal("bad setup disclosure superseded valid admission", err)
		}
	}
}
