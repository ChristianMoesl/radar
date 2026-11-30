package server

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalReadinessApproval(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial", true: "denied"}[deny], func(t *testing.T) {
			s, groups, _, w, q, file, _ := startAdapterFixture(t, "origin")
			configureStartAdapterSandbox(t, s, groups, w, file)
			w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
			argv := []string{"private-ready", "", " spaced argument ", "repeat", "repeat"}
			original, err := integration.NewAgentStartReadinessPreview(w.binding.Sandbox, w.binding.Path, argv, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			w.readiness = original
			v := mustStartPreview(t, s, q)
			if v.readiness != original || w.effects != 0 {
				t.Fatal("missing/effectful readiness preview")
			}
			argv[0], w.readiness = "private replacement", integration.AgentStartReadinessPreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				if shown != v || shown.readiness != original || w.effects != 0 {
					t.Fatal("approval lost original readiness")
				}
				if arg, ok := shown.readiness.Arg(0); !ok || arg != "private-ready" {
					t.Fatal("approval lost exact original argv")
				}
				shown.readiness.Sandbox = "other"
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
			} else if err != nil || !got.dispatched || got.readiness != original || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || w.effects != 1 {
				t.Fatal("partial native result overclaimed readiness", err)
			}
			before := w.effects
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
				t.Fatal("readiness restored admission")
			}
			raw, _ := json.Marshal(v)
			if string(raw) != "{}" {
				t.Fatal("private approval view serialized")
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateInvalidReadinessPreservesPriorPlan(t *testing.T) {
	for _, kind := range []string{"missing", "wrong_path", "wrong_target", "tampered_timeout", "underreported_bytes", "oversized_bytes", "local_with_command"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, provider, w, q, file, _ := startAdapterFixture(t, "origin")
			if kind != "local_with_command" {
				configureStartAdapterSandbox(t, s, groups, w, file)
				w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
			}
			v := mustStartPreview(t, s, q)
			name, path := "fixture", w.binding.Path
			if w.binding.Sandbox != "" {
				name = w.binding.Sandbox
			}
			if kind == "wrong_path" {
				path = "/private/other"
			}
			if kind == "wrong_target" {
				name = "other"
			}
			bad, err := integration.NewAgentStartReadinessPreview(name, path, []string{"private-ready"}, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "missing" {
				bad = integration.AgentStartReadinessPreview{}
			}
			if kind == "tampered_timeout" {
				bad.Timeout--
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_bytes" {
					bytes = bad.RetainedBytes() - 1
				}
				if kind == "oversized_bytes" {
					bytes = maxCleanupPlanBytes + 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.Readiness = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("invalid readiness replaced prior valid plan", err)
			}
		})
	}
}
