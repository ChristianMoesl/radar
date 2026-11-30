package integration

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func TestAgentStartWorktreeOriginalPolicyCopiesAndBinding(t *testing.T) {
	b := protocol.AgentWorkspaceBinding{Mode: "local", Path: "/private/workspace"}
	source := []AgentStartWorktree{{Repository: "/private/repository-a", Path: b.Path + "/a", BranchMode: WorkspaceBranchNew, Branch: "feature/a", Base: "HEAD", CopyFiles: []string{".env.fixture", "nested/file", ".env.fixture"}}, {Repository: "/private/repository-b", Path: b.Path + "/b", BranchMode: WorkspaceBranchExisting, Branch: "feature/b", Existing: true}}
	p, err := NewAgentStartWorktreePreview(b.Path, source)
	if err != nil || !p.ValidFor(b) || p.Count() != 2 || p.RetainedBytes() < 1024 {
		t.Fatal("lost bounded original worktrees", err)
	}
	for i, want := range source {
		got, ok := p.Worktree(i)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Fatal("lost ordered original policy")
		}
	}
	source[0].CopyFiles[0], source[0].Branch, source[1].Path = "private mutation", "changed", "/other"
	returned, _ := p.Worktree(0)
	returned.CopyFiles[0], returned.Branch = "private mutation", "changed"
	got, _ := p.Worktree(0)
	if got.Branch != "feature/a" || got.CopyFiles[0] != ".env.fixture" || got.CopyFiles[2] != ".env.fixture" {
		t.Fatal("mutable original policy or lost repetitions")
	}
	for _, index := range []int{-1, 2, 3} {
		if _, ok := p.Worktree(index); ok {
			t.Fatal("unsafe index")
		}
	}
	wrong := b
	wrong.Path = "/other"
	if p.ValidFor(wrong) || (AgentStartWorktreePreview{}).ValidFor(b) {
		t.Fatal("unknown/wrong anchor admitted")
	}
	b.Mode, b.Sandbox = "sbx", "fixture-sandbox"
	if !p.ValidFor(b) {
		t.Fatal("same anchor sandbox not supported")
	}
	b.Sandbox = "--private"
	if p.ValidFor(b) {
		t.Fatal("unsafe sandbox admitted")
	}
	raw, _ := json.Marshal(p)
	if string(raw) != "{}" {
		t.Fatal("private worktree policy serialized")
	}
	none, err := NewAgentStartWorktreePreview("/private/workspace", nil)
	if err != nil || none.Count() != 0 || !none.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local", Path: "/private/workspace"}) || none.RetainedBytes() <= 0 {
		t.Fatal("missing and known empty confused")
	}
}

func TestAgentStartWorktreeUnsafeOrOversizedPolicy(t *testing.T) {
	for _, kind := range []string{"relative_anchor", "anchor_control", "outside", "nested", "relative_repo", "unknown_mode", "blank_branch", "branch_control", "branch_utf8", "large_branch", "missing_base", "unexpected_base", "duplicate_path", "duplicate_branch", "absolute_copy", "escaping_copy", "unclean_copy", "empty_copy", "copy_control", "copy_utf8", "large_copy", "many_copies", "many_worktrees", "total_budget"} {
		t.Run(kind, func(t *testing.T) {
			anchor := "/private/workspace"
			w := AgentStartWorktree{Repository: "/private/repo", Path: anchor + "/member", BranchMode: WorkspaceBranchNew, Branch: "fixture", Base: "HEAD", CopyFiles: []string{"fixture"}}
			list := []AgentStartWorktree{w}
			switch kind {
			case "relative_anchor":
				anchor = "relative"
			case "anchor_control":
				anchor = "/private\nworkspace"
			case "outside":
				list[0].Path = "/other/member"
			case "nested":
				list[0].Path = anchor + "/nested/member"
			case "relative_repo":
				list[0].Repository = "private/repo"
			case "unknown_mode":
				list[0].BranchMode = "private-mode"
			case "blank_branch":
				list[0].Branch = " "
			case "branch_control":
				list[0].Branch = "private\nbranch"
			case "branch_utf8":
				list[0].Branch = string([]byte{0xff})
			case "large_branch":
				list[0].Branch = strings.Repeat("x", 4097)
			case "missing_base":
				list[0].Base = ""
			case "unexpected_base":
				list[0].BranchMode = WorkspaceBranchExisting
			case "duplicate_path":
				list = append(list, w)
			case "duplicate_branch":
				w.Path = anchor + "/other"
				list = append(list, w)
			case "absolute_copy":
				list[0].CopyFiles = []string{"/private/file"}
			case "escaping_copy":
				list[0].CopyFiles = []string{"../private"}
			case "unclean_copy":
				list[0].CopyFiles = []string{"nested/../private"}
			case "empty_copy":
				list[0].CopyFiles = []string{" "}
			case "copy_control":
				list[0].CopyFiles = []string{"private\x00file"}
			case "copy_utf8":
				list[0].CopyFiles = []string{string([]byte{0xff})}
			case "large_copy":
				list[0].CopyFiles = []string{strings.Repeat("x", 4097)}
			case "many_copies":
				list[0].CopyFiles = make([]string, 4097)
			case "many_worktrees":
				list = make([]AgentStartWorktree, 4097)
			case "total_budget":
				for i := 0; i < 300; i++ {
					list[0].CopyFiles = append(list[0].CopyFiles, strings.Repeat("x", 4096))
				}
			}
			p, err := NewAgentStartWorktreePreview(anchor, list)
			if err == nil || p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local", Path: anchor}) || strings.Contains(err.Error(), "private") {
				t.Fatal("unsafe evidence accepted or leaked")
			}
		})
	}
}
