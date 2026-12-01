package protocol

import (
	"strings"
	"testing"
)

func startRequestFixture() DiagnosticMaintenanceRequest {
	return DiagnosticMaintenanceRequest{Schema: DiagnosticsVersion, Operation: "agent_start", Mode: "preview", Scope: "origin", ParentID: "record", AgentID: "worker", Workspace: "/registered/origin", FeedbackWorkspace: "/registered/feedback"}
}
func TestDiagnosticAgentStartRequestValidatesCompleteCanonicalShape(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		for _, mode := range []string{"preview", "apply"} {
			q := startRequestFixture()
			q.Scope, q.Mode = scope, mode
			if scope == "feedback" {
				q.Workspace = q.FeedbackWorkspace
			}
			if scope == "installation" {
				q.Workspace = ""
			}
			if mode == "apply" {
				q.PlanID = strings.Repeat("a", 64)
			}
			if !ValidDiagnosticAgentStartRequest(q) {
				t.Fatal("valid exact request refused", scope, mode)
			}
			q.ParentID = "7"
			if !ValidDiagnosticAgentStartRequest(q) {
				t.Fatal("numeric selector refused")
			}
		}
	}
	mutations := map[string]func(*DiagnosticMaintenanceRequest){
		"old_schema": func(q *DiagnosticMaintenanceRequest) { q.Schema-- }, "future_schema": func(q *DiagnosticMaintenanceRequest) { q.Schema++ },
		"operation": func(q *DiagnosticMaintenanceRequest) { q.Operation = "agent_stop" }, "agent": func(q *DiagnosticMaintenanceRequest) { q.AgentID = "../worker" }, "empty_agent": func(q *DiagnosticMaintenanceRequest) { q.AgentID = "" }, "long_agent": func(q *DiagnosticMaintenanceRequest) { q.AgentID = strings.Repeat("a", 65) },
		"empty_parent": func(q *DiagnosticMaintenanceRequest) { q.ParentID = "" }, "blank_parent": func(q *DiagnosticMaintenanceRequest) { q.ParentID = " \t" }, "long_parent": func(q *DiagnosticMaintenanceRequest) { q.ParentID = strings.Repeat("x", 513) }, "control_parent": func(q *DiagnosticMaintenanceRequest) { q.ParentID = "record\nother" }, "utf8_parent": func(q *DiagnosticMaintenanceRequest) { q.ParentID = "record\xff" },
		"scope": func(q *DiagnosticMaintenanceRequest) { q.Scope = "all" }, "empty_mode": func(q *DiagnosticMaintenanceRequest) { q.Mode = "" }, "mode": func(q *DiagnosticMaintenanceRequest) { q.Mode = "restart" }, "preview_plan": func(q *DiagnosticMaintenanceRequest) { q.PlanID = strings.Repeat("a", 64) },
		"missing_apply_plan": func(q *DiagnosticMaintenanceRequest) { q.Mode = "apply" }, "upper_plan": func(q *DiagnosticMaintenanceRequest) { q.Mode, q.PlanID = "apply", strings.Repeat("A", 64) }, "invalid_plan": func(q *DiagnosticMaintenanceRequest) { q.Mode, q.PlanID = "apply", strings.Repeat("z", 64) }, "long_plan": func(q *DiagnosticMaintenanceRequest) { q.Mode, q.PlanID = "apply", strings.Repeat("a", 66) },
		"missing_feedback": func(q *DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "" }, "relative_feedback": func(q *DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "registered/feedback" }, "unclean_feedback": func(q *DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "/registered/../feedback" }, "control_feedback": func(q *DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "/registered/\nfeedback" }, "utf8_feedback": func(q *DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "/registered/\xff" }, "long_feedback": func(q *DiagnosticMaintenanceRequest) { q.FeedbackWorkspace = "/" + strings.Repeat("x", 4096) },
		"missing_workspace": func(q *DiagnosticMaintenanceRequest) { q.Workspace = "" }, "relative_workspace": func(q *DiagnosticMaintenanceRequest) { q.Workspace = "registered/origin" }, "unclean_workspace": func(q *DiagnosticMaintenanceRequest) { q.Workspace = "/registered/../origin" }, "control_workspace": func(q *DiagnosticMaintenanceRequest) { q.Workspace = "/registered/\norigin" }, "utf8_workspace": func(q *DiagnosticMaintenanceRequest) { q.Workspace = "/registered/\xff" }, "long_workspace": func(q *DiagnosticMaintenanceRequest) { q.Workspace = "/" + strings.Repeat("x", 4096) },
		"feedback_mismatch": func(q *DiagnosticMaintenanceRequest) { q.Scope = "feedback" }, "installation_selector": func(q *DiagnosticMaintenanceRequest) { q.Scope = "installation" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			q := startRequestFixture()
			mutate(&q)
			if ValidDiagnosticAgentStartRequest(q) {
				t.Fatal("malformed request accepted")
			}
		})
	}
}
