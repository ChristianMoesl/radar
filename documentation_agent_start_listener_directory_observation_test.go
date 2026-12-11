package radar_test

import (
	"strings"
	"testing"

	"radar"
)

func TestDocumentationAgentStartupListenerDirectoryObservation(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "## Independent listener-directory observation\n")
	if !ok {
		t.Fatal("missing independently grounded listener-directory boundary")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{"listener_directory_present", "metadata-only", "existing listener probe", "Lstat", "identity and mode", "not\nnative creation attribution", "private permissions", "all-ancestor identity", "externally created", "Symlinks at either immediate target", "Unrelated directory writes", "changes restored between reads", "No listing, content reads, mkdir, chmod or repair", "native handler failure", "cancellation/expiry", "immutable and performs no I/O", "observation.listener_directory", "Unsupported/private provider values", "Missing/null/duplicate/escaped-duplicate/folded/type-invalid", "original preview", "all three scopes", "schema 44", "runtime_controls:false", "ordinary execution remain unchanged", "remaining independent resource outcomes", "restart/shutdown"} {
		if !strings.Contains(section, want) {
			t.Errorf("missing listener-directory observation boundary %q", want)
		}
	}
}
