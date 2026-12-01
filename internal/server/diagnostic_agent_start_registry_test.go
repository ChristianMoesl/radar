package server

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func startAdapterRegistryFixture(t *testing.T, b protocol.AgentWorkspaceBinding) integration.AgentStartRegistryPreview {
	t.Helper()
	raw, _ := json.Marshal(struct{ ID, Path string }{b.ID, b.Path})
	record := string(raw)
	p, err := integration.NewAgentStartRegistryPreview(b.Path, integration.AgentStartRegistryTarget{Path: "/private/registry/.radar-workspaces.json", WorkspaceID: b.ID, Record: record}, []integration.AgentStartRegistryWrite{{Phase: integration.AgentStartRegistryBeforeRuntime, Record: record}, {Phase: integration.AgentStartRegistryAfterSetup, Record: record}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestDiagnosticAgentStartPrivateOriginalRegistryApproval(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial", true: "denied"}[deny], func(t *testing.T) {
			s, _, _, w, q, _, _ := startAdapterFixture(t, "origin")
			original := w.registry
			v := mustStartPreview(t, s, q)
			if v.registry != original || w.effects != 0 {
				t.Fatal("missing/effectful capture")
			}
			w.registry = integration.AgentStartRegistryPreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				target, known := shown.registry.Target()
				step, ok := shown.registry.Write(1)
				if shown != v || shown.registry != original || !known || !ok || target.WorkspaceID != w.binding.ID || step.Phase != integration.AgentStartRegistryAfterSetup || step.Record != target.Record || w.effects != 0 {
					t.Fatal("approval lost original complete records")
				}
				target.Record, step.Record = "private-mutated", "private-mutated"
				shown.registry = integration.AgentStartRegistryPreview{}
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
			} else if err != nil || !got.dispatched || got.registry != original || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || w.effects != 1 {
				t.Fatal("partial result overclaimed registry persistence", err)
			}
			target, _ := v.registry.Target()
			step, _ := v.registry.Write(1)
			if target.Record == "private-mutated" || step.Record == "private-mutated" {
				t.Fatal("approval mutated original")
			}
			before := w.effects
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
				t.Fatal("snapshot restored admission")
			}
			for _, value := range []any{v, original} {
				raw, _ := json.Marshal(value)
				if string(raw) != "{}" {
					t.Fatal("private registry payload serialized")
				}
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateInvalidRegistryPreservesPriorPlan(t *testing.T) {
	for _, kind := range []string{"missing", "wrong_binding", "underreported_combined_bytes", "oversized_bytes"} {
		t.Run(kind, func(t *testing.T) {
			s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			bad := w.registry
			if kind == "missing" {
				bad = integration.AgentStartRegistryPreview{}
			}
			if kind == "wrong_binding" {
				b := w.binding
				b.ID = "other"
				bad = startAdapterRegistryFixture(t, b)
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				size := native.RetainedBytes()
				if kind == "underreported_combined_bytes" {
					size = bad.RetainedBytes() + w.note.RetainedBytes() - 1
				}
				if kind == "oversized_bytes" {
					size = maxCleanupPlanBytes + 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: size, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.Registry = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("invalid registry evidence replaced valid plan", err)
			}
		})
	}
}
