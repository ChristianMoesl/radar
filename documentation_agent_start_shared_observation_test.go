package radar_test

import (
	"strings"
	"testing"

	"radar"
)

func TestDocumentationNativeAgentStartupSharedDirectoryObservation(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "## Native shared-directory observation\n")
	if !ok {
		t.Fatal("missing independently grounded native shared-directory boundary")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{"private_directory_pair_present", "externally created", "native\nerror", "Two bounded metadata observations", "parent, child and parent again", "permission bits 0700", "No listing, content read", "Unrelated parent writes", "`unknown`", "independently of registration", "cancellation/expiry", "immutable and performs no I/O", "not all ancestors, OS ownership", "safe-retry", "observation.shared_directory", "two native finite states", "pure projector performs no I/O", "only with original `ensure_private`", "Missing/null/duplicate/escaped-duplicate/folded/private", "strict client", "version-matched staged contract", "schema 44", "persisted-format", "consent", "restart/shutdown"} {
		if !strings.Contains(section, want) {
			t.Errorf("missing shared-directory observation boundary %q", want)
		}
	}
	guide, err := radar.Read("docs/guarded-agent-start.md")
	if err != nil || !strings.Contains(guide.Content, "(guarded-agent-start-disclosure.md)") {
		t.Fatal("startup guide does not link disclosure coverage", err)
	}
}
