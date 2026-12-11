package protocol

import (
	"testing"
	"time"
)

func TestDiagnosticAgentStartLogObservationPolicyAndHandlerIndependent(t *testing.T) {
	for _, policy := range []string{"append_original", "exclusive_create"} {
		for _, log := range []string{"unknown", "original_regular_log_retained", "accepted_created_log_present", "original_log_absence_preserved", "", "PRIVATE", "appended", "created"} {
			for _, problem := range []string{"none", "native_error", "cancelled_or_timed_out"} {
				t.Run(policy+"/"+log+"/"+problem, func(t *testing.T) {
					v, q := agentStartContractFixture()
					q.Mode, v.Mode, q.PlanID = "apply", "apply", v.PlanID
					v.OperationID, v.DispatchEvidence, v.ResourceRefreshPending = "operation", "native_start_callback_entered_not_process_outcome", true
					v.Problem, v.Outcome = problem, "native_handler_returned_unverified"
					if problem != "none" {
						v.Outcome = "unverified_may_be_partial"
					}
					v.Effects.RunnerLog = policy
					v.Observation = DiagnosticAgentStartObservation{Evidence: "bounded_native_start_reads", Registration: "original_preserved", Runner: "unknown", RunnerLog: log, SharedDirectory: "unknown", Registry: "unknown", ListenerDirectory: "unknown", NoteLink: "unknown", WorktreeDirectories: "unknown", SandboxRuntime: "unknown", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano)}
					valid := problem != "cancelled_or_timed_out" && (log == "unknown" || policy == "append_original" && log == "original_regular_log_retained" || policy == "exclusive_create" && (log == "accepted_created_log_present" || log == "original_log_absence_preserved"))
					if ValidDiagnosticAgentStart(v, q) != valid {
						t.Fatal("log observation inferred handler success, contradicted original policy or admitted private/empty evidence")
					}
				})
			}
		}
	}
	v, q := agentStartContractFixture()
	v.Observation.RunnerLog = "original_log_absence_preserved"
	if ValidDiagnosticAgentStart(v, q) {
		t.Fatal("preview/unknown evidence certified original absence")
	}
}
