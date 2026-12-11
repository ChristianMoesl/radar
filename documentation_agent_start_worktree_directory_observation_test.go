package radar_test

import (
	"strings"
	"testing"

	"radar"
)

func TestDocumentationAgentStartupWorktreeDirectoryObservation(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "## Independent planned worktree-directory observation\n")
	if !ok {
		t.Fatal("missing independently grounded directory-only boundary")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{"planned_worktree_directories_present", "every original EnsureWorktree destination", "not Git checkout", "repository identity", "plain\nempty directories", "Two complete observations", "Lstat", "identities\nand modes", "No Git commands", "A FIFO is never opened", "blocked kernel filesystem call", "known empty", "externally created", "directory size/mtime", "ancestors above the anchor", "changes restored", "atomic snapshot", "Other independently grounded", "Native handler failure", "one missing target", "Denied approval", "cancellation/expiry", "immutable and performs no I/O", "observation.worktree_directories", "nonzero original", "Unsupported/private", "Missing/null/duplicate/escaped-duplicate/folded/", "type-invalid", "Original-preview", "All three scopes", "schema 44", "runtime_controls:false", "consent authority changes", "remaining independent resource outcomes", "restart/shutdown", "Native EnsureWorktree semantics"} {
		if !strings.Contains(section, want) {
			t.Errorf("missing worktree-directory observation boundary %q", want)
		}
	}
}
