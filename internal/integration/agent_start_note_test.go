package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func TestAgentStartNoteOriginalPolicyCopiesAndBinding(t *testing.T) {
	b := protocol.AgentWorkspaceBinding{Mode: "local", Path: "/private/workspace"}
	for _, effect := range []AgentStartNoteEffect{AgentStartNoteNone, AgentStartNoteRetain, AgentStartNoteAttach, AgentStartNoteCreateAttach} {
		note := AgentStartNote{Effect: effect}
		if effect != AgentStartNoteNone {
			note.Path, note.LinkPath, note.LinkingKey = "/private/note.md", b.Path+"/notes.md", "fixture:note:original"
		}
		if effect == AgentStartNoteCreateAttach {
			note.Title = "  Original exact title  "
		}
		p, err := NewAgentStartNotePreview(b.Path, note)
		if err != nil || !p.ValidFor(b) || p.RetainedBytes() < 1024 {
			t.Fatal("missing bounded original", err)
		}
		got, ok := p.Note()
		if !ok || got != note {
			t.Fatal("lost original note policy")
		}
		got.Path, got.Title = "/private/replacement", "changed"
		again, _ := p.Note()
		if again != note {
			t.Fatal("caller mutated original")
		}
		wrong := b
		wrong.Path = "/private/other"
		if p.ValidFor(wrong) {
			t.Fatal("wrong anchor admitted")
		}
		wrong = b
		wrong.Mode = "sbx"
		wrong.Sandbox = "fixture-sandbox"
		if !p.ValidFor(wrong) {
			t.Fatal("sandbox anchor refused")
		}
		wrong.Sandbox = "--unsafe"
		if p.ValidFor(wrong) {
			t.Fatal("unsafe sandbox admitted")
		}
		raw, _ := json.Marshal(p)
		if string(raw) != "{}" {
			t.Fatal("private original note serialized")
		}
	}
	var zero AgentStartNotePreview
	if zero.ValidFor(b) || zero.RetainedBytes() != 0 {
		t.Fatal("unknown is known none")
	}
	if _, ok := zero.Note(); ok {
		t.Fatal("unknown note available")
	}
}

func TestAgentStartNoteUnsafeOrOversizedPolicy(t *testing.T) {
	for _, kind := range []string{"relative_anchor", "unclean_anchor", "anchor_control", "anchor_utf8", "unknown_effect", "relative_note", "unclean_note", "note_control", "note_utf8", "large_note", "wrong_link", "self_link", "empty_key", "key_whitespace", "key_control", "key_utf8", "large_key", "empty_title", "title_control", "title_utf8", "large_title", "retain_title", "attach_title", "none_path", "none_link", "none_key", "none_title"} {
		t.Run(kind, func(t *testing.T) {
			anchor := "/private/workspace"
			note := AgentStartNote{Effect: AgentStartNoteCreateAttach, Path: "/private/note.md", LinkPath: anchor + "/notes.md", LinkingKey: "fixture:note:original", Title: "Original"}
			switch kind {
			case "relative_anchor":
				anchor = "private"
			case "unclean_anchor":
				anchor = "/private/../workspace"
			case "anchor_control":
				anchor = "/private\nworkspace"
			case "anchor_utf8":
				anchor = "/" + string([]byte{0xff})
			case "unknown_effect":
				note.Effect = "private-effect"
			case "relative_note":
				note.Path = "private.md"
			case "unclean_note":
				note.Path = "/private/../note.md"
			case "note_control":
				note.Path = "/private\nnote.md"
			case "note_utf8":
				note.Path = "/" + string([]byte{0xff})
			case "large_note":
				note.Path = "/" + strings.Repeat("x", 4096)
			case "wrong_link":
				note.LinkPath = "/private/other/notes.md"
			case "self_link":
				note.Path = note.LinkPath
			case "empty_key":
				note.LinkingKey = ""
			case "key_whitespace":
				note.LinkingKey = " fixture:original"
			case "key_control":
				note.LinkingKey = "private\nkey"
			case "key_utf8":
				note.LinkingKey = string([]byte{0xff})
			case "large_key":
				note.LinkingKey = strings.Repeat("x", 4097)
			case "empty_title":
				note.Title = " "
			case "title_control":
				note.Title = "private\ntitle"
			case "title_utf8":
				note.Title = string([]byte{0xff})
			case "large_title":
				note.Title = strings.Repeat("x", 4097)
			case "retain_title":
				note.Effect = AgentStartNoteRetain
			case "attach_title":
				note.Effect = AgentStartNoteAttach
			default:
				note = AgentStartNote{Effect: AgentStartNoteNone}
				switch kind {
				case "none_path":
					note.Path = "/private/note"
				case "none_link":
					note.LinkPath = anchor + "/notes.md"
				case "none_key":
					note.LinkingKey = "private:key"
				case "none_title":
					note.Title = "private title"
				}
			}
			p, err := NewAgentStartNotePreview(anchor, note)
			if err == nil || p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local", Path: anchor}) || strings.Contains(err.Error(), "private") {
				t.Fatal("unsafe note accepted or leaked")
			}
		})
	}
}
