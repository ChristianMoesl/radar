package agentservice

import (
	"context"
	"path/filepath"
	"radar/internal/integration"
	"testing"
)

func TestNativeStartPlanSandboxPreviewOriginalSnapshotAndRefusal(t *testing.T) {
	for _, effect := range []integration.AgentStartSandboxEffect{integration.AgentStartSandboxNone, integration.AgentStartSandboxRetain, integration.AgentStartSandboxResume, integration.AgentStartSandboxCreate, integration.AgentStartSandboxRecreate, "", "private-command"} {
		t.Run(string(effect), func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			if effect != integration.AgentStartSandboxNone {
				reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture-sandbox"
				dir, _ := instanceDir(reg.ID)
				if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
					t.Fatal(err)
				}
				w.binding, w.plan.binding = reg.Workspace, reg.Workspace
				mounts, mountErr := integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: reg.Workspace.Path}})
				if mountErr != nil {
					t.Fatal(mountErr)
				}
				w.plan.mounts = mounts
				w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
			}
			w.plan.sandbox = integration.AgentStartSandboxPreview{Effect: effect, Name: reg.Workspace.Sandbox}
			want := w.plan.sandbox
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if !want.ValidFor(reg.Workspace) {
				requireStartRefusal(t, err)
				if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 {
					t.Fatal("invalid sandbox effect admitted")
				}
				return
			}
			if err != nil || p.Preview().Sandbox != want || w.plan.sandboxReads.Load() != 1 {
				t.Fatal("original sandbox snapshot missing", err)
			}
			shown := p.Preview()
			shown.Sandbox.Name = "other"
			shown.Sandbox.Effect = "private"
			w.plan.sandbox = integration.AgentStartSandboxPreview{}
			if p.Preview().Sandbox != want || w.plan.sandboxReads.Load() != 1 {
				t.Fatal("sandbox preview mutable or refreshed")
			}
			_ = p.Execute(context.Background()) // Original guard denies entry to native effects.
			if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().Sandbox != want || w.plan.sandboxReads.Load() != 1 {
				t.Fatal("refusal refreshed sandbox or executed")
			}
		})
	}
}
func TestNativeStartPlanSandboxPreviewTargetAndPostReadEvidence(t *testing.T) {
	for _, kind := range []string{"different_target", "local_with_sandbox", "changed_registration_during_read"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			if kind == "different_target" {
				reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture-sandbox"
				dir, _ := instanceDir(reg.ID)
				if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
					t.Fatal(err)
				}
				w.binding, w.plan.binding = reg.Workspace, reg.Workspace
				mounts, mountErr := integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: reg.Workspace.Path}})
				if mountErr != nil {
					t.Fatal(mountErr)
				}
				w.plan.mounts = mounts
				w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
			}
			if kind == "changed_registration_during_read" {
				// Setup/sandbox metadata reads are untrusted provider calls; original native
				// registration/owner checks must still run after both snapshot reads.
				w.plan.onSandbox = func() {
					changed := reg
					changed.Entrypoint = "private-changed"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			} else {
				w.plan.sandbox = integration.AgentStartSandboxPreview{Name: "other", Effect: integration.AgentStartSandboxResume}
				w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
			}
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, allowStartGuard)
			requireStartRefusal(t, err)
			if p.capture != nil || w.plan.calls.Load() != 0 {
				t.Fatal("invalid/changed sandbox evidence accepted")
			}
		})
	}
}
