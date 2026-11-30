package integration

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

// AgentStartWorktree discloses an original native EnsureWorktree request. Existing
// is the original checkout observation, not a reservation. Existing branch mode
// can create a local tracking branch from origin; new mode selects Base. Native
// revalidation, copy-file rules and per-branch admission remain authoritative.
// This is not frozen Git argv, ref/content attestation or worktree removal consent.
type AgentStartWorktree struct {
	Repository, Path string
	BranchMode       WorkspaceBranchMode
	Branch, Base     string
	Existing         bool
	CopyFiles        []string
}

// AgentStartWorktreePreview is private immutable data. Zero is unknown, not known
// empty. JSON is deliberately {}. Indexed inspection returns detached copies,
// never original mutable slices, callbacks, a provider or an execution selector.
type AgentStartWorktreePreview struct{ data *agentStartWorktreeData }
type agentStartWorktreeData struct {
	anchor    string
	worktrees []AgentStartWorktree
	bytes     int
}

func NewAgentStartWorktreePreview(anchor string, worktrees []AgentStartWorktree) (AgentStartWorktreePreview, error) {
	fail := func() (AgentStartWorktreePreview, error) {
		return AgentStartWorktreePreview{}, errors.New("exact original startup worktree disclosure unavailable")
	}
	text := func(s string) bool {
		return len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
	}
	path := func(s string) bool { return text(s) && filepath.IsAbs(s) && filepath.Clean(s) == s }
	if !path(anchor) || len(worktrees) > 4096 {
		return fail()
	}
	size := 256 + len(anchor)
	seen := map[string]bool{}
	branches := map[string]bool{}
	for _, w := range worktrees {
		if !path(w.Repository) || !path(w.Path) || filepath.Dir(w.Path) != anchor || seen[w.Path] || branches[w.Repository+"\x00"+w.Branch] || !text(w.Branch) || strings.TrimSpace(w.Branch) == "" || strings.TrimSpace(w.Branch) != w.Branch || !text(w.Base) || strings.TrimSpace(w.Base) != w.Base || len(w.CopyFiles) > 4096 {
			return fail()
		}
		switch w.BranchMode {
		case WorkspaceBranchNew:
			if w.Base == "" {
				return fail()
			}
		case WorkspaceBranchExisting:
			if w.Base != "" {
				return fail()
			}
		default:
			return fail()
		}
		seen[w.Path] = true
		branches[w.Repository+"\x00"+w.Branch] = true
		size += 512 + len(w.Repository) + len(w.Path) + len(w.Branch) + len(w.Base)
		for _, name := range w.CopyFiles {
			if !text(name) || strings.TrimSpace(name) == "" || filepath.IsAbs(name) || filepath.Clean(name) != name || name == "." || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
				return fail()
			}
			size += 256 + len(name)
			if size > 1024*1024 {
				return fail()
			}
		}
		if size > 1024*1024 {
			return fail()
		}
	}
	d := &agentStartWorktreeData{anchor: strings.Clone(anchor), worktrees: make([]AgentStartWorktree, len(worktrees)), bytes: 1024 + 4*size}
	for i, w := range worktrees {
		w.Repository, w.Path, w.Branch, w.Base = strings.Clone(w.Repository), strings.Clone(w.Path), strings.Clone(w.Branch), strings.Clone(w.Base)
		w.BranchMode = WorkspaceBranchMode(strings.Clone(string(w.BranchMode)))
		w.CopyFiles = append([]string(nil), w.CopyFiles...)
		for j, name := range w.CopyFiles {
			w.CopyFiles[j] = strings.Clone(name)
		}
		d.worktrees[i] = w
	}
	return AgentStartWorktreePreview{data: d}, nil
}
func (p AgentStartWorktreePreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	return p.data != nil && p.data.anchor == binding.Path && (binding.Mode == "local" && binding.Sandbox == "" || binding.Mode == "sbx" && agentStartSandboxName.MatchString(binding.Sandbox))
}
func (p AgentStartWorktreePreview) Count() int {
	if p.data == nil {
		return 0
	}
	return len(p.data.worktrees)
}
func (p AgentStartWorktreePreview) Worktree(index int) (AgentStartWorktree, bool) {
	if index < 0 || index >= p.Count() {
		return AgentStartWorktree{}, false
	}
	w := p.data.worktrees[index]
	w.CopyFiles = append([]string(nil), w.CopyFiles...)
	return w, true
}
func (p AgentStartWorktreePreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}
