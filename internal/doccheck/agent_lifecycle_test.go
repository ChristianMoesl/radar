package doccheck

import (
	"strings"
	"testing"
)

func TestDocumentationNativeRemovalAbsoluteExpiryBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/integrations/pi-agent-removal.md",
		"Absolute caller deadlines apply", "even before context\ntimer notification", "expiry during pause",
		"expiry during unlink cannot certify success", "Accepted effects are not rolled back",
		"stops further\ncheckpoint reads", "withholds the entire observation",
		"earliest original expiry, caller deadline", "five-second cap", "own deferred cancellation",
	)
}

func TestDocumentationAgentWorkspaceIntentMemberAuthority(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"Retained `workspace.json` intent", "nested binding/note", "prepared-note objects", "no duplicates",
		"escaped duplicates", "case-folded aliases", "before workspace planning", "never normalize or repair",
		"unknown private extension", "no persisted version/layout",
		"does not establish cross-request retained startup admission or retry consent",
	)
}

func TestDocumentationAgentWorkspaceIntentContinuity(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"original ownership-intent bytes", "at plan admission, before/after sandbox resumption",
		"after successful runner completion", "from the accepted full plan, not a later disk read",
		"new preview also refuses concurrent intent publication", "no-follow", "nonblocking regular-leaf reads",
		"original byte length plus one", "no new persisted size limit", "same-identity reformatting",
		"Stable private extensions remain accepted", "not a filesystem reservation, per-effect atomicity",
		"changes restored between checks", "not rolled back or proved absent",
		"cross-request startup authority is established",
	)
}

func TestDocumentationNativeStopIndependentObservation(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"private native stop plan", "immutable shared `Observation()`", "matching stopped",
		"captured snapshot-PID liveness", "observed registration/owner/socket leaves",
		"Inspection is memory-only", "Schema 44 now projects only this finite evidence",
		"separately from the unchanged handler outcome", "Unknown\nobservations stay unknown",
	)
}

func TestDocumentationNativeStopRemoveGuardLifetime(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"Stop and removal close and drain their shared", "before releasing manager serialization",
		"including guard panic", "A recovered native callback panic remains failure",
		"Already-entered callbacks drain without rollback",
		"an asynchronous caller fresh scope or resource admission",
	)
}

func TestDocumentationAgentStopInterruptionConsentBoundary(t *testing.T) {
	doc := requireDocumentContains(t, "docs/integrations/pi-agent-stop.md",
		"schema 44", "section `agent_stop`", "registered `agent_id`", "identified Pi session",
		"Headless, denied", "desired-state persistence", "not a consent-token issuer", "every attempt consumes",
		"Context/session recapture", "--section agent_stop", "agent_stop_daemon_client_transport: true",
		"agent_stop_previews: true", "agent_stop_apply: true", "runtime_controls",
		"separate fresh interactive exact-target interruption consent", "immutable latest preview",
		"Duplicate (including escaped)", "30-second expiry", "15-second cap",
		"including connected shutdown I/O", "expiry observed after effects", "16-entry per-task", "32 KiB",
		"agent-stop", "not_process_outcome", "no rollback or safe-retry", "Persisted formats",
		"not a registry/data migration", "(pi-agent-removal.md)", "stop consent never authorizes removal",
	)
	overview := requireDocumentContains(t, "docs/integrations/pi-diagnostics.md",
		"## Exact registered-agent stop (schema 44)", "agent_stop_previews: true", "agent_stop_apply: true",
		"separate exact-target interruption", "identified Pi session",
	)
	for _, stale := range []string{
		"agent_stop_previews: false",
		"agent_stop_apply: false",
		"CLI/Pi stop controls remain unsupported",
		"remove, sandbox stop and generic agent controls are unsupported",
	} {
		if strings.Contains(overview.Content, stale) || strings.Contains(doc.Content, stale) {
			t.Errorf("stale stop capability %q", stale)
		}
	}
}

func TestDiagnosticAgentRemovalExactConsentContract(t *testing.T) {
	requireDocumentContains(t, "docs/integrations/pi-agent-removal.md",
		"schema 44", "agent_remove_daemon_client_transport: true", "agent_remove_previews: true",
		"agent_remove_apply: true", "runtime_controls: false", "SEPARATE fresh", "immutable latest",
		"schedule-disable", "schedules_before", "enabled_schedules_before", "capture counts",
		"Duplicate (including escaped)", "16-entry per-task", "30-second expiry", "32 KiB", "36 KiB",
		"agent-remove", "native_remove_callback_entered_not_resource_outcome", "identified Pi session",
		"Headless, denied", "every\nattempt consumes", "Context/session recapture",
		"not a consent-token issuer", "--section agent_remove", "Stop\nconsent is never removal consent",
		"checks cooperative cancellation immediately", "retained registration still holds",
		"Cancellation during unlink may follow both effects",
		"never restores schedules, registration or one-use admission", "trusted", "other owners", "no reset",
		"Persisted formats", "not a registry/data migration",
	)
	requireDocumentContains(t, "docs/durable-agents.md", "(integrations/pi-agent-removal.md)")
}

func TestDocumentationNativeAgentRPCCancellationBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"five-second cap", "cancellation closes the connected socket", "before writing the encoded request",
		"before decoding a result into its target", "void shutdown reply",
		"target decoding already entered is not rolled back", "No transport retry is added",
		"Absolute\ncaller expiry", "even while timer notification lags",
		"expiry during result decoding overrides even a decoder error", "without rolling back target changes",
	)
}

func TestDocumentationNativeRemovalObservationProjectionBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"shared immutable `Observation()`", "separate\nfrom the handler error",
		"ORIGINAL captured root/instance identities", "complete decoded native state",
		"pending payloads and admission metadata", "missing/empty schedules must remain unchanged",
		"No private payload or history is retained", "Cancelled/expired requests acquire no",
		"inspection never performs I/O",
		"Schema 44 projects only this finite native checkpoint evidence separately",
		"This adds no control permission; persisted formats are unchanged",
	)
}

func TestDocumentationNativeAgentPreparationSinglePlanBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"once under the existing native creation/update and note-relocation locks",
		"full native plan and request", "without\nreplanning from a public plan ID",
		"Bundle leases, registration drift checks", "per-effect branch/runtime safeguards",
		"canonical note path and effective linking key",
		"ownership intent, including on preview and no-change recovery",
		"between the initial ownership read and native planning", "unattached note can still be",
		"changed association is never overwritten",
		"fresh add preview/apply can resume creation at the exact retained anchor",
		"initial-add recovery\nonly", "not permission to replace an already bound agent's missing registration",
		"Occupied anchors are refused rather than adopted", "retained intent is never rewritten",
		"stale agent plan", "no resource changes", "not a resource outcome or proof of safe retry",
		"not end-to-end retained startup admission", "current/desired bundle leases through sandbox resumption",
		"native registry's own codec/normalization", "not a public digest or a freshly",
		"Full registration drift is checked before/after resumption",
		"Native resource failures skip completion", "failures do not roll back accepted notes",
		"all paths release admission", "not a transaction against external SBX actors",
		"native runner launch/readiness now stays inside", "original full bundle admission",
		"non-serialized in-process continuation", "not a second executor or consent",
		"requires the expected binding", "never\nruns for preview or initial add",
		"checked again after the\ncontinuation returns", "post-preparation fallback launch",
		"closes and drains its continuation", "Retained\ncallbacks cannot execute later",
		"a recovered startup panic cannot become\nsuccessful completion",
		"Already-entered callbacks drain before return", "not grant an asynchronous provider a new admission",
		"panic unwinding release admission", "Shared agent tool leases",
		"Explicit workspace\nbindings remain validation-only",
		"retained exact agent-registration/owner preview across separate requests",
		"start/restart controls remain unsupported", "runtime_controls",
		"does not persist new desired-running intent", "before successful native workspace preparation",
		"previous desired state unchanged", "cannot become\nan automatic supervisor retry",
		"healthy matching runner needs no preparation", "persists intent before runner launch",
		"partial effects are not rolled back", "not atomic restart", "Existing desired-running registrations",
		"accepted stop still persists stopped", "captures the original full agent registration",
		"exact raw-byte hash, file identity", "immediate root/instance identities",
		"without overwriting concurrent changes or clearing retry evidence",
		"bounded no-follow/nonblocking reader", "unrelated directory writes remain allowed",
		"original decoded registration unchanged", "supervision uses the same guard",
		"not an atomic filesystem compare-and-swap",
		"retains the writer's exact file identity and raw-byte hash", "not a reopened\nreplacement",
		"preserving its original root/instance identities",
		"before child launch, on successful readiness completion", "after the provider returns",
		"cannot swallow a completion refusal", "retry\nclearing and resource effects are not rolled back",
		"already launched runner\nis not stopped by a late registration refusal",
		"stop persistence and storage formats are unchanged",
		"workspace previews also recheck their original exact registration",
		"returned binding and request context after planning",
		"withholds the plan without changing desired/retry state",
		"not retained\npreview-to-start authority across requests",
		"initial Handle lookup for native start/restart", "including restart shutdown",
		"without private I/O paths or repairing data",
		"existing 1 MiB bound; other native loaders are unchanged",
	)
}

func TestDocumentationPublicStopObservationBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/integrations/pi-agent-stop.md",
		"Schema 44 requires `observation`", "unknown_not_observed", "bounded_native_stop_reads",
		"matching_stopped_definition", "original_preserved", "matching_listener_present",
		"no_listener_and_no_live_observed_owner", "original native expiry", "handler success never fills it in",
		"Resource refresh remains pending", "changes no persisted data, native executor or consent policy",
	)
}
