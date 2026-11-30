package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalWorktreeApproval(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial", true: "denied"}[deny], func(t *testing.T) {
			s, _, _, w, q, _, _ := startAdapterFixture(t, "origin")
			original, err := integration.NewAgentStartWorktreePreview(w.binding.Path, []integration.AgentStartWorktree{{Repository: "/private/repo", Path: filepath.Join(w.binding.Path, "member"), BranchMode: integration.WorkspaceBranchNew, Branch: "fixture", Base: "HEAD", CopyFiles: []string{"private-file"}}})
			if err != nil {
				t.Fatal(err)
			}
			w.worktrees = original
			v := mustStartPreview(t, s, q)
			if v.worktrees != original || w.effects != 0 {
				t.Fatal("missing/effectful capture")
			}
			w.worktrees = integration.AgentStartWorktreePreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				entry, ok := shown.worktrees.Worktree(0)
				if shown != v || shown.worktrees != original || !ok || entry.Branch != "fixture" || entry.CopyFiles[0] != "private-file" || w.effects != 0 {
					t.Fatal("approval lost original worktree request")
				}
				entry.CopyFiles[0] = "private mutation"
				shown.worktrees = integration.AgentStartWorktreePreview{}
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
			} else if err != nil || !got.dispatched || got.worktrees != original || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || w.effects != 1 {
				t.Fatal("partial result overclaimed worktrees", err)
			}
			entry, _ := v.worktrees.Worktree(0)
			if entry.CopyFiles[0] != "private-file" {
				t.Fatal("approval mutated original")
			}
			before := w.effects
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
				t.Fatal("snapshot restored admission")
			}
			for _, value := range []any{v, original} {
				raw, _ := json.Marshal(value)
				if string(raw) != "{}" {
					t.Fatal("private worktrees serialized")
				}
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateInvalidWorktreePreservesPriorPlan(t *testing.T) {
	for _, kind := range []string{"missing", "wrong_anchor", "underreported_combined_bytes", "oversized_bytes"} {
		t.Run(kind, func(t *testing.T) {
			s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			anchor := w.binding.Path
			if kind == "wrong_anchor" {
				anchor = "/private/other"
			}
			bad, err := integration.NewAgentStartWorktreePreview(anchor, []integration.AgentStartWorktree{{Repository: "/private/repo", Path: filepath.Join(anchor, "member"), BranchMode: integration.WorkspaceBranchNew, Branch: "fixture", Base: "HEAD"}})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "missing" {
				bad = integration.AgentStartWorktreePreview{}
			}
			setup, err := integration.NewAgentStartSetupPreview(integration.AgentStartSetupHost, []integration.AgentStartSetupCommand{{Repository: "/private/repo", Path: w.binding.Path, Command: "printf fixture"}})
			if err != nil {
				t.Fatal(err)
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_combined_bytes" {
					bytes = setup.RetainedBytes() + bad.RetainedBytes() - 1
				}
				if kind == "oversized_bytes" {
					bytes = maxCleanupPlanBytes + 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview {
					p.Worktrees = bad
					p.Setup = setup
					return p
				}}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("invalid worktree evidence replaced valid admission", err)
			}
		})
	}
}
