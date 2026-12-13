package doccheck

import (
	"strings"
	"testing"

	"radar"
)

func TestDocumentationCatalog(t *testing.T) {
	topics := radar.Topics()
	if len(topics) < 20 {
		t.Fatal("incomplete documentation index", topics)
	}
	previous := ""
	for _, topic := range topics {
		if topic.Source <= previous || topic.Title == "" {
			t.Fatalf("invalid index entry: %+v", topic)
		}
		previous = topic.Source
		doc, err := radar.Read(topic.Source)
		if err != nil || doc.Topic != topic || !strings.HasPrefix(doc.Content, "# ") {
			t.Fatalf("invalid document: %+v %v", doc, err)
		}
		if len(doc.Content) > 64*1024 {
			t.Fatalf("split oversized topic %s before shipping it to Pi", topic.Source)
		}
	}
}

func TestDocumentationCannotReadHostFiles(t *testing.T) {
	for _, topic := range []string{
		"",
		".",
		"docs",
		"/etc/passwd",
		"../README.md",
		"docs/../README.md",
		"docs/configuration.md#files",
		"docs\\configuration.md",
		"go.mod",
		"secrets.yaml",
		"internal/pi/default-AGENTS.md",
	} {
		if _, err := radar.Read(topic); err == nil {
			t.Fatalf("accepted %q", topic)
		}
	}
}
