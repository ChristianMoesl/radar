package agentservice

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func nativeStartRegistryFixture(t *testing.T, b protocol.AgentWorkspaceBinding) integration.AgentStartRegistryPreview {
	t.Helper()
	raw, _ := json.Marshal(struct{ ID, Path string }{b.ID, b.Path})
	record := string(raw)
	p, err := integration.NewAgentStartRegistryPreview(b.Path, integration.AgentStartRegistryTarget{Path: "/private/registry/.radar-workspaces.json", WorkspaceID: b.ID, Record: record}, []integration.AgentStartRegistryWrite{{Phase: integration.AgentStartRegistryBeforeRuntime, Record: record}, {Phase: integration.AgentStartRegistryAfterSetup, Record: record}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestNativeStartPlanRegistryOriginalSnapshotAndAdmission(t *testing.T) {
	for _, kind := range []string{"original", "missing", "wrong_binding", "changed_during_read", "underreported_combined_bytes"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			original := w.plan.registry
			if kind == "missing" {
				w.plan.registry = integration.AgentStartRegistryPreview{}
			}
			if kind == "wrong_binding" {
				b := reg.Workspace
				b.ID = "other"
				w.plan.registry = nativeStartRegistryFixture(t, b)
			}
			if kind == "changed_during_read" {
				w.plan.onRegistry = func() {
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
			if kind != "original" {
				requireStartRefusal(t, err)
				if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 {
					t.Fatal("invalid registry evidence admitted")
				}
				return
			}
			if err != nil || p.Preview().Registry != original || w.plan.registryReads.Load() != 1 {
				t.Fatal("original registry snapshot missing", err)
			}
			w.plan.registry = integration.AgentStartRegistryPreview{}
			entry, _ := p.Preview().Registry.Write(0)
			entry.Record = "private-mutated"
			_ = p.Execute(context.Background())
			got, _ := p.Preview().Registry.Write(0)
			want, _ := original.Write(0)
			if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().Registry != original || w.plan.registryReads.Load() != 1 || got != want {
				t.Fatal("denial refreshed/mutated/executed registry policy")
			}
		})
	}
}
