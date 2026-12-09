package protocol

import (
	"strings"
	"testing"
	"time"
)

func agentStartContractFixture() (DiagnosticAgentStart, DiagnosticMaintenanceRequest) {
	q := DiagnosticMaintenanceRequest{Schema: DiagnosticsVersion, Operation: "agent_start", Mode: "preview", Scope: "origin", ParentID: "record", AgentID: "worker"}
	v := DiagnosticAgentStart{Schema: DiagnosticsVersion, Operation: "agent_start", Mode: "preview", Scope: "origin", RecordID: "record", TaskID: 7, AgentID: "worker", FeedbackWorkspaceID: "feedback", ScopeWorkspaceID: "origin", AgentWorkspaceID: "origin", Evidence: "native_exact_agent_start_plan_not_consent", PlanID: strings.Repeat("a", 64), ExpiresAt: time.Now().Add(30 * time.Second).UTC().Format(time.RFC3339Nano), Revision: 1, DesiredBefore: true, RunningBefore: false, DispatchEvidence: "not_dispatched", Problem: "none", Outcome: "not_attempted", Observation: UnknownDiagnosticAgentStartObservation(), Effects: startEffectsContractFixture(), Limitations: DiagnosticAgentStartLimitations()}
	return v, q
}
func TestDiagnosticAgentStartFiniteContract(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		for _, mode := range []string{"preview", "apply"} {
			t.Run(scope+"/"+mode, func(t *testing.T) {
				v, q := agentStartContractFixture()
				v.Scope, q.Scope = scope, scope
				if scope == "installation" {
					v.ScopeWorkspaceID = ""
				}
				if scope == "feedback" {
					v.ScopeWorkspaceID, v.AgentWorkspaceID = "feedback", "feedback"
				}
				if mode == "apply" {
					q.Mode, v.Mode = "apply", "apply"
					q.PlanID = v.PlanID
					v.OperationID = "operation"
					v.DispatchEvidence = "native_start_callback_entered_not_process_outcome"
					v.ResourceRefreshPending = true
					v.Outcome = "native_handler_returned_unverified"
				}
				if !ValidDiagnosticAgentStart(v, q) {
					t.Fatal("valid handler contract refused")
				}
				q.ParentID = "7"
				if !ValidDiagnosticAgentStart(v, q) {
					t.Fatal("exact numeric task parent refused")
				}
				if mode == "apply" {
					for _, problem := range []string{"native_error", "cancelled_or_timed_out"} {
						v.Problem, v.Outcome = problem, "unverified_may_be_partial"
						if !ValidDiagnosticAgentStart(v, q) {
							t.Fatal("partial uncertainty refused")
						}
					}
				}
			})
		}
	}
	changes := map[string]func(*DiagnosticAgentStart, *DiagnosticMaintenanceRequest){
		"running_capture": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.RunningBefore = true },
		"old_request":     func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { q.Schema-- }, "old_view": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.Schema-- },
		"parent": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { q.ParentID = "other" }, "agent": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { q.AgentID = "other" },
		"unknown_agent": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) {
			v.AgentID, q.AgentID = "PRIVATE bad/id", "PRIVATE bad/id"
		}, "scope": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.Scope = "installation" },
		"foreign_workspace": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.AgentWorkspaceID = "other" }, "feedback_identity": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) {
			q.Scope, v.Scope = "feedback", "feedback"
		},
		"expiry": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) {
			v.ExpiresAt = time.Now().Add(-time.Second).UTC().Format(time.RFC3339Nano)
		}, "extended": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) {
			v.ExpiresAt = time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)
		},
		"plan": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.PlanID = strings.Repeat("A", 64) }, "revision": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.Revision = 9007199254740992 },
		"task": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.TaskID = 0 }, "private_error": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.Problem = "PRIVATE" },
		"outcome": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.Outcome = "process_exited" }, "dispatch": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) {
			v.DispatchEvidence = "native_start_callback_entered_not_process_outcome"
		},
		"pending": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.ResourceRefreshPending = true }, "operation": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.OperationID = "operation" },
		"limitations": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.Limitations[0] = "PRIVATE" }, "empty_feedback": func(v *DiagnosticAgentStart, q *DiagnosticMaintenanceRequest) { v.FeedbackWorkspaceID = "" },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			v, q := agentStartContractFixture()
			change(&v, &q)
			if ValidDiagnosticAgentStart(v, q) {
				t.Fatal("invalid contract accepted")
			}
		})
	}
}
