package integration

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

type AgentStartRegistryPhase string

const (
	AgentStartRegistryNote          AgentStartRegistryPhase = "after_note_attachment"
	AgentStartRegistryMember        AgentStartRegistryPhase = "after_worktree_addition"
	AgentStartRegistryBeforeRuntime AgentStartRegistryPhase = "before_runtime"
	AgentStartRegistryAfterSetup    AgentStartRegistryPhase = "after_setup"
)

// Records are complete normalized native target objects, not a whole registry,
// an executor or fresh observations. Only the native provider validates
// its concrete schema/ownership. These private data-only copies grant no consent.
// A checkpoint is conditional on reaching it; earlier writes may survive failure.
type AgentStartRegistryTarget struct{ Path, WorkspaceID, Record string }
type AgentStartRegistryWrite struct {
	Phase  AgentStartRegistryPhase
	Record string
}

// AgentStartRegistryPreview is immutable private original policy. JSON is {};
// decoding it cannot recover evidence. No executor, provider or client selector
// is retained. Inspection returns detached values without I/O or admission renewal.
type AgentStartRegistryPreview struct{ data *agentStartRegistryData }
type agentStartRegistryData struct {
	anchor string
	target AgentStartRegistryTarget
	writes []AgentStartRegistryWrite
	bytes  int
}

func NewAgentStartRegistryPreview(anchor string, target AgentStartRegistryTarget, writes []AgentStartRegistryWrite) (AgentStartRegistryPreview, error) {
	fail := func() (AgentStartRegistryPreview, error) {
		return AgentStartRegistryPreview{}, errors.New("exact original startup registry disclosure unavailable")
	}
	text := func(s string) bool {
		return len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
	}
	path := func(s string) bool { return text(s) && filepath.IsAbs(s) && filepath.Clean(s) == s }
	if !path(anchor) || !path(target.Path) || !text(target.WorkspaceID) || strings.TrimSpace(target.WorkspaceID) != target.WorkspaceID || target.WorkspaceID == "" || len(writes) < 2 || len(writes) > 4096 {
		return fail()
	}
	// Core checks only bounded object identity, not a concrete provider schema.
	// The native provider constructs these records from its normalized full plan.
	record := func(raw string) bool {
		var identity struct{ ID, Path string }
		return len(raw) <= 1024*1024 && utf8.ValidString(raw) && json.Unmarshal([]byte(raw), &identity) == nil && identity.ID == target.WorkspaceID && identity.Path == anchor
	}
	size := 1024 + len(anchor) + len(target.Path) + len(target.WorkspaceID) + len(target.Record)
	if size > 1024*1024 || !record(target.Record) {
		return fail()
	}
	for i, w := range writes {
		size += 256 + len(w.Record) + len(w.Phase)
		if size > 1024*1024 || !record(w.Record) {
			return fail()
		}
		switch {
		case i == len(writes)-1:
			if w.Phase != AgentStartRegistryAfterSetup {
				return fail()
			}
		case i == len(writes)-2:
			if w.Phase != AgentStartRegistryBeforeRuntime {
				return fail()
			}
		default:
			if w.Phase != AgentStartRegistryMember && (w.Phase != AgentStartRegistryNote || i != 0) {
				return fail()
			}
		}
	}
	d := &agentStartRegistryData{anchor: strings.Clone(anchor), target: AgentStartRegistryTarget{Path: strings.Clone(target.Path), WorkspaceID: strings.Clone(target.WorkspaceID), Record: strings.Clone(target.Record)}, writes: make([]AgentStartRegistryWrite, len(writes)), bytes: 1024 + 4*size}
	for i, w := range writes {
		d.writes[i] = AgentStartRegistryWrite{Phase: AgentStartRegistryPhase(strings.Clone(string(w.Phase))), Record: strings.Clone(w.Record)}
	}
	return AgentStartRegistryPreview{data: d}, nil
}
func (p AgentStartRegistryPreview) ValidFor(b protocol.AgentWorkspaceBinding) bool {
	return p.data != nil && p.data.anchor == b.Path && p.data.target.WorkspaceID == b.ID && (b.Mode == "local" && b.Sandbox == "" || b.Mode == "sbx" && agentStartSandboxName.MatchString(b.Sandbox))
}
func (p AgentStartRegistryPreview) Target() (AgentStartRegistryTarget, bool) {
	if p.data == nil {
		return AgentStartRegistryTarget{}, false
	}
	return p.data.target, true
}
func (p AgentStartRegistryPreview) Count() int {
	if p.data == nil {
		return 0
	}
	return len(p.data.writes)
}
func (p AgentStartRegistryPreview) Write(index int) (AgentStartRegistryWrite, bool) {
	if index < 0 || index >= p.Count() {
		return AgentStartRegistryWrite{}, false
	}
	return p.data.writes[index], true
}
func (p AgentStartRegistryPreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}
