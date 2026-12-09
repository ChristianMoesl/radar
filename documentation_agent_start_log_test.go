package radar_test

import (
	"strings"
	"testing"

	"radar"
)

func TestDocumentationIndependentAgentStartupLogTargetObservation(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "## Independent runner-log target observation\n")
	if !ok {
		t.Fatal("missing independently grounded log boundary")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{"original_regular_log_retained", "accepted_created_log_present", "original_log_absence_preserved", "unknown", "Two bounded `Lstat` metadata reads", "Log-only uncertainty does not erase registration/listener facts", "not contents, append success, byte", "External writers/hard-link aliases", "restored between reads", "cancellation/expiry", "performs no I/O", "missing/null/duplicate/folded/private", "policy-inconsistent", "no public startup routing", "consent", "persisted-format", "restart remains separate"} {
		if !strings.Contains(section, want) {
			t.Errorf("missing log observation boundary %q", want)
		}
	}
	guide, err := radar.Read("docs/guarded-agent-start.md")
	if err != nil || !strings.Contains(guide.Content, "guarded-agent-start-disclosure.md#independent-runner-log-target-observation") {
		t.Fatal("startup guide does not link log target outcome boundary", err)
	}
}
