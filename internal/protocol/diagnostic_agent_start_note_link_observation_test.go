package protocol

import (
	"testing"
	"time"
)

func TestDiagnosticAgentStartNoteLinkObservationFinitePolicyAndHandlerIndependent(t *testing.T) {
	for _, policy := range []string{"none", "retain", "attach", "create_attach"} {
		for _, fact := range []string{"unknown", "planned_note_link_and_regular_target_present", "", "PRIVATE", "created", "absent"} {
			for _, problem := range []string{"none", "native_error", "cancelled_or_timed_out"} {
				for _, runner := range []string{"unknown", "matching_listener_present", "no_listener_and_no_live_observed_owner"} {
					t.Run(policy+"/"+fact+"/"+problem+"/"+runner, func(t *testing.T) {
						v, q := agentStartContractFixture()
						q.Mode, v.Mode, q.PlanID = "apply", "apply", v.PlanID
						v.OperationID, v.DispatchEvidence, v.ResourceRefreshPending = "operation", "native_start_callback_entered_not_process_outcome", true
						v.Problem, v.Outcome = problem, "native_handler_returned_unverified"
						if problem != "none" {
							v.Outcome = "unverified_may_be_partial"
						}
						v.Effects.Note = policy
						v.Observation = DiagnosticAgentStartObservation{Evidence: "bounded_native_start_reads", Registration: "original_preserved", Runner: runner, RunnerLog: "unknown", SharedDirectory: "unknown", Registry: "unknown", ListenerDirectory: "unknown", NoteLink: fact, WorktreeDirectories: "unknown", SandboxRuntime: "unknown", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano)}
						valid := problem != "cancelled_or_timed_out" && (fact == "unknown" || policy != "none" && fact == "planned_note_link_and_regular_target_present")
						if ValidDiagnosticAgentStart(v, q) != valid {
							t.Fatal("note-link metadata inferred policy/outcome, erased independent uncertainty or accepted private evidence")
						}
					})
				}
			}
		}
	}
	v, q := agentStartContractFixture()
	v.Observation.NoteLink = "planned_note_link_and_regular_target_present"
	if ValidDiagnosticAgentStart(v, q) {
		t.Fatal("unknown preview evidence inferred a resource fact")
	}
}
