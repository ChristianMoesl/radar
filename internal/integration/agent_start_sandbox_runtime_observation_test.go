package integration

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAgentStartSandboxRuntimeEvidenceOpaqueBoundedAndExact(t *testing.T) {
	original := NewAgentStartSandboxRuntimeEvidence("fixture", "PRIVATE-original-id", "running")
	if !original.SameFor("fixture", original) {
		t.Fatal("original running evidence unavailable")
	}
	raw, err := json.Marshal(original)
	if err != nil || string(raw) != "{}" {
		t.Fatal("private runtime evidence serialized")
	}
	for _, row := range [][3]string{{"fixture", "PRIVATE-original-id", "running"}, {"other", "PRIVATE-original-id", "running"}, {"fixture", "replacement", "running"}, {"fixture", "PRIVATE-original-id", "stopped"}, {"fixture", "PRIVATE-original-id", "unknown"}, {"fixture", "", "running"}, {"fixture", " ", "running"}, {"fixture", "bad\nidentity", "running"}, {"fixture", strings.Repeat("x", 4097), "running"}, {"fixture", string([]byte{255}), "running"}, {"bad/name", "id", "running"}, {"", "id", "running"}} {
		got := NewAgentStartSandboxRuntimeEvidence(row[0], row[1], row[2])
		want := row == [3]string{"fixture", "PRIVATE-original-id", "running"}
		if original.SameFor("fixture", got) != want || got.SameFor("fixture", original) != want {
			t.Fatal("unknown or replacement lifetime matched")
		}
	}
	var zero AgentStartSandboxRuntimeEvidence
	if zero.SameFor("", zero) || original.SameFor("other", original) {
		t.Fatal("unknown/name-only evidence accepted")
	}
}
