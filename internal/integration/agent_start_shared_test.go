package integration

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentStartSharedDirectoryOriginalPolicyAndBinding(t *testing.T) {
	b := protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture", Path: "/private/workspace"}
	path := filepath.Join("/private/exchange", workspacegroup.SharedDirectoryParent, workspacegroup.ID(b.Path))
	for _, target := range []string{"", path} {
		p, err := NewAgentStartSharedDirectoryPreview(b.Path, target)
		got, ok := p.Directory()
		if err != nil || !ok || !p.ValidFor(b) || p.RetainedBytes() < 1024+4*(len(b.Path)+len(got.Path)+len(got.Parent)) {
			t.Fatal("lost bounded original shared policy", err)
		}
		if target == "" {
			if got != (AgentStartSharedDirectory{Effect: AgentStartSharedDirectoryNone}) {
				t.Fatal("invented a shared target")
			}
		} else if got != (AgentStartSharedDirectory{Effect: AgentStartSharedDirectoryEnsurePrivate, Path: target, Parent: filepath.Dir(target), Mode: 0o700}) {
			t.Fatal("wrong native target/permission policy", got)
		}
		original := got
		got.Path, got.Parent, got.Mode, got.Effect = "/private/replacement", "changed", 0o777, "private-effect"
		if again, _ := p.Directory(); again != original {
			t.Fatal("caller mutated original")
		}
		for _, wrong := range []protocol.AgentWorkspaceBinding{{Mode: "sbx", Sandbox: "fixture", Path: "/private/other"}, {Mode: "sbx", Sandbox: "--unsafe", Path: b.Path}, {Mode: "unknown", Path: b.Path}, {Mode: "local", Sandbox: "fixture", Path: b.Path}} {
			if p.ValidFor(wrong) {
				t.Fatal("wrong binding admitted")
			}
		}
		if p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local", Path: b.Path}) != (target == "") {
			t.Fatal("local binding invented shared preparation")
		}
		raw, _ := json.Marshal(p)
		var decoded AgentStartSharedDirectoryPreview
		if string(raw) != "{}" || json.Unmarshal(raw, &decoded) != nil || decoded.ValidFor(b) {
			t.Fatal("private policy serialized or restored admission")
		}
	}
	var zero AgentStartSharedDirectoryPreview
	if _, ok := zero.Directory(); ok || zero.ValidFor(b) || zero.RetainedBytes() != 0 {
		t.Fatal("unknown became known none")
	}
}

func TestAgentStartSharedDirectoryUnsafeOrOversizedPolicy(t *testing.T) {
	anchor := "/private/workspace"
	path := filepath.Join("/private/exchange", workspacegroup.SharedDirectoryParent, workspacegroup.ID(anchor))
	for _, bad := range []struct{ anchor, path string }{
		{"", ""}, {"relative", ""}, {"/private/../workspace", ""}, {"/private\nworkspace", ""}, {"/" + string([]byte{0xff}), ""}, {"/" + strings.Repeat("x", 4096), ""},
		{anchor, "relative"}, {anchor, path + "/.."}, {anchor, "/private\nexchange/radar-workspaces/" + workspacegroup.ID(anchor)}, {anchor, "/" + string([]byte{0xff})},
		{anchor, filepath.Join("/"+strings.Repeat("x", 4096), "radar-workspaces", workspacegroup.ID(anchor))},
		{anchor, filepath.Join("/private/exchange", "wrong-parent", workspacegroup.ID(anchor))}, {anchor, filepath.Join("/private/exchange", "radar-workspaces", workspacegroup.ID("/private/other"))},
	} {
		p, err := NewAgentStartSharedDirectoryPreview(bad.anchor, bad.path)
		if err == nil || p.RetainedBytes() != 0 || p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture", Path: bad.anchor}) || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe target accepted or leaked")
		}
	}
}
