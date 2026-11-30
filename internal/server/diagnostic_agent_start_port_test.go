package server

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalPortDisclosureAndApproval(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial_native", true: "denied"}[deny], func(t *testing.T) {
			s, groups, _, w, q, file, _ := startAdapterFixture(t, "origin")
			configureStartAdapterSandbox(t, s, groups, w, file)
			w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRecreate}
			source := []integration.AgentStartPort{{HostPort: 3000, SandboxPort: 8080}, {HostPort: 9000, SandboxPort: 9001}}
			ports, err := integration.NewAgentStartPortPreview(source, []integration.AgentStartPortChange{{HostPort: 3000, SandboxPort: 8080, Protocol: "tcp6"}, {Publish: true, HostPort: 3000, SandboxPort: 8080, Protocol: "tcp4"}})
			if err != nil {
				t.Fatal(err)
			}
			w.ports = ports
			v := mustStartPreview(t, s, q)
			if v.desiredPorts != ports || w.effects != 0 {
				t.Fatal("missing/effectful exact port-policy capture")
			}
			source[1].HostPort = 1
			w.ports = integration.AgentStartPortPreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				if shown != v || shown.desiredPorts != ports || shown.desiredPorts.Count() != 2 || shown.desiredPorts.ChangeCount() != 2 || w.effects != 0 {
					t.Fatal("approval did not receive original exact desired port-policy snapshot")
				}
				change, ok := shown.desiredPorts.Change(0)
				if !ok || change.Protocol != "tcp6" || change.Publish {
					t.Fatal("approval lost unpublication target")
				}
				change.Protocol = "private"
				m, ok := shown.desiredPorts.Port(1)
				if !ok || m.HostPort != 9000 || m.SandboxPort != 9001 {
					t.Fatal("lost exact desired port pair")
				}
				m.HostPort = 1
				shown.desiredPorts = integration.AgentStartPortPreview{}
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
			} else if err != nil || !got.dispatched || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || got.desiredPorts != ports || w.effects != 1 {
				t.Fatal("partial result refreshed/overclaimed ports", got, err)
			}
			if m, ok := v.desiredPorts.Port(1); !ok || m.HostPort != 9000 {
				t.Fatal("approval copy mutated original")
			}
			before := w.effects
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
				t.Fatal("desired port-policy snapshot restored admission")
			}
			for _, private := range []any{v, ports} {
				raw, _ := json.Marshal(private)
				if string(raw) != "{}" {
					t.Fatal("private ports serialized", string(raw))
				}
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateRejectsWrongPortDisclosure(t *testing.T) {
	for _, kind := range []string{"missing", "local_with_ports", "underreported_bytes"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, provider, w, q, file, _ := startAdapterFixture(t, "origin")
			if kind != "local_with_ports" {
				configureStartAdapterSandbox(t, s, groups, w, file)
				w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
			}
			v := mustStartPreview(t, s, q)
			ports := []integration.AgentStartPort{{HostPort: 3000, SandboxPort: 8080}}
			bad, err := integration.NewAgentStartPortPreview(ports, nil)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "missing" {
				bad = integration.AgentStartPortPreview{}
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_bytes" {
					bytes = native.Preview().Mounts.RetainedBytes() + bad.RetainedBytes() - 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.DesiredPorts = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("invalid ports superseded existing admission", err)
			}
		})
	}
}
