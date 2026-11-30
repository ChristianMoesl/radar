package agentservice

import (
	"context"
	"path/filepath"
	"testing"

	"radar/internal/integration"
)

func TestNativeStartPlanMountPreviewOriginalImmutableSnapshot(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture-sandbox"
	dir, _ := instanceDir(reg.ID)
	if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
		t.Fatal(err)
	}
	w.binding, w.plan.binding = reg.Workspace, reg.Workspace
	w.plan.sandbox = integration.AgentStartSandboxPreview{Name: reg.Workspace.Sandbox, Effect: integration.AgentStartSandboxRecreate}
	w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
	original := []integration.AgentStartMount{{Path: reg.Workspace.Path}, {Path: "/fixture/read-only", ReadOnly: true}}
	view, err := integration.NewAgentStartMountPreview(original)
	if err != nil {
		t.Fatal(err)
	}
	w.plan.mounts = view
	guards := 0
	p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
	if err != nil || p.Preview().Mounts != view || w.plan.mountReads.Load() != 1 {
		t.Fatal("missing original mount snapshot", err)
	}
	original[1].ReadOnly = false
	w.plan.mounts = integration.AgentStartMountPreview{}
	shown := p.Preview()
	shown.Mounts = integration.AgentStartMountPreview{}
	value, _ := view.Mount(1)
	value.ReadOnly = false
	if got, ok := p.Preview().Mounts.Mount(1); !ok || !got.ReadOnly || w.plan.mountReads.Load() != 1 {
		t.Fatal("mutable/refreshed mount disclosure")
	}
	_ = p.Execute(context.Background())
	if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().Mounts != view || w.plan.mountReads.Load() != 1 {
		t.Fatal("refusal changed disclosure/executed")
	}
}
func TestNativeStartPlanMountPreviewRefusesWrongEvidence(t *testing.T) {
	for _, kind := range []string{"missing_sandbox_mounts", "different_primary", "readonly_primary", "local_with_mounts", "underreported_bytes", "registration_during_read"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			if kind != "local_with_mounts" && kind != "registration_during_read" {
				reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture-sandbox"
				dir, _ := instanceDir(reg.ID)
				if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
					t.Fatal(err)
				}
				w.binding, w.plan.binding = reg.Workspace, reg.Workspace
				w.plan.sandbox = integration.AgentStartSandboxPreview{Name: reg.Workspace.Sandbox, Effect: integration.AgentStartSandboxRetain}
				w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
			}
			mounts := []integration.AgentStartMount{{Path: reg.Workspace.Path}}
			switch kind {
			case "missing_sandbox_mounts":
				mounts = nil
			case "different_primary":
				mounts[0].Path = "/other"
			case "readonly_primary":
				mounts[0].ReadOnly = true
			case "underreported_bytes":
				w.plan.size = 1
			case "registration_during_read":
				mounts = nil
				w.plan.onMount = func() {
					changed := reg
					changed.Entrypoint = "private-change"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			}
			preview, err := integration.NewAgentStartMountPreview(mounts)
			if err != nil {
				t.Fatal(err)
			}
			w.plan.mounts = preview
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, allowStartGuard)
			requireStartRefusal(t, err)
			if p.capture != nil || w.plan.calls.Load() != 0 || w.plan.mountReads.Load() != 1 {
				t.Fatal("invalid mount evidence accepted or reread")
			}
		})
	}
}
