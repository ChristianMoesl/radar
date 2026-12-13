package doccheck

import (
	"reflect"
	"strings"
	"testing"

	"radar"
	"radar/internal/integration"
	"radar/internal/protocol"
)

func requireObservationSection(t *testing.T, heading string, want ...string) {
	t.Helper()
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, heading+"\n")
	if !ok {
		t.Fatalf("%s is missing section %q", doc.Source, heading)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	requireContains(t, heading, section, want...)
}

func TestDocumentationAgentStartupListenerDirectoryObservation(t *testing.T) {
	requireObservationSection(t, "## Independent listener-directory observation",
		"listener_directory_present", "metadata-only", "existing listener probe", "Lstat", "identity and mode",
		"not\nnative creation attribution", "private permissions", "all-ancestor identity",
		"externally created", "Symlinks at either immediate target", "Unrelated directory writes",
		"changes restored between reads", "No listing, content reads, mkdir, chmod or repair",
		"native handler failure", "cancellation/expiry", "immutable and performs no I/O",
		"observation.listener_directory", "Unsupported/private provider values",
		"Missing/null/duplicate/escaped-duplicate/folded/type-invalid", "original preview", "all three scopes",
		"schema 44", "runtime_controls:false", "ordinary execution remain unchanged",
		"remaining independent resource outcomes", "restart/shutdown",
	)
}

func TestDocumentationIndependentAgentStartupLogTargetObservation(t *testing.T) {
	requireObservationSection(t, "## Independent runner-log target observation",
		"original_regular_log_retained", "accepted_created_log_present", "original_log_absence_preserved",
		"unknown", "Two bounded `Lstat` metadata reads",
		"Log-only uncertainty does not erase registration/listener facts", "not contents, append success, byte",
		"External writers/hard-link aliases", "restored between reads", "cancellation/expiry",
		"performs no I/O", "missing/null/duplicate/folded/private", "policy-inconsistent",
		"no public startup routing", "consent", "persisted-format", "restart remains separate",
	)
	requireDocumentContains(t, "docs/guarded-agent-start.md", "guarded-agent-start-disclosure.md#independent-runner-log-target-observation")
}

func TestDocumentationAgentStartupNoteLinkObservation(t *testing.T) {
	requireObservationSection(t, "## Independent note-link graph observation",
		"planned_note_link_and_regular_target_present", "Lstat", "Readlink", "never note contents",
		"relative link", "Link bytes must exactly equal", "lexical-clean comparison", "normalized-equivalent",
		"intermediate symlink", "Native retention/repair semantics remain unchanged",
		"Two complete observations", "identities and modes", "existing listener probe", "FIFO is never opened",
		"Retain does not repair", "externally created", "link-graph presence, not note identity",
		"linking-key/title/content", "native creation attribution", "sandbox access",
		"In-place body/size/mtime changes are allowed", "ancestors above", "changes restored",
		"not an\natomic snapshot", "native handler failure", "cancellation/expiry",
		"immutable and performs no I/O", "observation.note_link", "original retain/attach/create-attach policy",
		"Unsupported/private", "Missing/null/duplicate/", "escaped-duplicate/folded/type-invalid",
		"original-preview binding", "All three scopes", "schema 44", "runtime_controls:false",
		"consent authority changes", "remaining independent resource outcomes", "restart/shutdown",
	)
}

// Derive the field set from the staged wire type, not a separately maintained
// count: a future field must add a truthful row rather than silently outgrowing
// the approval/outcome inventory. Positive vocabularies use native constants.
func TestDocumentationAgentStartupStagedObservationInventory(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "### Staged observation inventory\n")
	if !ok {
		t.Fatal("missing complete source-backed staged observation inventory")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rows := map[string]string{}
	for _, line := range strings.Split(section, "\n") {
		columns := strings.Split(line, "|")
		if len(columns) != 5 {
			continue
		}
		key := strings.TrimSpace(columns[1])
		if !strings.HasPrefix(key, "`") || !strings.HasSuffix(key, "`") {
			continue
		}
		key = strings.Trim(key, "`")
		if _, duplicate := rows[key]; duplicate {
			t.Fatalf("duplicate observation row %q", key)
		}
		rows[key] = line
	}
	typ := reflect.TypeOf(protocol.DiagnosticAgentStartObservation{})
	unknown := reflect.ValueOf(protocol.UnknownDiagnosticAgentStartObservation())
	vocabulary := map[string][]string{
		"evidence":             {"bounded_native_start_reads"},
		"registration":         {string(integration.AgentStartRegistrationDesired), string(integration.AgentStartRegistrationOriginal)},
		"runner":               {string(integration.AgentStartRunnerPresent), string(integration.AgentStartRunnerAbsent)},
		"runner_log":           {string(integration.AgentStartRunnerLogOriginal), string(integration.AgentStartRunnerLogCreated), string(integration.AgentStartRunnerLogAbsent)},
		"shared_directory":     {string(integration.AgentStartSharedDirectoryPresent)},
		"registry":             {string(integration.AgentStartRegistryFinalPresent)},
		"listener_directory":   {string(integration.AgentStartListenerDirectoryPresent)},
		"note_link":            {string(integration.AgentStartNoteLinkPresent)},
		"worktree_directories": {string(integration.AgentStartWorktreeDirectoriesPresent)},
		"sandbox_runtime":      {string(integration.AgentStartSandboxRuntimeOriginalRunning)},
		"observed_at":          {"RFC3339Nano"},
	}
	if len(rows) != typ.NumField() || len(vocabulary) != typ.NumField() {
		t.Fatal("inventory differs from the actual staged observation type")
	}
	for field := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(field).Tag.Get("json"), ",")
		row, present := rows[name]
		if !present {
			t.Errorf("missing staged observation row %q", name)
			continue
		}
		values := append([]string(nil), vocabulary[name]...)
		if value := unknown.Field(field).String(); value != "" {
			values = append(values, value)
		}
		for _, value := range values {
			if !strings.Contains(row, "`"+value+"`") {
				t.Errorf("row %q omits native/unknown vocabulary %q", name, value)
			}
		}
	}
	requireContains(t, doc.Source, section,
		"not enabled startup routing", "not complete exact-effect disclosure",
		"original planned final normalized record", "post-attempt acquisition", "not Git checkout",
		"nonzero original worktree count", "No private selectors", "native handler error",
		"cancellation/expiry", "schema 44", "runtime_controls:false", "restart/shutdown",
	)
}

func TestDocumentationNativeAgentStartupRegistryObservation(t *testing.T) {
	requireObservationSection(t, "## Native final registry-record observation",
		"planned_final_registry_record_present", "Two independently read",
		"original planned final `after_setup`", "record equality, not proof", "externally written record",
		"already-equal original record", "native error", "one-use admission", "safe-retry",
		"AgentWorkspaceStartPlan.ObserveRegistry", "inside the native workspace provider",
		"opaque transient metadata snapshots", "compares\nthem without I/O", "serialize as `{}`",
		"no optional legacy provider fallback", "Consumed admission alone is insufficient",
		"pre-effect refusal checks", "In-flight execution", "fresh observation context",
		"observation-only marker", "workspacegroup.DiagnosticLoad", "1 MiB and 1,024 records",
		"no-follow/nonblocking", "does not create roots or coordination files",
		"acquire native\nregistry locks", "across the existing listener probe", "size/mtime changes",
		"whole-registry rewrite conservatively withholds",
		"independently of registration/listener/log/shared-directory", "cancellation/expiry", "denied approval",
		"immutable and\nperforms no I/O", "Only the finite state is retained", "known normalized native fields",
		"not unknown JSON extensions", "changes restored between reads", "observation.registry",
		"two native finite states", "Unsupported/private provider values", "pure projector\nperforms no I/O",
		"Missing/null/duplicate/escaped-duplicate/folded/private", "strict client", "Preview and\ncancellation",
		"prospective write count", "version-matched staged contract", "No compatibility fallback", "schema 44",
		"persisted formats", "ordinary executor or consent\nauthority", "restart/shutdown",
	)
}

func TestDocumentationNativeAgentStartupSharedDirectoryObservation(t *testing.T) {
	requireObservationSection(t, "## Native shared-directory observation",
		"private_directory_pair_present", "externally created", "native\nerror",
		"Two bounded metadata observations", "parent, child and parent again", "permission bits 0700",
		"No listing, content read", "Unrelated parent writes", "`unknown`", "independently of registration",
		"cancellation/expiry", "immutable and performs no I/O", "not all ancestors, OS ownership", "safe-retry",
		"observation.shared_directory", "two native finite states", "pure projector performs no I/O",
		"only with original `ensure_private`", "Missing/null/duplicate/escaped-duplicate/folded/private",
		"strict client", "version-matched staged contract", "schema 44", "persisted-format", "consent",
		"restart/shutdown",
	)
	requireDocumentContains(t, "docs/guarded-agent-start.md", "(guarded-agent-start-disclosure.md)")
}

func TestDocumentationAgentStartupWorktreeDirectoryObservation(t *testing.T) {
	requireObservationSection(t, "## Independent planned worktree-directory observation",
		"planned_worktree_directories_present", "every original EnsureWorktree destination", "not Git checkout",
		"repository identity", "plain\nempty directories", "Two complete observations", "Lstat",
		"identities\nand modes", "No Git commands", "A FIFO is never opened", "blocked kernel filesystem call",
		"known empty", "externally created", "directory size/mtime", "ancestors above the anchor",
		"changes restored", "atomic snapshot", "Other independently grounded", "Native handler failure",
		"one missing target", "Denied approval", "cancellation/expiry", "immutable and performs no I/O",
		"observation.worktree_directories", "nonzero original", "Unsupported/private",
		"Missing/null/duplicate/escaped-duplicate/folded/", "type-invalid", "Original-preview",
		"All three scopes", "schema 44", "runtime_controls:false", "consent authority changes",
		"remaining independent resource outcomes", "restart/shutdown", "Native EnsureWorktree semantics",
	)
}
