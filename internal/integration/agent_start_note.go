package integration

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

type AgentStartNoteEffect string

const (
	AgentStartNoteNone         AgentStartNoteEffect = "none"
	AgentStartNoteRetain       AgentStartNoteEffect = "retain"
	AgentStartNoteAttach       AgentStartNoteEffect = "attach"
	AgentStartNoteCreateAttach AgentStartNoteEffect = "create_attach"
)

// AgentStartNote is original requested canonical-note policy, not note contents,
// file/link attestation or consent. Retain performs no note/link repair. Attach
// links an existing note; CreateAttach first invokes the original note author.
type AgentStartNote struct {
	Effect                            AgentStartNoteEffect
	Path, LinkPath, LinkingKey, Title string
}

// AgentStartNotePreview retains copied bounded private policy. Its zero value is
// unknown, distinct from known none. JSON deliberately contains no private data.
type AgentStartNotePreview struct{ data *agentStartNoteData }
type agentStartNoteData struct {
	anchor string
	note   AgentStartNote
	bytes  int
}

func NewAgentStartNotePreview(anchor string, note AgentStartNote) (AgentStartNotePreview, error) {
	fail := func() (AgentStartNotePreview, error) {
		return AgentStartNotePreview{}, errors.New("exact original startup note disclosure unavailable")
	}
	text := func(s string) bool {
		return len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
	}
	path := func(s string) bool { return text(s) && filepath.IsAbs(s) && filepath.Clean(s) == s }
	if !path(anchor) || !text(note.Path) || !text(note.LinkPath) || !text(note.LinkingKey) || !text(note.Title) {
		return fail()
	}
	switch note.Effect {
	case AgentStartNoteNone:
		if note.Path != "" || note.LinkPath != "" || note.LinkingKey != "" || note.Title != "" {
			return fail()
		}
	case AgentStartNoteRetain, AgentStartNoteAttach, AgentStartNoteCreateAttach:
		if !path(note.Path) || note.LinkPath != filepath.Join(anchor, "notes.md") || note.Path == note.LinkPath || strings.TrimSpace(note.LinkingKey) == "" || strings.TrimSpace(note.LinkingKey) != note.LinkingKey {
			return fail()
		}
		if note.Effect == AgentStartNoteCreateAttach {
			if strings.TrimSpace(note.Title) == "" {
				return fail()
			}
		} else if note.Title != "" {
			return fail()
		}
	default:
		return fail()
	}
	note.Effect = AgentStartNoteEffect(strings.Clone(string(note.Effect)))
	note.Path, note.LinkPath, note.LinkingKey, note.Title = strings.Clone(note.Path), strings.Clone(note.LinkPath), strings.Clone(note.LinkingKey), strings.Clone(note.Title)
	d := &agentStartNoteData{anchor: strings.Clone(anchor), note: note, bytes: 1024 + 4*(len(anchor)+len(note.Path)+len(note.LinkPath)+len(note.LinkingKey)+len(note.Title))}
	return AgentStartNotePreview{data: d}, nil
}
func (p AgentStartNotePreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	return p.data != nil && p.data.anchor == binding.Path && (binding.Mode == "local" && binding.Sandbox == "" || binding.Mode == "sbx" && agentStartSandboxName.MatchString(binding.Sandbox))
}
func (p AgentStartNotePreview) Note() (AgentStartNote, bool) {
	if p.data == nil {
		return AgentStartNote{}, false
	}
	return p.data.note, true
}
func (p AgentStartNotePreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}
