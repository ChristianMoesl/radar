package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
)

func TestDiagnosticAgentStartPrivateOriginalSharedDirectoryApproval(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial", true: "denied"}[deny], func(t *testing.T) {
			s, groups, _, w, q, file, _ := startAdapterFixture(t, "origin")
			configureStartAdapterSandbox(t, s, groups, w, file)
			w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
			path := filepath.Join("/private/exchange", workspacegroup.SharedDirectoryParent, workspacegroup.ID(w.binding.Path))
			original, err := integration.NewAgentStartSharedDirectoryPreview(w.binding.Path, path)
			if err != nil {
				t.Fatal(err)
			}
			w.sharedDirectory = original
			v := mustStartPreview(t, s, q)
			if v.sharedDirectory != original || w.effects != 0 {
				t.Fatal("missing/effectful capture")
			}
			w.sharedDirectory = integration.AgentStartSharedDirectoryPreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				entry, ok := shown.sharedDirectory.Directory()
				if shown != v || shown.sharedDirectory != original || !ok || entry.Path != path || entry.Parent != filepath.Dir(path) || entry.Mode != 0o700 || entry.Effect != integration.AgentStartSharedDirectoryEnsurePrivate || w.effects != 0 {
					t.Fatal("approval lost original shared policy")
				}
				entry.Path, entry.Mode = "/private/mutation", 0o777
				shown.sharedDirectory = integration.AgentStartSharedDirectoryPreview{}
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
			} else if err != nil || !got.dispatched || got.sharedDirectory != original || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || w.effects != 1 {
				t.Fatal("partial result overclaimed shared creation", err)
			}
			entry, _ := v.sharedDirectory.Directory()
			if entry.Path != path || entry.Mode != 0o700 {
				t.Fatal("approval mutated original")
			}
			before := w.effects
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
				t.Fatal("snapshot restored admission")
			}
			for _, value := range []any{v, original} {
				raw, _ := json.Marshal(value)
				if string(raw) != "{}" {
					t.Fatal("private shared policy serialized")
				}
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateInvalidSharedDirectoryPreservesPriorPlan(t *testing.T) {
	for _, kind := range []string{"missing", "wrong_anchor", "local_effect", "underreported_combined_bytes", "oversized_bytes"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, provider, w, q, file, _ := startAdapterFixture(t, "origin")
			if kind != "local_effect" {
				configureStartAdapterSandbox(t, s, groups, w, file)
				w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
			}
			v := mustStartPreview(t, s, q)
			anchor := w.binding.Path
			if kind == "wrong_anchor" {
				anchor = "/private/other"
			}
			bad, err := integration.NewAgentStartSharedDirectoryPreview(anchor, filepath.Join("/private/exchange", workspacegroup.SharedDirectoryParent, workspacegroup.ID(anchor)))
			if err != nil {
				t.Fatal(err)
			}
			if kind == "missing" {
				bad = integration.AgentStartSharedDirectoryPreview{}
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_combined_bytes" {
					bytes = bad.RetainedBytes() + w.note.RetainedBytes() - 1
				}
				if kind == "oversized_bytes" {
					bytes = maxCleanupPlanBytes + 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.SharedDirectory = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("invalid shared evidence replaced valid admission", err)
			}
		})
	}
}
