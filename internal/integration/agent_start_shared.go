package integration

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

type AgentStartSharedDirectoryEffect string

const (
	AgentStartSharedDirectoryNone          AgentStartSharedDirectoryEffect = "none"
	AgentStartSharedDirectoryEnsurePrivate AgentStartSharedDirectoryEffect = "ensure_private"
)

// AgentStartSharedDirectory describes original native policy, not observed
// existence, permissions, content or an outcome. EnsurePrivate may create the
// recorded parent and child; existing directories must already have mode 0700.
// It never promises chmod, repair, removal or rollback.
type AgentStartSharedDirectory struct {
	Effect       AgentStartSharedDirectoryEffect
	Parent, Path string
	Mode         uint32
}

// AgentStartSharedDirectoryPreview is copied bounded private data. Zero is
// unavailable, distinct from known none. JSON exposes no paths or policy.
type AgentStartSharedDirectoryPreview struct {
	data *agentStartSharedDirectoryData
}
type agentStartSharedDirectoryData struct {
	anchor    string
	directory AgentStartSharedDirectory
	bytes     int
}

// NewAgentStartSharedDirectoryPreview projects only the recorded target and
// native fixed permission requirement. An empty target never invents a path.
// The trusted workspace provider must validate its resource ownership/identity
// rule before constructing this data-only capability; core imports no provider.
func NewAgentStartSharedDirectoryPreview(anchor, path string) (AgentStartSharedDirectoryPreview, error) {
	fail := func() (AgentStartSharedDirectoryPreview, error) {
		return AgentStartSharedDirectoryPreview{}, errors.New("exact original startup shared directory disclosure unavailable")
	}
	validPath := func(s string) bool {
		return len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0 && filepath.IsAbs(s) && filepath.Clean(s) == s
	}
	if !validPath(anchor) || path != "" && (!validPath(path) || path == anchor || filepath.Dir(path) == path) {
		return fail()
	}
	directory := AgentStartSharedDirectory{Effect: AgentStartSharedDirectoryNone}
	if path != "" {
		directory = AgentStartSharedDirectory{Effect: AgentStartSharedDirectoryEnsurePrivate, Path: strings.Clone(path), Parent: strings.Clone(filepath.Dir(path)), Mode: 0o700}
	}
	d := &agentStartSharedDirectoryData{anchor: strings.Clone(anchor), directory: directory, bytes: 1024 + 4*(len(anchor)+len(directory.Parent)+len(directory.Path))}
	return AgentStartSharedDirectoryPreview{data: d}, nil
}
func (p AgentStartSharedDirectoryPreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	if p.data == nil || p.data.anchor != binding.Path {
		return false
	}
	return binding.Mode == "local" && binding.Sandbox == "" && p.data.directory.Effect == AgentStartSharedDirectoryNone || binding.Mode == "sbx" && agentStartSandboxName.MatchString(binding.Sandbox)
}
func (p AgentStartSharedDirectoryPreview) Directory() (AgentStartSharedDirectory, bool) {
	if p.data == nil {
		return AgentStartSharedDirectory{}, false
	}
	return p.data.directory, true
}
func (p AgentStartSharedDirectoryPreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}
