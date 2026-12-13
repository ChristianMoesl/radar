package doccheck

import (
	"strings"
	"testing"

	"radar"
)

func requireDocumentContains(t *testing.T, source string, want ...string) radar.Document {
	t.Helper()
	doc, err := radar.Read(source)
	if err != nil {
		t.Fatal(err)
	}
	requireContains(t, source, doc.Content, want...)
	return doc
}

func requireContains(t *testing.T, source, content string, want ...string) {
	t.Helper()
	for _, text := range want {
		if !strings.Contains(content, text) {
			t.Errorf("%s is missing %q", source, text)
		}
	}
}
