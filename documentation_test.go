package radar

import (
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func TestDocumentationCatalog(t *testing.T) {
	topics := Topics()
	if len(topics) < 20 {
		t.Fatal("incomplete documentation index", topics)
	}
	previous := ""
	for _, topic := range topics {
		if topic.Source <= previous || topic.Title == "" {
			t.Fatalf("invalid index entry: %+v", topic)
		}
		previous = topic.Source
		doc, err := Read(topic.Source)
		if err != nil || doc.Topic != topic || !strings.HasPrefix(doc.Content, "# ") {
			t.Fatalf("invalid document: %+v %v", doc, err)
		}
		if len(doc.Content) > 64*1024 {
			t.Fatalf("split oversized topic %s before shipping it to Pi", topic.Source)
		}
	}
}

func TestDocumentationCannotReadHostFiles(t *testing.T) {
	for _, topic := range []string{"", ".", "docs", "/etc/passwd", "../README.md", "docs/../README.md", "docs/configuration.md#files", "docs\\configuration.md", "go.mod", "secrets.yaml", "internal/pi/default-AGENTS.md"} {
		if _, err := Read(topic); err == nil {
			t.Fatalf("accepted %q", topic)
		}
	}
}

func TestDocumentationNativeRemovalAbsoluteExpiryBoundary(t *testing.T) {
	doc, err := Read("docs/integrations/pi-agent-removal.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"Absolute caller deadlines apply", "even before context\ntimer notification", "expiry during pause", "expiry during unlink cannot certify success", "Accepted effects are not rolled back", "stops further\ncheckpoint reads", "withholds the entire observation", "earliest original expiry, caller deadline", "five-second cap", "own deferred cancellation"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("native removal expiry contract omitted %q", contract)
		}
	}
}

func TestDocumentationRepositoryPolicyCancellationBoundary(t *testing.T) {
	doc, err := Read("docs/cli.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"expiry withholds otherwise valid repository declarations", "including a missing", "settings are empty", "timer notification and after final native registration/configuration revalidation", "do not forcibly interrupt filesystem reads", "No extra read, cached fallback or automatic retry"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("repository declaration cancellation contract omitted %q", contract)
		}
	}
}

func TestDocumentationRuntimeProbeCancellationBoundary(t *testing.T) {
	doc, err := Read("docs/cli.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"whole selected runtime page", "including earlier observations", "final registration revalidation", "`not_observed`", "`cancelled_or_timed_out`", "Absolute expiry applies", "No extra probe, cached fallback or automatic retry", "`agent_owner_count`", "including stopped registrations", "Leases\nremain `unknown_not_checked`", "changed or cancelled evidence is `unavailable` with no count, never\nzero"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("runtime probe cancellation contract omitted %q", contract)
		}
	}
}

func TestDocumentationAgentWorkspaceIntentMemberAuthority(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"Retained `workspace.json` intent", "nested binding/note", "prepared-note objects", "no duplicates", "escaped duplicates", "case-folded aliases", "before workspace planning", "never normalize or repair", "unknown private extension", "no persisted version/layout", "does not establish cross-request retained startup admission or retry consent"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("native retained-intent contract omitted %q", contract)
		}
	}
}

func TestDocumentationAgentWorkspaceIntentContinuity(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"original ownership-intent bytes", "at plan admission, before/after sandbox resumption", "after successful runner completion", "from the accepted full plan, not a later disk read", "new preview also refuses concurrent intent publication", "no-follow", "nonblocking regular-leaf reads", "original byte length plus one", "no new persisted size limit", "same-identity reformatting", "Stable private extensions remain accepted", "not a filesystem reservation, per-effect atomicity", "changes restored between checks", "not rolled back or proved absent", "cross-request startup authority is established"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("native ownership-intent continuity contract omitted %q", contract)
		}
	}
}

func TestDocumentationRuntimeRegisteredOwnersBoundedContract(t *testing.T) {
	doc, err := Read("docs/integrations/pi-runtime-probe.md")
	if err != nil || doc.Title != "Pi registered-runtime observations" {
		t.Fatal("dedicated bounded runtime contract unavailable", err)
	}
	for _, contract := range []string{"[Pi feedback diagnostics](pi-diagnostics.md)", "fresh interactive confirmation", "shared five-second deadline", "20 MiB", "private registry fingerprints", "fresh_bounded_registration", "agent_owner_count", "0..1024", "Stopped", "nested owners count and sibling paths do not", "not runtime ownership", "lease-holder identity", "overbudget or changed registrations", "omit the count, never zero", "unknown_not_checked", "Cancellation/expiry clears the count", "changed public counts invalidate cursors", "not a held reservation or atomic snapshot", "Persisted formats are unchanged", "schema 44", "fail closed without fallback", "complete runtime probe envelope"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("runtime registered-owner contract omitted %q", contract)
		}
	}
	index, _ := Read("docs/integrations/pi-diagnostics.md")
	if !strings.Contains(index.Content, "(pi-runtime-probe.md)") || strings.Contains(index.Content, "private registry fingerprints") {
		t.Fatal("keep the complete runtime contract in one bounded linked topic")
	}
}

func TestPiFeedbackDiagnosticsIsDedicatedEmbeddedTopic(t *testing.T) {
	guide, err := Read("docs/integrations/pi.md")
	if err != nil || !strings.Contains(guide.Content, "[Pi feedback diagnostics](pi-diagnostics.md)") {
		t.Fatalf("Pi guide must link the bounded diagnostics topic: %v", err)
	}
	diagnostics, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil || diagnostics.Title != "Pi feedback diagnostics" {
		t.Fatalf("dedicated diagnostics topic unavailable: %+v %v", diagnostics.Topic, err)
	}
	for _, contract := range []string{
		"[Pi integration](pi.md)",
		"## Current-daemon managed operations",
		"native_handler_start_only", "native_handler_monotonic_elapsed",
		"elapsed_milliseconds", "unknown_not_captured", "phase_timing_evidence", "native_completed_phase_aggregates", "completed_intervals", "Nested phases overlap",
		"## Configuration policy and origins", "## Explicit native manual-cleanup previews",
		"## Explicit installation-wide collection refresh", "30-second", "collection-only adapter",
		"absolute deadline", "timer notification", "after activation-lock admission",
		"Final outcome classification", "independently returned collection-attempt counts",
		"## Explicit manual cleanup bundle guard check", "cleanup_check", "(pi-cleanup-check.md)", "complete_cleanup_execution_eligibility",
		"request_outcome_unknown_do_not_replay", "plan ID establishes", "freshness, not user consent",
		"does not call ordinary daemon refresh", "cleanup_apply", "schema 44", "native_cleanup_returned_target_summaries", "native_cleanup_execution_boundaries", "provider_call", "attempted_targets", "not_completed_may_be_partial",
		"complete integration envelope", "Unknown sibling fields", "native evidence shape",
		"## Durable-agent registration and checkpoint evidence",
		"complete agent inventory envelope", "Unavailable supervision never bypasses",
		"complete runtime probe envelope", "wrong targets and inconsistent evidence",
	} {
		if !strings.Contains(diagnostics.Content, contract) {
			t.Errorf("diagnostic contract omitted from embedded topic: %q", contract)
		}
	}
	if strings.Contains(guide.Content, "native_handler_monotonic_elapsed") {
		t.Fatal("keep the detailed contract in one topic rather than duplicating it")
	}
}

func TestPiCleanupCheckContractIsSeparatelyBundled(t *testing.T) {
	diagnostics, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil || !strings.Contains(diagnostics.Content, "(pi-cleanup-check.md)") {
		t.Fatalf("diagnostics must link the bounded guard-check contract: %v", err)
	}
	check, err := Read("docs/integrations/pi-cleanup-check.md")
	if err != nil || check.Title != "Pi manual cleanup bundle guard checks" {
		t.Fatalf("guard-check topic unavailable: %+v %v", check.Topic, err)
	}
	for _, contract := range []string{"[Pi feedback diagnostics](pi-diagnostics.md)", "## Explicit manual cleanup bundle guard check", "cleanup_check", "entire ordered resource bundle", "fresh interactive exact-task/scope confirmation", "cleanup.Service.CheckBundle", "coordination files/directories", "existing-inode probes", "no-created-lease-files", "cooperative 30-second", "automatically retried", "guards_passed_at_check", "not_passed_or_unavailable", "not be replayed", "last-moment checks", "schema 44", "No apply token"} {
		if !strings.Contains(check.Content, contract) {
			t.Errorf("guard-check contract omitted: %q", contract)
		}
	}
	if strings.Contains(diagnostics.Content, "cleanup.Service.CheckBundle") {
		t.Fatal("keep the detailed check contract in one bounded topic")
	}
}

func TestPiPolicyContractsAreSeparatelyBundled(t *testing.T) {
	diagnostics, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil || !strings.Contains(diagnostics.Content, "(pi-policy.md#configuration-policy-and-origins)") || !strings.Contains(diagnostics.Content, "(pi-policy.md#recorded-workspace-policy-diagnostics-schema-44)") {
		t.Fatalf("diagnostics must link both policy contracts: %v", err)
	}
	policy, err := Read("docs/integrations/pi-policy.md")
	if err != nil || policy.Title != "Pi configuration and workspace policy" {
		t.Fatalf("policy topic unavailable: %+v %v", policy.Topic, err)
	}
	for _, contract := range []string{"[Pi feedback diagnostics](pi-diagnostics.md)", "## Configuration policy and origins", "CLI-process global defaults", "daemon-process global defaults", "compiled_default", "configuration_file", "At most 64 KiB", "## Recorded workspace policy (diagnostics schema 44)", "registered_workspace_recipe_policy", "workspace_effective_policy", "historical per-setting", "public shape", "not private recipe bytes", "Pi validates the complete envelope", "not a registry/data migration", "separately installed Pi extension", "## Current registered member repository declarations (schema 44)", "current_member_repository_declarations", "registered source repository", "no repository override", "repository_default", "point-in-time checks"} {
		if !strings.Contains(policy.Content, contract) {
			t.Errorf("policy contract omitted: %q", contract)
		}
	}
	if strings.Contains(diagnostics.Content, "At most 64 KiB") || strings.Contains(diagnostics.Content, "not private recipe bytes") {
		t.Fatal("keep detailed policy contracts in one bounded topic")
	}
}

func TestLocalMarkdownDocumentationLinksAreBundled(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)]+)\)`)
	for _, topic := range Topics() {
		doc, _ := Read(topic.Source)
		for _, match := range link.FindAllStringSubmatch(doc.Content, -1) {
			u, err := url.Parse(match[1])
			if err != nil || u.IsAbs() || u.Host != "" || !strings.HasSuffix(u.Path, ".md") {
				continue
			}
			target := path.Clean(path.Join(path.Dir(topic.Source), u.Path))
			if _, err := Read(target); err != nil {
				t.Errorf("%s links to unbundled document %s", topic.Source, target)
			}
		}
	}
}

func TestPiRecreationPreviewContractIsSeparatelyBundled(t *testing.T) {
	diagnostics, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil || !strings.Contains(diagnostics.Content, "(pi-recreation-preview.md)") {
		t.Fatalf("diagnostics must link the separate native recreation proposal: %v", err)
	}
	doc, err := Read("docs/integrations/pi-recreation-preview.md")
	if err != nil || doc.Title != "Exact registered sandbox recreation" {
		t.Fatalf("recreation proposal topic unavailable: %+v %v", doc.Topic, err)
	}
	for _, contract := range []string{
		"recreation_preview", "parent_id=<exact registered workspace ID>", "old peers fail closed",
		"fresh interactive exact-parent/scope confirmation", "PreviewRecreateSandboxes", "planner once",
		"cooperative native budget is 30 seconds", "secret/policy", "readability", "auto-start",
		"unambiguous", "explicit nonnull `editable: false`", "missing/null evidence", "Repeated decoded object members",
		"full private registration/recipe snapshots", "revision drift", "1 MiB", "point-in-time",
		"preview_id", "recreate", "blocked", "skipped", "runtime_identity_observed",
		"ownership_evidence", "agent_owner_count", "lease_evidence", "two transient",
		"without creating coordination files/directories", "same-count owner changes", "same-status inode",
		"not runtime ownership", "writer admission", "including stopped registrations",
		"one independent native runtime listing", "without replanning or replay",
		"Ports, secrets and", "policies are not re-read",
		"unknown_fresh_execution_guards_not_run", "withheld", "complete available and",
		"No automatic retry or replay", "not** a native apply plan", "Other runtime controls remain unsupported",
		"SEPARATE fresh destructive confirmation", "monotonic 60-second expiry", "RecreateSandboxes", "native_restoration_checks_returned", "unverified_may_be_partial", "session", "duplicate (including escaped)",
	} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("native recreation proposal contract omitted: %q", contract)
		}
	}
	cli, err := Read("docs/cli.md")
	if err != nil || !strings.Contains(cli.Content, "(integrations/pi-recreation-preview.md)") || !strings.Contains(cli.Content, "schema 44") {
		t.Fatalf("CLI must link the matching-schema native proposal: %v", err)
	}
}

func TestPiManualCleanupExactPlanContractIsBundled(t *testing.T) {
	doc, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{
		"## Explicit native manual-cleanup previews", "complete native plan", "Historical retained refs alone",
		"### Preview is freshness, not consent", "Git fetch --prune", "no lease file/directory is created",
		"32 KiB for the complete public", "never truncated or paged", "not another executor/cache",
		"missing", "workspace_id", "unknown workspace association", "stopped", "not a", "reservation",
		"### Separate exact-plan destructive apply", "separate fresh interactive destructive", "every ordered target/effect/safety",
		"no subset apply", "silent replan", "consumed before live", "coordination", "cleanup.Service.Execute",
		"cleanup_execution", "attempted Cleanup-call count", "not independently verified resource absence",
		"not forced cancellation or rollback", "cleanup_apply: true", "schema 44", "persisted formats",
		"expiry_cleanup_apply: true", "(pi-expiry-cleanup.md)",
	} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("manual exact-plan contract omitted %q", contract)
		}
	}
}

func TestPiDiagnosticsMaintenanceCapabilityBoundaries(t *testing.T) {
	doc, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		heading string
		want    []string
		stale   string
	}{
		{
			name:  "overview",
			want:  []string{"separately confirmed exact-plan manual and expired cleanup apply", "stopped-registration removal", "Full provider cleanup eligibility, durable operation history", "runtime controls remain unsupported"},
			stale: "cleanup apply\nand runtime controls are not yet exposed",
		},
		{
			name:    "collection_refresh",
			heading: "## Explicit installation-wide collection refresh",
			want:    []string{"Collection refresh, exact-plan manual cleanup, exact runtime retirement, sandbox", "exact registered-workspace expiry", "registered-agent stop", "stopped-registration removal", "only maintenance apply flows currently exposed", "installation-wide **inspection never authorizes mutation**"},
			stale:   "This is the only maintenance apply currently exposed",
		},
		{
			name:    "exact_native_retirement",
			heading: "## Exact native runtime retirement",
			want:    []string{"SEPARATE fresh", "complete immutable ordered bundle", "existing bounded per-task cache", "IDs are", "freshness, never consent", "Stopped registered owners block", "unknown ownership refuses", "No destructive expiry escalation or silent replan", "native_bundle_returned_unverified", "not independent verification", "Other typed reconciliation and runtime controls", "remain unsupported"},
			stale:   "Runtime-retirement apply and verified operation outcomes remain unsupported",
		},
		{
			name:    "cached_gc_plan",
			heading: "## Cleanup-retention and cached GC-plan explanations",
			want:    []string{"gc_plan", "does not issue an apply token", "Separate exact-plan destructive apply", "separate whole-plan destructive consent flow", "separate native whole-plan consent flow"},
			stale:   "Explicit provider previews and apply adapters remain separate future operations",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			section := doc.Content
			if tc.heading != "" {
				_, section, _ = strings.Cut(section, tc.heading+"\n")
				if section == "" {
					t.Fatalf("missing section %q", tc.heading)
				}
			}
			section, _, _ = strings.Cut(section, "\n## ")
			for _, contract := range tc.want {
				if !strings.Contains(section, contract) {
					t.Errorf("capability boundary omitted: %q", contract)
				}
			}
			if strings.Contains(section, tc.stale) {
				t.Errorf("obsolete capability claim: %q", tc.stale)
			}
		})
	}
	t.Run("current_schema", func(t *testing.T) {
		matches := regexp.MustCompile(`(?i)\bschema ([0-9]+)\b`).FindAllStringSubmatch(doc.Content, -1)
		if len(matches) == 0 {
			t.Fatal("diagnostics topic must disclose the matching schema")
		}
		for _, match := range matches {
			if match[1] != strconv.Itoa(protocol.DiagnosticsVersion) {
				t.Errorf("documentation advertises %q; current diagnostics schema is %d", match[0], protocol.DiagnosticsVersion)
			}
		}
	})
}

func TestPiExpiryConsentContractIsSeparatelyBundled(t *testing.T) {
	diagnostics, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil || !strings.Contains(diagnostics.Content, "(pi-expiry-cleanup.md)") {
		t.Fatalf("diagnostics must link bounded expiry consent topic: %v", err)
	}
	doc, err := Read("docs/integrations/pi-expiry-cleanup.md")
	if err != nil || doc.Title != "Exact registered-workspace expiry" {
		t.Fatalf("expiry topic unavailable: %+v %v", doc.Topic, err)
	}
	for _, contract := range []string{
		"[Pi feedback diagnostics](pi-diagnostics.md)", "cleanup_mode: \"expired\"", "workspace_id", "expired mode rejects `parent_id`", "No row, cursor, limit, state", "provider Cleanup", "seven-day expiry gate", "including other", "fresh", "metadata-read approval", "complete ordered selected bundle", "32 KiB", "Paths, names, branches, messages", "Stopped registered owners block", "unknown", "SEPARATE", "interactive whole-plan destructive data-loss approval", "immutable", "identified Pi session", "never deletion consent", "consume the UI", "60-second monotonic one-use", "trusted", "including unpublished commits", "Missing-member cleanup retains its branch", "remote repositories", "authored-lifecycle", "not", "independent resource absence", "partial changes", "automatically retry or silently replan", "no paged/native-old fallback", "schema44", "No persisted data",
	} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("expiry consent contract omitted %q", contract)
		}
	}
	if strings.Contains(diagnostics.Content, "Missing-member cleanup retains its branch") {
		t.Fatal("keep detailed expiry disclosure in one bounded topic")
	}
}

func TestDocumentationNativeStopIndependentObservation(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"private native stop plan", "immutable shared `Observation()`", "matching stopped", "captured snapshot-PID liveness", "observed registration/owner/socket leaves", "Inspection is memory-only", "Schema 44 now projects only this finite evidence", "separately from the unchanged handler outcome", "Unknown\nobservations stay unknown"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("native stop observation contract omitted %q", contract)
		}
	}
}

func TestDocumentationNativeStopRemoveGuardLifetime(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"Stop and removal close and drain their shared", "before releasing manager serialization", "including guard panic", "A recovered native callback panic remains failure", "Already-entered callbacks drain without rollback", "an asynchronous caller fresh scope or resource admission"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("native guard lifetime contract omitted %q", contract)
		}
	}
}

func TestDocumentationAgentStopInterruptionConsentBoundary(t *testing.T) {
	doc, err := Read("docs/integrations/pi-agent-stop.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"schema 44", "section `agent_stop`", "registered `agent_id`", "identified Pi session", "Headless, denied", "desired-state persistence", "not a consent-token issuer", "every attempt consumes", "Context/session recapture", "--section agent_stop", "agent_stop_daemon_client_transport: true", "agent_stop_previews: true", "agent_stop_apply: true", "runtime_controls", "separate fresh interactive exact-target interruption consent", "immutable latest preview", "Duplicate (including escaped)", "30-second expiry", "15-second cap", "including connected shutdown I/O", "expiry observed after effects", "16-entry per-task", "32 KiB", "agent-stop", "not_process_outcome", "no rollback or safe-retry", "Persisted formats", "not a registry/data migration", "(pi-agent-removal.md)", "stop consent never authorizes removal"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("stop transport contract omitted %q", contract)
		}
	}
	overview, err := Read("docs/integrations/pi-diagnostics.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"## Exact registered-agent stop (schema 44)", "agent_stop_previews: true", "agent_stop_apply: true", "separate exact-target interruption", "identified Pi session"} {
		if !strings.Contains(overview.Content, contract) {
			t.Errorf("stop overview omitted %q", contract)
		}
	}
	for _, stale := range []string{"agent_stop_previews: false", "agent_stop_apply: false", "CLI/Pi stop controls remain unsupported", "remove, sandbox stop and generic agent controls are unsupported"} {
		if strings.Contains(overview.Content, stale) || strings.Contains(doc.Content, stale) {
			t.Errorf("stale stop capability %q", stale)
		}
	}
}

func TestDiagnosticAgentRemovalExactConsentContract(t *testing.T) {
	doc, err := Read("docs/integrations/pi-agent-removal.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"schema 44", "agent_remove_daemon_client_transport: true", "agent_remove_previews: true", "agent_remove_apply: true", "runtime_controls: false", "SEPARATE fresh", "immutable latest", "schedule-disable", "schedules_before", "enabled_schedules_before", "capture counts", "Duplicate (including escaped)", "16-entry per-task", "30-second expiry", "32 KiB", "36 KiB", "agent-remove", "native_remove_callback_entered_not_resource_outcome", "identified Pi session", "Headless, denied", "every\nattempt consumes", "Context/session recapture", "not a consent-token issuer", "--section agent_remove", "Stop\nconsent is never removal consent", "checks cooperative cancellation immediately", "retained registration still holds", "Cancellation during unlink may follow both effects", "never restores schedules, registration or one-use admission", "trusted", "other owners", "no reset", "Persisted formats", "not a registry/data migration"} {
		if !strings.Contains(doc.Content, want) {
			t.Fatalf("missing removal contract %q", want)
		}
	}
	agents, err := Read("docs/durable-agents.md")
	if err != nil || !strings.Contains(agents.Content, "(integrations/pi-agent-removal.md)") {
		t.Fatal("missing native removal contract link", err)
	}
}

func TestDocumentationNativeAgentRPCCancellationBoundary(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"five-second cap", "cancellation closes the connected socket", "before writing the encoded request", "before decoding a result into its target", "void shutdown reply", "target decoding already entered is not rolled back", "No transport retry is added", "Absolute\ncaller expiry", "even while timer notification lags", "expiry during result decoding overrides even a decoder error", "without rolling back target changes"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing native RPC cancellation contract %q", want)
		}
	}
}

func TestDocumentationNativeRemovalObservationProjectionBoundary(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"shared immutable `Observation()`", "separate\nfrom the handler error", "ORIGINAL captured root/instance identities", "complete decoded native state", "pending payloads and admission metadata", "missing/empty schedules must remain unchanged", "No private payload or history is retained", "Cancelled/expired requests acquire no", "inspection never performs I/O", "Schema 44 projects only this finite native checkpoint evidence separately", "This adds no control permission; persisted formats are unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing private native removal observation boundary %q", want)
		}
	}
}

func TestDocumentationNativeAgentPreparationSinglePlanBoundary(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"once under the existing native creation/update and note-relocation locks", "full native plan and request", "without\nreplanning from a public plan ID", "Bundle leases, registration drift checks", "per-effect branch/runtime safeguards", "canonical note path and effective linking key", "ownership intent, including on preview and no-change recovery", "between the initial ownership read and native planning", "unattached note can still be", "changed association is never overwritten", "fresh add preview/apply can resume creation at the exact retained anchor", "initial-add recovery\nonly", "not permission to replace an already bound agent's missing registration", "Occupied anchors are refused rather than adopted", "retained intent is never rewritten", "stale agent plan", "no resource changes", "not a resource outcome or proof of safe retry", "not end-to-end retained startup admission", "current/desired bundle leases through sandbox resumption", "native registry's own codec/normalization", "not a public digest or a freshly", "Full registration drift is checked before/after resumption", "Native resource failures skip completion", "failures do not roll back accepted notes", "all paths release admission", "not a transaction against external SBX actors", "native runner launch/readiness now stays inside", "original full bundle admission", "non-serialized in-process continuation", "not a second executor or consent", "requires the expected binding", "never\nruns for preview or initial add", "checked again after the\ncontinuation returns", "post-preparation fallback launch", "closes and drains its continuation", "Retained\ncallbacks cannot execute later", "a recovered startup panic cannot become\nsuccessful completion", "Already-entered callbacks drain before return", "not grant an asynchronous provider a new admission", "panic unwinding release admission", "Shared agent tool leases", "Explicit workspace\nbindings remain validation-only", "retained exact agent-registration/owner preview across separate requests", "start/restart controls remain unsupported", "runtime_controls", "does not persist new desired-running intent", "before successful native workspace preparation", "previous desired state unchanged", "cannot become\nan automatic supervisor retry", "healthy matching runner needs no preparation", "persists intent before runner launch", "partial effects are not rolled back", "not atomic restart", "Existing desired-running registrations", "accepted stop still persists stopped", "captures the original full agent registration", "exact raw-byte hash, file identity", "immediate root/instance identities", "without overwriting concurrent changes or clearing retry evidence", "bounded no-follow/nonblocking reader", "unrelated directory writes remain allowed", "original decoded registration unchanged", "supervision uses the same guard", "not an atomic filesystem compare-and-swap", "retains the writer's exact file identity and raw-byte hash", "not a reopened\nreplacement", "preserving its original root/instance identities", "before child launch, on successful readiness completion", "after the provider returns", "cannot swallow a completion refusal", "retry\nclearing and resource effects are not rolled back", "already launched runner\nis not stopped by a late registration refusal", "stop persistence and storage formats are unchanged", "workspace previews also recheck their original exact registration", "returned binding and request context after planning", "withholds the plan without changing desired/retry state", "not retained\npreview-to-start authority across requests", "initial Handle lookup for native start/restart", "including restart shutdown", "without private I/O paths or repairing data", "existing 1 MiB bound; other native loaders are unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing native agent preparation boundary %q", want)
		}
	}
}

func TestDocumentationPublicStopObservationBoundary(t *testing.T) {
	doc, err := Read("docs/integrations/pi-agent-stop.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"Schema 44 requires `observation`", "unknown_not_observed", "bounded_native_stop_reads", "matching_stopped_definition", "original_preserved", "matching_listener_present", "no_listener_and_no_live_observed_owner", "original native expiry", "handler success never fills it in", "Resource refresh remains pending", "changes no persisted data, native executor or consent policy"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("public stop observation contract omitted %q", contract)
		}
	}
}

func TestDocumentationNativeStartupAbsoluteExpiry(t *testing.T) {
	doc, err := Read("docs/durable-agents.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"absolute caller expiry, even before timer notification", "immediately before launching the runner", "earlier completion deadline", "Existing native errors are preserved", "not rolled back", "no automatic retry", "not retained cross-request startup preview authority"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("native startup expiry contract omitted %q", contract)
		}
	}
}

func TestDocumentationGuardedAgentStartupPrerequisite(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"runtime_controls:false", "not an enabled agent/runtime control", "all private plan/request fields", "original retained native plan/request", "not a persisted schema limit", "original trusted caller guard", "outcomes remain unknown", "serialize as `{}`"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing startup prerequisite boundary %q", want)
		}
	}
}

func TestDocumentationRetainedNativeAgentStartup(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Manager.PrepareStart", "Every Execute consumes before refusal", "absent-listener", "including an unreachable", "original trusted caller guard", "at 16 MiB", "not an independently", "Ordinary lifecycle/supervision paths are unchanged", "Public transport/client approval remains required", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing retained native startup boundary %q", want)
		}
	}
}

func TestDocumentationNativeStartupProviderAndObservations(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Registry.AgentStartDiagnostics", "exactly one explicit provider", "original `AgentStartGuard`", "private\nin-process capability", "immutable, independently read", "separately from\nits handler error", "performs no I/O", "five-second cap", "even before timer notification", "original raw registration", "matching_desired_definition", "matching_listener_present", "no_listener_and_no_live_observed_owner", "not\nresource outcomes", "No cache, public schema/capability or persisted format changes", "Public transport/client approval remains required"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing typed startup provider/observation boundary %q", want)
		}
	}
}

func TestDocumentationPrivateDaemonStartupAdmission(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"prepareDiagnosticAgentStart", "cleanupPlans", "16-plan capacity", "1 MiB budget", "Apply consumes", "trusted approval callback", "returning a PlanID is never consent", "AFTER approval and native reads", "Panic unwinding", "no transport/client/CLI/Pi entry point", "not proof an interactive user consented", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing private startup admission boundary %q", want)
		}
	}
}

func TestDocumentationRetainedAgentStartupSetupPolicy(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Retained effective repository setup policy", "content and order", "including\nan empty policy", "same-count replacements and reordering", "1 MiB capture accounting", "64 KiB/no-follow", "before/after each setup command", "before\nthe startup continuation", "never added to native/public JSON previews", "Returned command slices are copied", "without rollback", "referenced by a captured shell command", "not user consent", "runtime_controls:false", "Finite prospective setup disclosure", "none/host/sandbox", "complete exact-target consent", "Inspection performs no I/O or refresh", "Original sandbox lifetime before native admission", "same name with identical mounts, ports and public changes", "native identity-bound complete-list reader", "not a runtime reservation", "Local workspaces perform no sandbox-provider I/O"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing retained setup boundary %q", want)
		}
	}
}

func TestDocumentationOriginalSandboxStartupDisclosure(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original exact sandbox target and prospective effect", "none/retain/resume/create/recreate", "replacing it interrupts processes", "SandboxPreview()", "performs no I/O or refresh", "private original observation and native mount decision", "exact original workspace mode/name", "rechecks original", "without superseding an existing valid daemon plan", "serialize as `{}`", "current private declarations", "Complete public effect disclosure", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original sandbox disclosure boundary %q", want)
		}
	}
}

func TestDocumentationExactOriginalStartupMountDisclosure(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Exact original sandbox mounts and access", "sandboxPrimaryMounts", "read-only/read-write access", "Count()", "Mount(i)", "no writable slice", "string backing", "explicit private indexed inspection", "wrong-primary", "duplicate/conflicting", "remapped or ambiguous", "4,096 entries", "1 MiB lexical payload budget", "retention accounting", "revalidates original registration/owner evidence", "underreported evidence preserves", "not\ncomplete workspace disclosure", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original exact mount disclosure boundary %q", want)
		}
	}
}

func TestDocumentationOriginalDesiredStartupPortPolicy(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original desired sandbox port policy", "PortPreview()", "DesiredPorts", "127.0.0.1", "tcp4", "Port(i)", "not a complete list of port mutations", "explicit empty policy", "4,096 pairs", "combined", "after all metadata reads", "partial port errors", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing desired port policy boundary %q", want)
		}
	}
}

func TestDocumentationOriginalObservedStartupPortBindingAdmission(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original observed port-binding admission", "host addresses, protocols and multiplicity", "original planner's", "response reordering", "native bundle admission", "bracketed by original lifetime checks", "at most4,096 observed rows", "valid unzoned IP addresses", "DesiredPorts", "not an atomic reservation", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing observed port-binding boundary %q", want)
		}
	}
}

func TestDocumentationOriginalOrderedStartupPortCommands(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original ordered native port command disclosure", "ChangeCount()", "Change(i)", "ALL address bindings", "plannedSandboxPortUpdates", "empty post-runtime bindings", "protocol string backing", "outside the original desired policy", "more than4,096 changes", "Removal precedes publication", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original port command boundary %q", want)
		}
	}
}

func TestDocumentationOriginalExactStartupSetupCommands(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original exact setup-command disclosure", "Command(i)", "execution directory and repository policy source", "sh -lc", "copies slices and all retained string backing", "count-only authority", "mismatched execution locations", "more than4,096 commands", "64 KiB", "Exact multiline/tabbed shell content is preserved", "underreported/oversized snapshots refuse", "Private command/path data is omitted from JSON", "explicit trusted in-process approval hook", "Readiness commands"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing exact setup boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupReadiness(t *testing.T) {
	document, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original exact sandbox readiness invocation", "ReadinessPreview()", "exact ordered argv", "60-second timeout", "without host shell evaluation", "Known no command differs from missing", "string backing", "Arg(i)", "4,096 arguments", "combined native/Manager/daemon", "without replacing an existing valid daemon plan", "Inspection performs no I/O", "cooperative15-second", "not a\nreadiness observation", "runtime_controls:false"} {
		if !strings.Contains(document.Content, want) {
			t.Errorf("missing private readiness boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupWorktrees(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original ordered worktree addition requests", "WorktreePreview()", "EnsureWorktree", "Worktree(i)", "local tracking branch from origin", "not frozen Git argv", "detached copy-file slices", "Known empty differs from missing", "4,096 additions", "combined workspace/Manager/daemon", "Unexpected removal plans refuse", "leave an accepted local branch", "not public effect disclosure", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original worktree boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupNote(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original canonical note policy", "NotePreview()", "Note()", "retain/attach/create-and-attach", "Known none differs from unavailable", "not reading note", "original prepared title", "canonical note behind", "combined workspace/Manager/daemon", "no note author after changed intent", "partial creation", "not note-content/file/link attestation", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original note policy boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupSharedDirectory(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original private shared-directory policy", "SharedDirectoryPreview()", "Directory()", "ensure_private", "Known none differs from missing", "never invents a temporary path", "no chmod", "readiness failure can leave both directories", "combined workspace/Manager/daemon", "changed registry policy", "no replay", "not filesystem/content/permission attestation", "Complete public effect disclosure", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original shared-directory boundary %q", want)
		}
	}
}

func TestDocumentationRetainedAgentStartupRegistryCheckpoints(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Retained startup registry checkpoints", "same native registry", "only a successfully persisted own write advances", "concurrently removed registration", "Independent registrations remain editable", "Failed saves", "Ordinary reconciliation keeps its existing writer", "not continuously", "registry-content", "No transport, capability/schema or persisted", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing retained registry checkpoint boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupRegistryPolicy(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original private registry write policy", "RegistryPreview()", "complete normalized original target record", "ordered conditional", "whole-registry contents", "Core checks bounded object identity", "native in-memory", "earlier checkpoint", "unrelated records' payloads are not disclosed", "Zero is unavailable", "1 MiB combined", "4,096 checkpoints", "retention accounting", "actual fresh user consent", "No transport, capability/schema or persisted-format change"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original registry policy boundary %q", want)
		}
	}
}

func TestDocumentationFiniteAgentStartupContract(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Finite startup response contract and strict client boundary", "DiagnosticAgentStart", "no public daemon dispatcher calls it", "generic response decoder", "36 KiB frame limit", "lossless typed", "Valid refusal errors are sanitized", "32 KiB finite projection", "Running-before must be false", "cancellation withholds observations", "lost-reply attempt", "without reconnect, fallback or automatic replay", "persisted formats are unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing finite startup contract boundary %q", want)
		}
	}
}

func TestDocumentationCanonicalAgentStartupRequest(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Shared canonical startup request admission", "ValidDiagnosticAgentStartRequest", "Before any socket", "exact typed maintenance envelope", "no request was sent", "Feedback\nscope must select its feedback path", "installation forbids a workspace selector", "prior plan without native capture", "not registered-path attestation", "do not echo private request paths", "schema or persisted-format change"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing canonical startup request boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupPreviewBinding(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original preview binding at the client apply boundary", "ApplyDiagnosticAgentStart", "before socket I/O", "complete original valid unexpired preview", "socket deadline cannot extend the original expiry", "every immutable capture field", "numeric task", "record selector", "Comparing a late reply does not refresh", "Handler failure/cancellation", "warn against replay", "no reconnect, replan, fallback", "not another cache", "not registered-path", "actual fresh exact-target effect consent", "persisted formats are unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original startup preview binding boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupConfigAdmission(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original runner configuration admission", "original existing `config.json` leaf", "no-follow/nonblocking", "private contents are temporary read", "not stored in plans, previews, JSON, logs or approval payloads", "1 MiB diagnostic read bound", "before/after the original trusted guard", "final\nnative pre-launch owner check", "restored size/mtime", "same-byte replacement", "formatting-only changes", "Unrelated directory writes remain allowed", "never restore retry authority", "observation still performs no", "never claims loaded configuration", "Changes after the final check remain possible", "actual fresh user consent", "persisted formats remain unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original runner config admission boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupLauncherAdmission(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original native launcher selection admission", "original resolved Node path", "`RADAR_AGENT_HOST` override selector", "capture does not materialize", "at most 4096 bytes", "Private selectors are cloned and budgeted", "Ordinary native lifecycle override policy is unchanged", "before materializing a supplied runtime", "Unrelated PATH changes", "retry authority is never restored", "Post-attempt observation", "point-in-time selector admission", "Replacing contents at an unchanged path", "changes after the final check remain possible", "actual fresh user consent", "persisted formats remain unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original launcher admission boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupRunnerDisclosure(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original runner declaration for trusted approval", "AgentStartRunnerPreview", "Declaration()", "zero evidence is unknown", "exactly as declared", "not the host process working directory", "bounded to 4096 bytes", "combined\npolicy budget", "without replacing an earlier valid plan", "before workspace effects", "no second executor", "not actual interactive user consent", "persisted formats remain unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original runner disclosure boundary %q", want)
		}
	}
}

func TestDocumentationOriginalAgentStartupWorkingDirectory(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original retained host working directory", "original host cwd path", "WorkingDirectory", "no empty cwd or workspace-path fallback", "combined daemon retention budgets", "before supplied\nruntime materialization", "pins `cmd.Dir`", "Ordinary native startup still inherits cwd", "without rollback or renewed retry authority", "not directory identity", "inherited `PWD`/environment", "Actual fresh exact-target effect consent", "persisted formats remain unchanged"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing retained working-directory boundary %q", want)
		}
	}
}

func TestDocumentationNativeStartControlEnvironmentBoundary(t *testing.T) {
	doc, err := Read("docs/guarded-agent-start.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Original native control environment selectors", "original effective `RADAR_SOCKET` and `RADAR_BINARY`", "same current executable, never a PATH fallback", "`DaemonSocket`, `RadarBinary` and `RadarBinaryOverride`", "Switching default/explicit binary", "Child environment construction pins both original values", "Other inherited environment is neither captured", "no provider credentials or full environment are inspected", "not daemon peer identity", "not detect changes restored between reads", "one-use/no-replay rules remain", "Schema44/`runtime_controls:false`"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing native control environment boundary %q", want)
		}
	}
}

func TestDocumentationOriginalGuardedRunnerArgumentTargets(t *testing.T) {
	doc, err := Read("docs/guarded-agent-runner.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[guarded agent startup admission](guarded-agent-start.md)", "`DataDirectory`, `ConfigPath` and `ListenerSocket`", "4096 bytes", "Strings are cloned and budgeted", "no paths enter public/default JSON", "without shell", "does not add a pathname reservation", "never authorize replay or automatic retry", "Ordinary lifecycle argv selection remains", "No persisted format changes"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing original native argv boundary %q", want)
		}
	}
	index, err := Read("docs/guarded-agent-start.md")
	if err != nil || !strings.Contains(index.Content, "(guarded-agent-runner.md)") {
		t.Fatal("guarded startup must link its bounded runner argument topic", err)
	}
}

func TestDocumentationLiveOnlyNativeStartupReadiness(t *testing.T) {
	doc, err := Read("docs/guarded-agent-runner.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Live-only native startup readiness", "`observeRunner` hello/snapshot", "not display status's cached snapshot fallback", "FIFO", "must not block startup cancellation", "Ordinary status inspection keeps", "both ordinary and retained startup", "eight-second startup timeout", "cannot replay its consumed admission", "not loaded-definition", "snapshot's PID to equal the native", "another PID cannot", "only the original\nchild", "not OS-authenticated peer credentials", "snapshot can still\nlie about its PID", "runtime_controls:false"} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing live-only startup readiness boundary %q", want)
		}
	}
}

func TestDocumentationOriginalSuppliedRuntimeMaterialization(t *testing.T) {
	doc, err := Read("docs/guarded-agent-runner.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"`SuppliedRuntime`", "embedded-archive-sha256", "reads only this binary's embedded archive", "Capture performs no cache inspection", "development binary without the bundle refuses", "explicit host override does not require the bundle", "4096", "64-hex archive identity", "public/default JSON remains unchanged", "unique `.prepare-*` staging directory", "`.complete` marker", "old runtime directories are retained", "original disclosed root", "actual Node entrypoint", "there is no rollback, replay or automatic retry", "does not attest", "fresh exact-target", "`runtime_controls:false`"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("supplied runtime boundary omitted %q", contract)
		}
	}
}

func TestDocumentationPrivateInventoryBundleBoundaries(t *testing.T) {
	doc, err := Read("docs/integrations/pi-diagnostic-bundle.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"# Bounded private inventory bundle", "section: \"bundle\"", "Pi-only composition", "complete response allowlists", "16 reads", "96 KiB", "cooperative 30-second deadline", "15-second timeout", "section\nsnapshot", "resource-refresh-pending", "no partial bundle, fallback or automatic retry", "not an atomic snapshot", "these nine inventories", "`source_refs`", "`bindings`", "`workspace_resources`", "`agent_schedules`", "without parent/row filters", "following clipped summary IDs or inferring joins", "operation cleanup-target summaries", "Nested\nsummaries", "No private logs, repository files", "private local inspection only", "publication consent"} {
		if !strings.Contains(doc.Content, contract) {
			t.Errorf("private inventory bundle contract omitted %q", contract)
		}
	}
	capabilities, err := Read("docs/integrations/pi-maintenance-capabilities.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"section=bundle", "16 reads, 96 KiB", "no native CLI/daemon", "no automatic diagnostic-bundle export or publication", "Private logs\nremain separate", "runtime_controls: false", "verified_operation_resource_outcomes: false"} {
		if !strings.Contains(capabilities.Content, contract) {
			t.Errorf("bundle capability boundary omitted %q", contract)
		}
	}
}
