package agentservice

import (
	"context"
	"path/filepath"
	"testing"

	"radar/internal/integration"
)

func TestNativeStartPlanNoteOriginalSnapshotAndAdmission(t *testing.T) {
	for _, kind := range []string{"original", "missing", "wrong_anchor", "changed_during_read", "underreported_combined_bytes"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			anchor := reg.Workspace.Path
			if kind == "wrong_anchor" {
				anchor = "/private/other"
			}
			original, err := integration.NewAgentStartNotePreview(anchor, integration.AgentStartNote{Effect: integration.AgentStartNoteCreateAttach, Path: "/private/note.md", LinkPath: filepath.Join(anchor, "notes.md"), LinkingKey: "fixture:note:original", Title: "Original"})
			if err != nil {
				t.Fatal(err)
			}
			w.plan.note = original
			if kind == "missing" {
				w.plan.note = integration.AgentStartNotePreview{}
			}
			if kind == "changed_during_read" {
				w.plan.onNote = func() {
					changed := reg
					changed.Entrypoint = "private-changed"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "underreported_combined_bytes" {
				w.plan.size = w.plan.worktrees.RetainedBytes() + original.RetainedBytes() - 1
			}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind != "original" {
				requireStartRefusal(t, err)
				if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 {
					t.Fatal("invalid note evidence admitted")
				}
				return
			}
			if err != nil || p.Preview().Note != original || w.plan.noteReads.Load() != 1 {
				t.Fatal("original note snapshot missing", err)
			}
			w.plan.note = integration.AgentStartNotePreview{}
			entry, _ := p.Preview().Note.Note()
			entry.Title = "private mutation"
			_ = p.Execute(context.Background())
			got, _ := p.Preview().Note.Note()
			if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().Note != original || w.plan.noteReads.Load() != 1 || got.Title != "Original" {
				t.Fatal("denial refreshed/mutated/executed note")
			}
		})
	}
}
