package workspace

import (
	"path/filepath"

	"radar/internal/integration"
)

// Project only original private native plan/request facts. Retained preparation
// does not call ensureNoteLink for already registered notes, even if a link is
// missing. Do not imply repair, content attestation or complete registry effects.
func workspaceStartNotePreview(plan ReconcileWorkspacePlan) integration.AgentStartNotePreview {
	note := integration.AgentStartNote{Effect: integration.AgentStartNoteNone}
	if plan.group.NotePath != "" {
		note = integration.AgentStartNote{Effect: integration.AgentStartNoteRetain, Path: plan.group.NotePath, LinkPath: filepath.Join(plan.group.Path, "notes.md"), LinkingKey: plan.group.NoteKey()}
		if plan.noteAdded {
			if plan.Note == nil || plan.Note.Path != note.Path || plan.Note.LinkingKey != note.LinkingKey {
				return integration.AgentStartNotePreview{}
			}
			note.Effect = integration.AgentStartNoteAttach
			if plan.Note.Create {
				note.Effect, note.Title = integration.AgentStartNoteCreateAttach, plan.Note.Title
			}
		}
	} else if plan.noteAdded {
		return integration.AgentStartNotePreview{}
	}
	p, err := integration.NewAgentStartNotePreview(plan.group.Path, note)
	if err != nil {
		return integration.AgentStartNotePreview{}
	}
	return p
}
