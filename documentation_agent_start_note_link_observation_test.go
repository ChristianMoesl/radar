package radar_test

import (
	"strings"
	"testing"

	"radar"
)

func TestDocumentationAgentStartupNoteLinkObservation(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "## Independent note-link graph observation\n")
	if !ok {
		t.Fatal("missing independently grounded note-link boundary")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{"planned_note_link_and_regular_target_present", "Lstat", "Readlink", "never note contents", "relative link", "Link bytes must exactly equal", "lexical-clean comparison", "normalized-equivalent", "intermediate symlink", "Native retention/repair semantics remain unchanged", "Two complete observations", "identities and modes", "existing listener probe", "FIFO is never opened", "Retain does not repair", "externally created", "link-graph presence, not note identity", "linking-key/title/content", "native creation attribution", "sandbox access", "In-place body/size/mtime changes are allowed", "ancestors above", "changes restored", "not an\natomic snapshot", "native handler failure", "cancellation/expiry", "immutable and performs no I/O", "observation.note_link", "original retain/attach/create-attach policy", "Unsupported/private", "Missing/null/duplicate/", "escaped-duplicate/folded/type-invalid", "original-preview binding", "All three scopes", "schema 44", "runtime_controls:false", "consent authority changes", "remaining independent resource outcomes", "restart/shutdown"} {
		if !strings.Contains(section, want) {
			t.Errorf("missing note-link observation boundary %q", want)
		}
	}
}
