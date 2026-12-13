package doccheck

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"radar"
	"radar/internal/protocol"
)

func TestDocumentationRepositoryPolicyCancellationBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/cli.md",
		"expiry withholds otherwise valid repository declarations", "including a missing", "settings are empty",
		"timer notification and after final native registration/configuration revalidation",
		"do not forcibly interrupt filesystem reads", "No extra read, cached fallback or automatic retry",
	)
}

func TestDocumentationRuntimeProbeCancellationBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/cli.md",
		"whole selected runtime page", "including earlier observations", "final registration revalidation",
		"`not_observed`", "`cancelled_or_timed_out`", "Absolute expiry applies",
		"No extra probe, cached fallback or automatic retry", "`agent_owner_count`",
		"including stopped registrations", "Leases\nremain `unknown_not_checked`",
		"changed or cancelled evidence is `unavailable` with no count, never\nzero",
	)
}

func TestDocumentationRuntimeRegisteredOwnersBoundedContract(t *testing.T) {
	doc, err := radar.Read("docs/integrations/pi-runtime-probe.md")
	if err != nil || doc.Title != "Pi registered-runtime observations" {
		t.Fatal("dedicated bounded runtime contract unavailable", err)
	}
	requireContains(t, doc.Source, doc.Content,
		"[Pi feedback diagnostics](pi-diagnostics.md)", "fresh interactive confirmation",
		"shared five-second deadline", "20 MiB", "private registry fingerprints", "fresh_bounded_registration",
		"agent_owner_count", "0..1024", "Stopped", "nested owners count and sibling paths do not",
		"not runtime ownership", "lease-holder identity", "overbudget or changed registrations",
		"omit the count, never zero", "unknown_not_checked", "Cancellation/expiry clears the count",
		"changed public counts invalidate cursors", "not a held reservation or atomic snapshot",
		"Persisted formats are unchanged", "schema 44", "fail closed without fallback",
		"complete runtime probe envelope",
	)
	index := requireDocumentContains(t, "docs/integrations/pi-diagnostics.md", "(pi-runtime-probe.md)")
	if strings.Contains(index.Content, "private registry fingerprints") {
		t.Fatal("keep the complete runtime contract in one bounded linked topic")
	}
}

func TestPiFeedbackDiagnosticsIsDedicatedEmbeddedTopic(t *testing.T) {
	guide := requireDocumentContains(t, "docs/integrations/pi.md", "[Pi feedback diagnostics](pi-diagnostics.md)")
	diagnostics, err := radar.Read("docs/integrations/pi-diagnostics.md")
	if err != nil || diagnostics.Title != "Pi feedback diagnostics" {
		t.Fatalf("dedicated diagnostics topic unavailable: %+v %v", diagnostics.Topic, err)
	}
	requireContains(t, diagnostics.Source, diagnostics.Content,
		"[Pi integration](pi.md)", "## Current-daemon managed operations", "native_handler_start_only",
		"native_handler_monotonic_elapsed", "elapsed_milliseconds", "unknown_not_captured",
		"phase_timing_evidence", "native_completed_phase_aggregates", "completed_intervals",
		"Nested phases overlap", "## Configuration policy and origins",
		"## Explicit native manual-cleanup previews", "## Explicit installation-wide collection refresh",
		"30-second", "collection-only adapter", "absolute deadline", "timer notification",
		"after activation-lock admission", "Final outcome classification",
		"independently returned collection-attempt counts", "## Explicit manual cleanup bundle guard check",
		"cleanup_check", "(pi-cleanup-check.md)", "complete_cleanup_execution_eligibility",
		"request_outcome_unknown_do_not_replay", "plan ID establishes", "freshness, not user consent",
		"does not call ordinary daemon refresh", "cleanup_apply", "schema 44",
		"native_cleanup_returned_target_summaries", "native_cleanup_execution_boundaries", "provider_call",
		"attempted_targets", "not_completed_may_be_partial", "complete integration envelope",
		"Unknown sibling fields", "native evidence shape",
		"## Durable-agent registration and checkpoint evidence", "complete agent inventory envelope",
		"Unavailable supervision never bypasses", "complete runtime probe envelope",
		"wrong targets and inconsistent evidence",
	)
	if strings.Contains(guide.Content, "native_handler_monotonic_elapsed") {
		t.Fatal("keep the detailed contract in one topic rather than duplicating it")
	}
}

func TestPiCleanupCheckContractIsSeparatelyBundled(t *testing.T) {
	diagnostics := requireDocumentContains(t, "docs/integrations/pi-diagnostics.md", "(pi-cleanup-check.md)")
	check, err := radar.Read("docs/integrations/pi-cleanup-check.md")
	if err != nil || check.Title != "Pi manual cleanup bundle guard checks" {
		t.Fatalf("guard-check topic unavailable: %+v %v", check.Topic, err)
	}
	requireContains(t, check.Source, check.Content,
		"[Pi feedback diagnostics](pi-diagnostics.md)", "## Explicit manual cleanup bundle guard check",
		"cleanup_check", "entire ordered resource bundle", "fresh interactive exact-task/scope confirmation",
		"cleanup.Service.CheckBundle", "coordination files/directories", "existing-inode probes",
		"no-created-lease-files", "cooperative 30-second", "automatically retried", "guards_passed_at_check",
		"not_passed_or_unavailable", "not be replayed", "last-moment checks", "schema 44", "No apply token",
	)
	if strings.Contains(diagnostics.Content, "cleanup.Service.CheckBundle") {
		t.Fatal("keep the detailed check contract in one bounded topic")
	}
}

func TestPiPolicyContractsAreSeparatelyBundled(t *testing.T) {
	diagnostics := requireDocumentContains(t, "docs/integrations/pi-diagnostics.md",
		"(pi-policy.md#configuration-policy-and-origins)",
		"(pi-policy.md#recorded-workspace-policy-diagnostics-schema-44)",
	)
	policy, err := radar.Read("docs/integrations/pi-policy.md")
	if err != nil || policy.Title != "Pi configuration and workspace policy" {
		t.Fatalf("policy topic unavailable: %+v %v", policy.Topic, err)
	}
	requireContains(t, policy.Source, policy.Content,
		"[Pi feedback diagnostics](pi-diagnostics.md)", "## Configuration policy and origins",
		"CLI-process global defaults", "daemon-process global defaults", "compiled_default",
		"configuration_file", "At most 64 KiB", "## Recorded workspace policy (diagnostics schema 44)",
		"registered_workspace_recipe_policy", "workspace_effective_policy", "historical per-setting",
		"public shape", "not private recipe bytes", "Pi validates the complete envelope",
		"not a registry/data migration", "separately installed Pi extension",
		"## Current registered member repository declarations (schema 44)",
		"current_member_repository_declarations", "registered source repository", "no repository override",
		"repository_default", "point-in-time checks",
	)
	if strings.Contains(diagnostics.Content, "At most 64 KiB") || strings.Contains(diagnostics.Content, "not private recipe bytes") {
		t.Fatal("keep detailed policy contracts in one bounded topic")
	}
}

func TestPiRecreationPreviewContractIsSeparatelyBundled(t *testing.T) {
	requireDocumentContains(t, "docs/integrations/pi-diagnostics.md", "(pi-recreation-preview.md)")
	doc, err := radar.Read("docs/integrations/pi-recreation-preview.md")
	if err != nil || doc.Title != "Exact registered sandbox recreation" {
		t.Fatalf("recreation proposal topic unavailable: %+v %v", doc.Topic, err)
	}
	requireContains(t, doc.Source, doc.Content,
		"recreation_preview", "parent_id=<exact registered workspace ID>", "old peers fail closed",
		"fresh interactive exact-parent/scope confirmation", "PreviewRecreateSandboxes", "planner once",
		"cooperative native budget is 30 seconds", "secret/policy", "readability", "auto-start", "unambiguous",
		"explicit nonnull `editable: false`", "missing/null evidence", "Repeated decoded object members",
		"full private registration/recipe snapshots", "revision drift", "1 MiB", "point-in-time", "preview_id",
		"recreate", "blocked", "skipped", "runtime_identity_observed", "ownership_evidence",
		"agent_owner_count", "lease_evidence", "two transient",
		"without creating coordination files/directories", "same-count owner changes", "same-status inode",
		"not runtime ownership", "writer admission", "including stopped registrations",
		"one independent native runtime listing", "without replanning or replay", "Ports, secrets and",
		"policies are not re-read", "unknown_fresh_execution_guards_not_run", "withheld",
		"complete available and", "No automatic retry or replay", "not** a native apply plan",
		"Other runtime controls remain unsupported", "SEPARATE fresh destructive confirmation",
		"monotonic 60-second expiry", "RecreateSandboxes", "native_restoration_checks_returned",
		"unverified_may_be_partial", "session", "duplicate (including escaped)",
	)
	requireDocumentContains(t, "docs/cli.md",
		"(integrations/pi-recreation-preview.md)",
		"schema 44",
	)
}

func TestPiManualCleanupExactPlanContractIsBundled(t *testing.T) {
	requireDocumentContains(t, "docs/integrations/pi-diagnostics.md",
		"## Explicit native manual-cleanup previews", "complete native plan", "Historical retained refs alone",
		"### Preview is freshness, not consent", "Git fetch --prune", "no lease file/directory is created",
		"32 KiB for the complete public", "never truncated or paged", "not another executor/cache", "missing",
		"workspace_id", "unknown workspace association", "stopped", "not a", "reservation",
		"### Separate exact-plan destructive apply", "separate fresh interactive destructive",
		"every ordered target/effect/safety", "no subset apply", "silent replan", "consumed before live",
		"coordination", "cleanup.Service.Execute", "cleanup_execution", "attempted Cleanup-call count",
		"not independently verified resource absence", "not forced cancellation or rollback",
		"cleanup_apply: true", "schema 44", "persisted formats", "expiry_cleanup_apply: true",
		"(pi-expiry-cleanup.md)",
	)
}

func TestPiDiagnosticsMaintenanceCapabilityBoundaries(t *testing.T) {
	doc, err := radar.Read("docs/integrations/pi-diagnostics.md")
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
			name: "overview",
			want: []string{
				"separately confirmed exact-plan manual and expired cleanup apply",
				"stopped-registration removal",
				"Full provider cleanup eligibility, durable operation history",
				"runtime controls remain unsupported",
			},
			stale: "cleanup apply\nand runtime controls are not yet exposed",
		},
		{
			name:    "collection_refresh",
			heading: "## Explicit installation-wide collection refresh",
			want: []string{
				"Collection refresh, exact-plan manual cleanup, exact runtime retirement, sandbox",
				"exact registered-workspace expiry",
				"registered-agent stop",
				"stopped-registration removal",
				"only maintenance apply flows currently exposed",
				"installation-wide **inspection never authorizes mutation**",
			},
			stale: "This is the only maintenance apply currently exposed",
		},
		{
			name:    "exact_native_retirement",
			heading: "## Exact native runtime retirement",
			want: []string{
				"SEPARATE fresh",
				"complete immutable ordered bundle",
				"existing bounded per-task cache",
				"IDs are",
				"freshness, never consent",
				"Stopped registered owners block",
				"unknown ownership refuses",
				"No destructive expiry escalation or silent replan",
				"native_bundle_returned_unverified",
				"not independent verification",
				"Other typed reconciliation and runtime controls",
				"remain unsupported",
			},
			stale: "Runtime-retirement apply and verified operation outcomes remain unsupported",
		},
		{
			name:    "cached_gc_plan",
			heading: "## Cleanup-retention and cached GC-plan explanations",
			want: []string{
				"gc_plan",
				"does not issue an apply token",
				"Separate exact-plan destructive apply",
				"separate whole-plan destructive consent flow",
				"separate native whole-plan consent flow",
			},
			stale: "Explicit provider previews and apply adapters remain separate future operations",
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
			requireContains(t, doc.Source, section, tc.want...)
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
	diagnostics := requireDocumentContains(t, "docs/integrations/pi-diagnostics.md", "(pi-expiry-cleanup.md)")
	doc, err := radar.Read("docs/integrations/pi-expiry-cleanup.md")
	if err != nil || doc.Title != "Exact registered-workspace expiry" {
		t.Fatalf("expiry topic unavailable: %+v %v", doc.Topic, err)
	}
	requireContains(t, doc.Source, doc.Content,
		"[Pi feedback diagnostics](pi-diagnostics.md)", "cleanup_mode: \"expired\"", "workspace_id",
		"expired mode rejects `parent_id`", "No row, cursor, limit, state", "provider Cleanup",
		"seven-day expiry gate", "including other", "fresh", "metadata-read approval",
		"complete ordered selected bundle", "32 KiB", "Paths, names, branches, messages",
		"Stopped registered owners block", "unknown", "SEPARATE",
		"interactive whole-plan destructive data-loss approval", "immutable", "identified Pi session",
		"never deletion consent", "consume the UI", "60-second monotonic one-use", "trusted",
		"including unpublished commits", "Missing-member cleanup retains its branch", "remote repositories",
		"authored-lifecycle", "not", "independent resource absence", "partial changes",
		"automatically retry or silently replan", "no paged/native-old fallback", "schema44",
		"No persisted data",
	)
	if strings.Contains(diagnostics.Content, "Missing-member cleanup retains its branch") {
		t.Fatal("keep detailed expiry disclosure in one bounded topic")
	}
}

func TestDocumentationPrivateInventoryBundleBoundaries(t *testing.T) {
	requireDocumentContains(t, "docs/integrations/pi-diagnostic-bundle.md",
		"# Bounded private inventory bundle", "section: \"bundle\"", "Pi-only composition",
		"complete response allowlists", "16 reads", "96 KiB", "cooperative 30-second deadline",
		"15-second timeout", "section\nsnapshot", "resource-refresh-pending",
		"no partial bundle, fallback or automatic retry", "not an atomic snapshot", "these nine inventories",
		"`source_refs`", "`bindings`", "`workspace_resources`", "`agent_schedules`",
		"without parent/row filters", "following clipped summary IDs or inferring joins",
		"operation cleanup-target summaries", "Nested\nsummaries", "No private logs, repository files",
		"private local inspection only", "publication consent",
	)
	requireDocumentContains(t, "docs/integrations/pi-maintenance-capabilities.md",
		"section=bundle", "16 reads, 96 KiB", "no native CLI/daemon",
		"no automatic diagnostic-bundle export or publication", "Private logs\nremain separate",
		"runtime_controls: false", "verified_operation_resource_outcomes: false",
	)
}
