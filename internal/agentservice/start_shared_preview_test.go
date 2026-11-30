package agentservice

import (
	"context"
	"path/filepath"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
)

func TestNativeStartPlanSharedDirectoryOriginalSnapshotAndAdmission(t *testing.T) {
	for _, kind := range []string{"original", "none", "missing", "wrong_anchor", "local_effect", "changed_during_read", "underreported_combined_bytes"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			if kind != "none" && kind != "local_effect" {
				reg.Workspace.Mode, reg.Workspace.Sandbox = "sbx", "fixture-sandbox"
				dir, _ := instanceDir(reg.ID)
				if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
					t.Fatal(err)
				}
				w.binding, w.plan.binding = reg.Workspace, reg.Workspace
				w.plan.sandbox = integration.AgentStartSandboxPreview{Name: reg.Workspace.Sandbox, Effect: integration.AgentStartSandboxRetain}
				w.plan.mounts, _ = integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: reg.Workspace.Path}})
				w.plan.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
			}
			anchor := reg.Workspace.Path
			if kind == "wrong_anchor" {
				anchor = "/private/other"
			}
			path := filepath.Join("/private/exchange", workspacegroup.SharedDirectoryParent, workspacegroup.ID(anchor))
			if kind == "none" {
				path = ""
			}
			original, err := integration.NewAgentStartSharedDirectoryPreview(anchor, path)
			if err != nil {
				t.Fatal(err)
			}
			w.plan.sharedDirectory = original
			if kind == "missing" {
				w.plan.sharedDirectory = integration.AgentStartSharedDirectoryPreview{}
			}
			if kind == "changed_during_read" {
				w.plan.onShared = func() {
					changed := reg
					changed.Entrypoint = "private-changed"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "underreported_combined_bytes" {
				w.plan.size = original.RetainedBytes() + w.plan.note.RetainedBytes() - 1
			}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind != "original" && kind != "none" {
				requireStartRefusal(t, err)
				if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 {
					t.Fatal("invalid shared evidence admitted")
				}
				return
			}
			if err != nil || p.Preview().SharedDirectory != original || w.plan.sharedReads.Load() != 1 {
				t.Fatal("original shared snapshot missing", err)
			}
			w.plan.sharedDirectory = integration.AgentStartSharedDirectoryPreview{}
			entry, _ := p.Preview().SharedDirectory.Directory()
			entry.Path, entry.Mode = "/private/mutation", 0o777
			_ = p.Execute(context.Background())
			got, _ := p.Preview().SharedDirectory.Directory()
			want, _ := original.Directory()
			if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().SharedDirectory != original || w.plan.sharedReads.Load() != 1 || got != want {
				t.Fatal("denial refreshed/mutated/executed shared policy")
			}
		})
	}
}
