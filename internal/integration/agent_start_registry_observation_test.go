package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAgentStartRegistryEvidenceIsOpaqueAndUnknownDoesNotMatch(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "record")
	if err := os.WriteFile(path, []byte("PRIVATE-record"), 0600); err != nil {
		t.Fatal(err)
	}
	dir, _ := os.Lstat(root)
	file, _ := os.Lstat(path)
	o := NewAgentStartRegistryEvidence(dir, file)
	if !o.Same(o) {
		t.Fatal("valid metadata was not retained")
	}
	for _, unknown := range []AgentStartRegistryEvidence{{}, NewAgentStartRegistryEvidence(nil, file), NewAgentStartRegistryEvidence(dir, nil), NewAgentStartRegistryEvidence(file, file), NewAgentStartRegistryEvidence(dir, dir)} {
		if unknown.Same(unknown) || unknown.Same(o) || o.Same(unknown) {
			t.Fatal("unknown/unsafe metadata matched")
		}
	}
	raw, err := json.Marshal(o)
	if err != nil || string(raw) != "{}" {
		t.Fatal("metadata identifiers serialized", err)
	}
	var decoded AgentStartRegistryEvidence
	if json.Unmarshal(raw, &decoded) != nil || decoded.Same(o) {
		t.Fatal("JSON restored evidence")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if !o.Same(o) {
		t.Fatal("comparison performed I/O or changed captured metadata")
	}
}
