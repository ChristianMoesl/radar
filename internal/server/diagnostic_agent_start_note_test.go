package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalNoteApproval(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial", true: "denied"}[deny], func(t *testing.T) {
			s, _, _, w, q, _, _ := startAdapterFixture(t, "origin")
			original, err := integration.NewAgentStartNotePreview(w.binding.Path, integration.AgentStartNote{Effect: integration.AgentStartNoteCreateAttach, Path: "/private/note.md", LinkPath: filepath.Join(w.binding.Path, "notes.md"), LinkingKey: "fixture:note:original", Title: "Original"})
			if err != nil {
				t.Fatal(err)
			}
			w.note = original
			v := mustStartPreview(t, s, q)
			if v.note != original || w.effects != 0 {
				t.Fatal("missing/effectful capture")
			}
			w.note = integration.AgentStartNotePreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				entry, ok := shown.note.Note()
				if shown != v || shown.note != original || !ok || entry.Title != "Original" || entry.LinkingKey != "fixture:note:original" || w.effects != 0 {
					t.Fatal("approval lost original note policy")
				}
				entry.Title = "private mutation"
				shown.note = integration.AgentStartNotePreview{}
				if deny {
					return errors.New("private denial")
				}
				return nil
			})
			if approvals != 1 {
				t.Fatal("approval not exactly once")
			}
			if deny {
				if err == nil || w.effects != 0 {
					t.Fatal("denial executed")
				}
			} else if err != nil || !got.dispatched || got.note != original || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || w.effects != 1 {
				t.Fatal("partial result overclaimed note", err)
			}
			entry, _ := v.note.Note()
			if entry.Title != "Original" {
				t.Fatal("approval mutated original")
			}
			before := w.effects
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
				t.Fatal("snapshot restored admission")
			}
			for _, value := range []any{v, original} {
				raw, _ := json.Marshal(value)
				if string(raw) != "{}" {
					t.Fatal("private note policy serialized")
				}
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateInvalidNotePreservesPriorPlan(t *testing.T) {
	for _, kind := range []string{"missing", "wrong_anchor", "underreported_combined_bytes", "oversized_bytes"} {
		t.Run(kind, func(t *testing.T) {
			s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			anchor := w.binding.Path
			if kind == "wrong_anchor" {
				anchor = "/private/other"
			}
			bad, err := integration.NewAgentStartNotePreview(anchor, integration.AgentStartNote{Effect: integration.AgentStartNoteAttach, Path: "/private/note.md", LinkPath: filepath.Join(anchor, "notes.md"), LinkingKey: "fixture:original"})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "missing" {
				bad = integration.AgentStartNotePreview{}
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_combined_bytes" {
					bytes = bad.RetainedBytes() + w.worktrees.RetainedBytes() - 1
				}
				if kind == "oversized_bytes" {
					bytes = maxCleanupPlanBytes + 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.Note = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("invalid note evidence replaced valid admission", err)
			}
		})
	}
}
