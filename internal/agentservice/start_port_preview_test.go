package agentservice

import (
	"context"
	"path/filepath"
	"testing"

	"radar/internal/integration"
)

func TestNativeStartPlanPortPreviewOriginalSnapshot(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture-sandbox"
	dir, _ := instanceDir(reg.ID)
	if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
		t.Fatal(err)
	}
	w.binding, w.plan.binding = reg.Workspace, reg.Workspace
	w.plan.sandbox = integration.AgentStartSandboxPreview{Name: reg.Workspace.Sandbox, Effect: integration.AgentStartSandboxRecreate}
	w.plan.mounts, _ = integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: reg.Workspace.Path}})
	input := []integration.AgentStartPort{{HostPort: 3000, SandboxPort: 8080}}
	view, _ := integration.NewAgentStartPortPreview(input, []integration.AgentStartPortChange{{HostPort: 3000, SandboxPort: 8080, Protocol: "tcp6"}, {Publish: true, HostPort: 3000, SandboxPort: 8080, Protocol: "tcp4"}})
	w.plan.ports = view
	guards := 0
	p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
	if err != nil || p.Preview().DesiredPorts != view || p.Preview().DesiredPorts.ChangeCount() != 2 || w.plan.portReads.Load() != 1 {
		t.Fatal("original policy missing", err)
	}
	input[0].HostPort = 1
	w.plan.ports = integration.AgentStartPortPreview{}
	shown := p.Preview()
	shown.DesiredPorts = integration.AgentStartPortPreview{}
	_ = p.Execute(context.Background())
	if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().DesiredPorts != view || p.Preview().DesiredPorts.ChangeCount() != 2 || w.plan.portReads.Load() != 1 {
		t.Fatal("refusal executed/refreshed policy")
	}
	got, _ := p.Preview().DesiredPorts.Port(0)
	change, ok := p.Preview().DesiredPorts.Change(0)
	if !ok || change.Protocol != "tcp6" || change.Publish {
		t.Fatal("changed original command selector")
	}
	if got.HostPort != 3000 {
		t.Fatal("input mutated evidence")
	}
}
func TestNativeStartPlanPortPreviewRefusesInvalidEvidence(t *testing.T) {
	for _, kind := range []string{"missing_sandbox", "local_with_ports", "underreported_bytes", "registration_during_read"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			if kind == "missing_sandbox" || kind == "underreported_bytes" {
				reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture"
				dir, _ := instanceDir(reg.ID)
				if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
					t.Fatal(err)
				}
				w.binding, w.plan.binding = reg.Workspace, reg.Workspace
				w.plan.sandbox = integration.AgentStartSandboxPreview{Name: "fixture", Effect: integration.AgentStartSandboxRetain}
				w.plan.mounts, _ = integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: reg.Workspace.Path}})
			}
			if kind == "local_with_ports" {
				w.plan.ports, _ = integration.NewAgentStartPortPreview([]integration.AgentStartPort{{HostPort: 3000, SandboxPort: 8080}}, nil)
			}
			if kind == "underreported_bytes" {
				w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
				w.plan.size = w.plan.mounts.RetainedBytes() + w.plan.ports.RetainedBytes() - 1
			}
			if kind == "registration_during_read" {
				w.plan.onPort = func() {
					changed := reg
					changed.Entrypoint = "private-change"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			}
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, allowStartGuard)
			requireStartRefusal(t, err)
			if p.capture != nil || w.plan.calls.Load() != 0 || w.plan.portReads.Load() != 1 {
				t.Fatal("invalid policy accepted/refreshed")
			}
		})
	}
}
