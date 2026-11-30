package integration

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

// AgentStartMount is one original effective same-path SBX CLI binding, in native
// execution order. It discloses access, not ownership, actual access or consent.
type AgentStartMount struct {
	Path     string
	ReadOnly bool
}

// AgentStartMountPreview is an immutable data-only snapshot. It contains no
// native plan, executor, provider or read callback. Copies share immutable data;
// indexed inspection returns values, never a writable slice. The zero value is
// the empty local list, unavailable for a sandbox. JSON deliberately remains {}.
// Equality identifies the same snapshot, not authority or content equivalence.
type AgentStartMountPreview struct{ data *agentStartMountData }
type agentStartMountData struct {
	mounts []AgentStartMount
	bytes  int
}

// NewAgentStartMountPreview validates finite lexical disclosure and detaches all
// retained data from caller-owned slices/string backing. These private admission
// limits do not change persisted formats or ordinary native mount semantics.
// Ambiguous/remapped arguments are unavailable, not silently reinterpreted.
func NewAgentStartMountPreview(mounts []AgentStartMount) (AgentStartMountPreview, error) {
	fail := func() (AgentStartMountPreview, error) {
		return AgentStartMountPreview{}, errors.New("exact original startup mount disclosure unavailable")
	}
	if len(mounts) > 4096 {
		return fail()
	}
	if len(mounts) == 0 {
		return AgentStartMountPreview{}, nil
	}
	size := 0
	seen := map[string]bool{}
	for _, m := range mounts {
		if len(m.Path) > 4096 || !filepath.IsAbs(m.Path) || filepath.Clean(m.Path) != m.Path || !utf8.ValidString(m.Path) || strings.ContainsRune(m.Path, ':') || strings.IndexFunc(m.Path, unicode.IsControl) >= 0 || seen[m.Path] {
			return fail()
		}
		seen[m.Path] = true
		size += 64 + len(m.Path)
		if size > 1024*1024 {
			return fail()
		}
	}
	data := &agentStartMountData{mounts: make([]AgentStartMount, len(mounts)), bytes: 1024 + 4*size}
	for i, m := range mounts {
		data.mounts[i] = AgentStartMount{Path: strings.Clone(m.Path), ReadOnly: m.ReadOnly}
	}
	return AgentStartMountPreview{data: data}, nil
}
func (p AgentStartMountPreview) Count() int {
	if p.data == nil {
		return 0
	}
	return len(p.data.mounts)
}
func (p AgentStartMountPreview) Mount(index int) (AgentStartMount, bool) {
	if index < 0 || index >= p.Count() {
		return AgentStartMount{}, false
	}
	return p.data.mounts[index], true
}
func (p AgentStartMountPreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}

// ValidFor additionally binds the first original native writable primary mount
// to the exact workspace. No filesystem/provider reads or normalization occur.
func (p AgentStartMountPreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	if binding.Mode == "local" {
		return binding.Sandbox == "" && p.Count() == 0
	}
	first, ok := p.Mount(0)
	return binding.Mode == "sbx" && agentStartSandboxName.MatchString(binding.Sandbox) && ok && first.Path == binding.Path && !first.ReadOnly
}
