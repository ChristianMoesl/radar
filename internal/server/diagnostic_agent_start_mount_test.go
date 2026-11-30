package server

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalMountDisclosureAndApproval(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial_native", true: "denied"}[deny], func(t *testing.T) {
			s, groups, _, w, q, file, _ := startAdapterFixture(t, "origin")
			configureStartAdapterSandbox(t, s, groups, w, file)
			w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRecreate}
			source := []integration.AgentStartMount{{Path: w.binding.Path}, {Path: "/fixture/shared-read-only", ReadOnly: true}}
			mounts, err := integration.NewAgentStartMountPreview(source)
			if err != nil {
				t.Fatal(err)
			}
			w.mounts = mounts
			v := mustStartPreview(t, s, q)
			if v.mounts != mounts || w.effects != 0 {
				t.Fatal("missing/effectful exact mount capture")
			}
			source[1].ReadOnly = false
			w.mounts = integration.AgentStartMountPreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				if shown != v || shown.mounts != mounts || shown.mounts.Count() != 2 || w.effects != 0 {
					t.Fatal("approval did not receive original exact mount snapshot")
				}
				m, ok := shown.mounts.Mount(1)
				if !ok || m.Path != "/fixture/shared-read-only" || !m.ReadOnly {
					t.Fatal("lost exact target/access")
				}
				m.ReadOnly = false
				shown.mounts = integration.AgentStartMountPreview{}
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
					t.Fatal("denial caused effects")
				}
			} else if err != nil || !got.dispatched || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || got.mounts != mounts || w.effects != 1 {
				t.Fatal("partial result refreshed/overclaimed mounts", got, err)
			}
			if m, ok := v.mounts.Mount(1); !ok || !m.ReadOnly {
				t.Fatal("approval copy mutated original")
			}
			before := w.effects
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
				t.Fatal("mount snapshot restored admission")
			}
			for _, private := range []any{v, mounts} {
				raw, _ := json.Marshal(private)
				if string(raw) != "{}" {
					t.Fatal("private mounts serialized", string(raw))
				}
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateRejectsWrongMountDisclosure(t *testing.T) {
	for _, kind := range []string{"missing", "different_primary", "readonly_primary", "underreported_bytes"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, provider, w, q, file, _ := startAdapterFixture(t, "origin")
			configureStartAdapterSandbox(t, s, groups, w, file)
			w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
			v := mustStartPreview(t, s, q)
			mounts := []integration.AgentStartMount{{Path: w.binding.Path}}
			switch kind {
			case "missing":
				mounts = nil
			case "different_primary":
				mounts[0].Path = "/other"
			case "readonly_primary":
				mounts[0].ReadOnly = true
			}
			bad, err := integration.NewAgentStartMountPreview(mounts)
			if err != nil {
				t.Fatal(err)
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_bytes" {
					bytes = 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.Mounts = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("invalid mounts superseded existing admission", err)
			}
		})
	}
}
