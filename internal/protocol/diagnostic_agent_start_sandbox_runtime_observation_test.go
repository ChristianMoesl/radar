package protocol

import (
	"testing"
	"time"
)

func TestDiagnosticAgentStartSandboxRuntimeFinitePolicyAndHandlerIndependent(t *testing.T) {
	for _, effect := range []string{"none", "retain", "resume", "create", "recreate"} {
		for _, fact := range []string{"unknown", "original_sandbox_lifetime_running", "", "PRIVATE", "created", "absent"} {
			for _, problem := range []string{"none", "native_error", "cancelled_or_timed_out"} {
				t.Run(effect+"/"+fact+"/"+problem, func(t *testing.T) {
					v, q := agentStartContractFixture()
					q.Mode, v.Mode, q.PlanID = "apply", "apply", v.PlanID
					v.OperationID, v.DispatchEvidence, v.ResourceRefreshPending = "operation", "native_start_callback_entered_not_process_outcome", true
					v.Problem, v.Outcome = problem, "native_handler_returned_unverified"
					if problem != "none" {
						v.Outcome = "unverified_may_be_partial"
					}
					if effect != "none" {
						v.Effects.WorkspaceMode, v.Effects.Sandbox, v.Effects.WritableMounts = "sbx", effect, 1
					}
					v.Observation = UnknownDiagnosticAgentStartObservation()
					v.Observation.Evidence = "bounded_native_start_reads"
					v.Observation.Registration = "original_preserved"
					v.Observation.SandboxRuntime = fact
					v.Observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
					valid := problem != "cancelled_or_timed_out" && (fact == "unknown" || (effect == "retain" || effect == "resume") && fact == "original_sandbox_lifetime_running")
					if ValidDiagnosticAgentStart(v, q) != valid {
						t.Fatal("runtime fact inferred creation/ownership, erased uncertainty or accepted private evidence")
					}
				})
			}
		}
	}
	v, q := agentStartContractFixture()
	v.Observation.SandboxRuntime = "original_sandbox_lifetime_running"
	if ValidDiagnosticAgentStart(v, q) {
		t.Fatal("preview inferred runtime outcome")
	}
}
