package server

import (
	"context"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func TestDiagnosticAgentStartPrivateRequestShapeRefusalPreservesPriorPlan(t *testing.T) {
	s, _, provider, w, q, file, pending := startAdapterFixture(t, "origin")
	original := mustStartPreview(t, s, q)
	before := s.store.Revision()
	mutations := map[string]func(*protocol.DiagnosticMaintenanceRequest){
		"feedback_mismatch":     func(q *protocol.DiagnosticMaintenanceRequest) { q.Scope = "feedback" },
		"control_feedback":      func(q *protocol.DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "/PRIVATE/\nfeedback" },
		"unclean_feedback":      func(q *protocol.DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "/PRIVATE/../feedback" },
		"control_scope":         func(q *protocol.DiagnosticMaintenanceRequest) { q.Workspace = "/PRIVATE/\norigin" },
		"invalid_parent":        func(q *protocol.DiagnosticMaintenanceRequest) { q.ParentID = "record\xff" },
		"installation_selector": func(q *protocol.DiagnosticMaintenanceRequest) { q.Scope = "installation" },
		"wrong_schema":          func(q *protocol.DiagnosticMaintenanceRequest) { q.Schema++ },
	}
	for kind, mutate := range mutations {
		t.Run(kind, func(t *testing.T) {
			bad := q
			mutate(&bad)
			if validDiagnosticAgentStartRequest(bad, "worker") {
				t.Fatal("malformed request passed shared shape gate")
			}
			got, err := s.prepareDiagnosticAgentStart(context.Background(), bad, "worker")
			if err == nil || got.planID != "" || strings.Contains(err.Error(), "PRIVATE") || provider.prepares != 1 || w.captures != 1 || w.effects != 0 || *pending || stopDesired(t, file) || s.store.Revision() != before || len(s.cleanupPlans) != 1 || s.cleanupPlans[original.taskID].id != original.planID {
				t.Fatal("malformed request leaked or changed native admission", err)
			}
		})
	}
	// Valid syntax cannot authorize native startup: the original exact registration
	// and approval safeguards remain required after the shared pure shape gate.
	if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, original), "worker", nil); err == nil || w.effects != 0 || provider.prepares != 1 || len(s.cleanupPlans) != 0 {
		t.Fatal("syntax substituted for fresh approval")
	}
}
