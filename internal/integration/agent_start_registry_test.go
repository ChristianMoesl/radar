package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func registryPreviewFixture() (string, AgentStartRegistryTarget, []AgentStartRegistryWrite) {
	anchor := "/private/workspace"
	record := `{"id":"fixture","path":"/private/workspace","private_recipe":{"command":"original"}}`
	return anchor, AgentStartRegistryTarget{Path: "/private/registry/.radar-workspaces.json", WorkspaceID: "fixture", Record: record}, []AgentStartRegistryWrite{{Phase: AgentStartRegistryBeforeRuntime, Record: record}, {Phase: AgentStartRegistryAfterSetup, Record: record}}
}
func TestAgentStartRegistryOriginalBoundedPrivatePolicy(t *testing.T) {
	a, target, writes := registryPreviewFixture()
	writes = append([]AgentStartRegistryWrite{{Phase: AgentStartRegistryNote, Record: target.Record}, {Phase: AgentStartRegistryMember, Record: target.Record}, {Phase: AgentStartRegistryMember, Record: target.Record}}, writes...)
	p, err := NewAgentStartRegistryPreview(a, target, writes)
	b := protocol.AgentWorkspaceBinding{ID: target.WorkspaceID, Path: a, Mode: "local"}
	got, known := p.Target()
	if err != nil || !known || got != target || !p.ValidFor(b) || p.Count() != 5 || p.RetainedBytes() < 1024+4*(len(target.Record)*6+len(target.Path)) {
		t.Fatal("lost original bounded registry policy", err)
	}
	writes[0].Record = "private-mutated"
	target.Record = "private-mutated"
	got.Path = "private-mutated"
	first, _ := p.Write(0)
	first.Record = "private-mutated"
	again, _ := p.Write(0)
	original, _ := p.Target()
	if again.Record == "private-mutated" || original.Path == "private-mutated" || original.Record == "private-mutated" {
		t.Fatal("caller mutated original")
	}
	for _, i := range []int{-1, 5, 100} {
		if _, ok := p.Write(i); ok {
			t.Fatal("invalid index exposed record")
		}
	}
	for _, wrong := range []protocol.AgentWorkspaceBinding{{ID: b.ID, Path: "/private/other", Mode: "local"}, {ID: "other", Path: a, Mode: "local"}, {ID: b.ID, Path: a, Mode: "unknown"}, {ID: b.ID, Path: a, Mode: "local", Sandbox: "fixture"}, {ID: b.ID, Path: a, Mode: "sbx", Sandbox: "--unsafe"}} {
		if p.ValidFor(wrong) {
			t.Fatal("wrong binding admitted")
		}
	}
	b.Mode, b.Sandbox = "sbx", "fixture"
	if !p.ValidFor(b) {
		t.Fatal("sandbox binding lost")
	}
	raw, _ := json.Marshal(p)
	public, _ := json.Marshal(AgentStartPreview{Registry: p})
	if strings.Contains(string(public), original.Path) || strings.Contains(string(public), "private_recipe") || strings.Contains(string(public), "original") {
		t.Fatal("private registry records entered public preview JSON")
	}
	var decoded AgentStartRegistryPreview
	if string(raw) != "{}" || json.Unmarshal(raw, &decoded) != nil || decoded.ValidFor(b) {
		t.Fatal("private record serialized or authority restored")
	}
	var zero AgentStartRegistryPreview
	if _, ok := zero.Target(); ok || zero.Count() != 0 || zero.RetainedBytes() != 0 || zero.ValidFor(b) {
		t.Fatal("missing became known registry policy")
	}
}
func TestAgentStartRegistryRejectsInvalidOrOversizedPolicy(t *testing.T) {
	for _, kind := range []string{"anchor", "target", "id", "missing_original", "malformed", "invalid_utf8", "wrong_record_id", "wrong_record_path", "no_writes", "one_write", "wrong_first", "reordered_final", "note_after_member", "oversized_record", "oversized_combined", "too_many"} {
		t.Run(kind, func(t *testing.T) {
			a, target, w := registryPreviewFixture()
			switch kind {
			case "anchor":
				a = "relative"
			case "target":
				target.Path = "/private/../registry"
			case "id":
				target.WorkspaceID = "private\nidentity"
			case "missing_original":
				target.Record = "null"
			case "malformed":
				w[0].Record = `{"id":`
			case "invalid_utf8":
				w[0].Record = string([]byte{0xff})
			case "wrong_record_id":
				w[0].Record = `{"id":"other","path":"/private/workspace"}`
			case "wrong_record_path":
				w[0].Record = `{"id":"fixture","path":"/private/other"}`
			case "no_writes":
				w = nil
			case "one_write":
				w = w[:1]
			case "wrong_first":
				w = append([]AgentStartRegistryWrite{{Phase: "private-effect", Record: target.Record}}, w...)
			case "reordered_final":
				w[0], w[1] = w[1], w[0]
			case "note_after_member":
				w = append([]AgentStartRegistryWrite{{Phase: AgentStartRegistryMember, Record: target.Record}, {Phase: AgentStartRegistryNote, Record: target.Record}}, w...)
			case "oversized_record":
				target.Record = `{"id":"fixture","path":"/private/workspace","data":"` + strings.Repeat("x", 1024*1024) + `"}`
			case "oversized_combined":
				big := `{"id":"fixture","path":"/private/workspace","data":"` + strings.Repeat("x", 400000) + `"}`
				target.Record = big
				w[0].Record, w[1].Record = big, big
			case "too_many":
				w = make([]AgentStartRegistryWrite, 4097)
			}
			p, err := NewAgentStartRegistryPreview(a, target, w)
			if err == nil || p.RetainedBytes() != 0 || strings.Contains(err.Error(), "private") {
				t.Fatal("invalid policy admitted or leaked")
			}
		})
	}
}
