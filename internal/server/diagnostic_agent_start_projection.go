package server

import (
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

// Pure finite projection for the staged response contract. No public dispatcher
// calls it: startup stays unsupported until actual fresh approval/outcome binding
// exists. It accepts no executor, performs no reads and retains no authority.
func projectDiagnosticAgentStart(v diagnosticAgentStartView, q protocol.DiagnosticMaintenanceRequest) (protocol.DiagnosticAgentStart, error) {
	if !protocol.ValidDiagnosticAgentStartRequest(q) {
		return protocol.DiagnosticAgentStart{}, diagnosticAgentStartUnavailable()
	}
	effects, err := projectDiagnosticAgentStartEffects(v)
	if err != nil {
		return protocol.DiagnosticAgentStart{}, diagnosticAgentStartUnavailable()
	}
	view := protocol.DiagnosticAgentStart{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: v.mode, Scope: v.scope, RecordID: v.record, TaskID: v.taskID, AgentID: v.agent, FeedbackWorkspaceID: v.feedback, AgentWorkspaceID: v.workspace, Evidence: "native_exact_agent_start_plan_not_consent", PlanID: v.planID, ExpiresAt: v.expiresAt, Revision: v.revision, DesiredBefore: v.desired, RunningBefore: false, DispatchEvidence: "not_dispatched", Problem: v.problem, Outcome: "not_attempted", OperationID: v.operationID, ResourceRefreshPending: v.dispatched, Observation: protocol.UnknownDiagnosticAgentStartObservation(), Effects: effects, Limitations: protocol.DiagnosticAgentStartLimitations()}
	if v.scope != "installation" {
		view.ScopeWorkspaceID = v.workspace
	}
	if v.dispatched {
		view.DispatchEvidence, view.Outcome = "native_start_callback_entered_not_process_outcome", v.outcome
		o := v.observation
		if o != (integration.AgentStartObservation{}) {
			view.Observation = protocol.UnknownDiagnosticAgentStartObservation()
			view.Observation.Evidence = "bounded_native_start_reads"
			if o.Registration != "" {
				view.Observation.Registration = string(o.Registration)
			}
			if o.Runner != "" {
				view.Observation.Runner = string(o.Runner)
			}
			if o.RunnerLog != "" {
				view.Observation.RunnerLog = string(o.RunnerLog)
			}
			if o.SharedDirectory != "" {
				view.Observation.SharedDirectory = string(o.SharedDirectory)
			}
			if o.Registry != "" {
				view.Observation.Registry = string(o.Registry)
			}
			if o.ListenerDirectory != "" {
				view.Observation.ListenerDirectory = string(o.ListenerDirectory)
			}
			if o.NoteLink != "" {
				view.Observation.NoteLink = string(o.NoteLink)
			}
			if o.SandboxRuntime != "" {
				view.Observation.SandboxRuntime = string(o.SandboxRuntime)
			}
			if o.WorktreeDirectories != "" {
				view.Observation.WorktreeDirectories = string(o.WorktreeDirectories)
			}
			if !o.ObservedAt.IsZero() {
				view.Observation.ObservedAt = o.ObservedAt.UTC().Format(time.RFC3339Nano)
			}
		}
	}
	if !protocol.ValidDiagnosticAgentStart(view, q) {
		return protocol.DiagnosticAgentStart{}, diagnosticAgentStartUnavailable()
	}
	return view, nil
}
