package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentWorkspaceStartPortPreviewOriginalDesiredPolicy(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	plan := p.capture.native.plan
	plan.group.Sandbox.Ports = []workspacegroup.SandboxPort{{HostPort: 3000, SandboxPort: 8080}, {HostPort: 9000, SandboxPort: 9001}}
	plan.Changes = []WorkspaceChange{{Action: "remove", Resource: "sandbox_port", HostPort: 1, SandboxPort: 2}}
	view, err := workspaceStartPortPreview(plan)
	if err != nil || !view.ValidFor(*req.Expected) || view.Count() != 2 {
		t.Fatal("lost original desired policy", err)
	}
	plan.group.Sandbox.Ports[0].SandboxPort = 99
	got, ok := view.Port(0)
	if !ok || got != (integration.AgentStartPort{HostPort: 3000, SandboxPort: 8080}) {
		t.Fatal("mutable/summary-derived policy")
	}
	for _, ports := range [][]workspacegroup.SandboxPort{{{HostPort: 1, SandboxPort: 0}}, {{HostPort: 1, SandboxPort: 2}, {HostPort: 1, SandboxPort: 3}}, {{HostPort: 2, SandboxPort: 1}, {HostPort: 1, SandboxPort: 1}}, make([]workspacegroup.SandboxPort, 4097)} {
		plan.group.Sandbox.Ports = ports
		if _, err := workspaceStartPortPreview(plan); err == nil {
			t.Fatal("unsafe native policy admitted")
		}
	}
	for _, ports := range [][]workspacegroup.SandboxPort{nil, {}} {
		plan.group.Sandbox.Ports = ports
		empty, err := workspaceStartPortPreview(plan)
		if err != nil || !empty.ValidFor(*req.Expected) || empty.Count() != 0 {
			t.Fatal("known empty lost")
		}
	}
}
func TestAgentWorkspaceStartPortPreviewCaptureNoRefresh(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	before := workspaceStartEffects(r)
	p := mustWorkspaceStartPlan(t, options, req, r)
	view := p.PortPreview()
	if !view.ValidFor(*req.Expected) || p.RetainedBytes() < view.RetainedBytes()+p.MountPreview().RetainedBytes()+64*1024 {
		t.Fatal("policy missing/underbudgeted")
	}
	assertWorkspaceStartNoEffects(t, r, before)
	calls := len(r.calls)
	raw, _ := json.Marshal(view)
	if string(raw) != "{}" || len(r.calls) != calls {
		t.Fatal("effectful/private inspection")
	}
	// A changed original options input must refuse, never recapture ports or renew admission.
	options.AdditionalSandboxMounts = []string{t.TempDir()}
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
		t.Fatal("changed options executed")
		return nil
	})
	assertWorkspaceStartNoEffects(t, r, before)
	calls = len(r.calls)
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { return nil })
	if p.PortPreview() != view || len(r.calls) != calls {
		t.Fatal("refusal refreshed policy/restored execution")
	}
}
func TestAgentWorkspaceStartPortPreviewLocalNoProviderIO(t *testing.T) {
	options, req, r := agentWorkspaceFixture(t)
	options.Sandbox = false
	binding, _, err := prepareAgentWorkspace(context.Background(), r, options, req, true)
	if err != nil {
		t.Fatal(err)
	}
	req.Expected, req.Path = &binding, binding.Path
	calls := len(r.calls)
	p := mustWorkspaceStartPlan(t, &options, req, r)
	if p.PortPreview().Count() != 0 || !p.PortPreview().ValidFor(binding) || len(r.calls) != calls {
		t.Fatal("local capture observed sandbox")
	}
}

func TestAgentWorkspaceStartPortPreviewNativePublicationAndDrift(t *testing.T) {
	for _, kind := range []string{"retain", "recreate", "changed_policy", "partial_port_failure"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r := workspaceStartPlanFixture(t)
			registry, err := workspacegroup.Load(options.WorkspaceRoot)
			if err != nil {
				t.Fatal(err)
			}
			desired := []workspacegroup.SandboxPort{{HostPort: 3000, SandboxPort: 8080}, {HostPort: 9000, SandboxPort: 9001}}
			for i := range registry.Workspaces {
				if registry.Workspaces[i].ID == req.Expected.ID {
					registry.Workspaces[i].Sandbox.Ports = desired
				}
			}
			if err := workspacegroup.Save(options.WorkspaceRoot, registry); err != nil {
				t.Fatal(err)
			}
			if kind == "recreate" {
				delete(r.live, req.Expected.Sandbox)
			}
			p := mustWorkspaceStartPlan(t, options, req, r)
			view := p.PortPreview()
			if view.Count() != 2 || !view.ValidFor(*req.Expected) {
				t.Fatal("original native desired policy missing")
			}
			if kind == "changed_policy" {
				// Registry Save normalizes/detaches slices; mutate a fresh persisted
				// registry, not the no-longer-owned original input backing slice.
				if err := workspacegroup.Update(options.WorkspaceRoot, func(current *workspacegroup.Registry) error {
					for i := range current.Workspaces {
						if current.Workspaces[i].ID == req.Expected.ID {
							current.Workspaces[i].Sandbox.Ports[0].SandboxPort = 8081
						}
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				current, err := workspacegroup.Load(options.WorkspaceRoot)
				if err != nil {
					t.Fatal(err)
				}
				changed := false
				for _, w := range current.Workspaces {
					if w.ID == req.Expected.ID {
						changed = w.Sandbox.Ports[0].SandboxPort == 8081
					}
				}
				if !changed {
					t.Fatal("fixture did not persist port policy drift")
				}
			}
			if kind == "partial_port_failure" {
				r.failPorts = req.Expected.Sandbox
			}
			calls := len(r.calls)
			completed := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if kind == "changed_policy" || kind == "partial_port_failure" {
				if err == nil || completed != 0 || binding != (protocol.AgentWorkspaceBinding{}) {
					t.Fatal("changed/partial policy completed")
				}
			} else if err != nil || completed != 1 || binding != *req.Expected {
				t.Fatal("native original policy failed", err)
			}
			publishes := 0
			for _, call := range r.calls[calls:] {
				if call.name == "sbx" && len(call.args) == 4 && call.args[0] == "ports" && call.args[2] == "--publish" {
					port, ok := view.Port(publishes)
					if !ok || call.args[3] != fmt.Sprintf("%d:%d/tcp4", port.HostPort, port.SandboxPort) {
						t.Fatal("publication differed from original desired policy")
					}
					publishes++
				}
			}
			want := 2
			if kind == "changed_policy" {
				want = 0
			}
			if kind == "partial_port_failure" {
				want = 1
			}
			if publishes != want {
				t.Fatal("unexpected native port effects", publishes, want)
			}
			if p.PortPreview() != view {
				t.Fatal("native result refreshed evidence")
			}
			calls = len(r.calls)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { return nil })
			if len(r.calls) != calls || p.PortPreview() != view {
				t.Fatal("replay restored port authority")
			}
		})
	}
}
