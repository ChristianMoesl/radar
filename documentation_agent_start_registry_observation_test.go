package radar_test

import (
	"strings"
	"testing"

	"radar"
)

func TestDocumentationNativeAgentStartupRegistryObservation(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "## Native final registry-record observation\n")
	if !ok {
		t.Fatal("missing independently grounded native registry-record boundary")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{"planned_final_registry_record_present", "Two independently read", "original planned final `after_setup`", "record equality, not proof", "externally written record", "already-equal original record", "native error", "one-use admission", "safe-retry", "AgentWorkspaceStartPlan.ObserveRegistry", "inside the native workspace provider", "opaque transient metadata snapshots", "compares\nthem without I/O", "serialize as `{}`", "no optional legacy provider fallback", "Consumed admission alone is insufficient", "pre-effect refusal checks", "In-flight execution", "fresh observation context", "observation-only marker", "workspacegroup.DiagnosticLoad", "1 MiB and 1,024 records", "no-follow/nonblocking", "does not create roots or coordination files", "acquire native\nregistry locks", "across the existing listener probe", "size/mtime changes", "whole-registry rewrite conservatively withholds", "independently of registration/listener/log/shared-directory", "cancellation/expiry", "denied approval", "immutable and\nperforms no I/O", "Only the finite state is retained", "known normalized native fields", "not unknown JSON extensions", "changes restored between reads", "observation.registry", "two native finite states", "Unsupported/private provider values", "pure projector\nperforms no I/O", "Missing/null/duplicate/escaped-duplicate/folded/private", "strict client", "Preview and\ncancellation", "prospective write count", "version-matched staged contract", "No compatibility fallback", "schema 44", "persisted formats", "ordinary executor or consent\nauthority", "restart/shutdown"} {
		if !strings.Contains(section, want) {
			t.Errorf("missing registry observation boundary %q", want)
		}
	}
}
