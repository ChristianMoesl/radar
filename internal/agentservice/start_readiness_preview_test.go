package agentservice

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/integration"
)

func TestNativeStartPlanReadinessOriginalSnapshotAndAdmission(t *testing.T) {
	for _, kind := range []string{"original", "missing", "local_with_command", "wrong_path", "wrong_target", "changed_during_read", "underreported_combined_bytes"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			if kind != "local_with_command" {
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
			name, path := "fixture-sandbox", reg.Workspace.Path
			if kind == "wrong_path" {
				path = "/private/other"
			}
			if kind == "wrong_target" {
				name = "other"
			}
			original, err := integration.NewAgentStartReadinessPreview(name, path, []string{"private-ready", "", " spaced argument "}, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			w.plan.readiness = original
			if kind == "missing" {
				w.plan.readiness = integration.AgentStartReadinessPreview{}
			}
			if kind == "changed_during_read" {
				w.plan.onReadiness = func() {
					changed := reg
					changed.Entrypoint = "private-changed"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "underreported_combined_bytes" {
				w.plan.setup, err = integration.NewAgentStartSetupPreview(integration.AgentStartSetupSandbox, []integration.AgentStartSetupCommand{{Repository: "/private/repo", Path: reg.Workspace.Path, Command: strings.Repeat("x", 8192)}})
				if err != nil {
					t.Fatal(err)
				}
				w.plan.size = w.plan.setup.RetainedBytes() + original.RetainedBytes() + w.plan.mounts.RetainedBytes() - 1
			}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind != "original" {
				requireStartRefusal(t, err)
				if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 {
					t.Fatal("invalid readiness admitted effects")
				}
				return
			}
			if err != nil || p.Preview().Readiness != original || w.plan.readinessReads.Load() != 1 {
				t.Fatal("original snapshot not retained", err)
			}
			w.plan.readiness = integration.AgentStartReadinessPreview{}
			shown := p.Preview()
			shown.Readiness.Path = "/private/mutation"
			_ = p.Execute(context.Background())
			if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().Readiness != original || w.plan.readinessReads.Load() != 1 {
				t.Fatal("denial refreshed or executed readiness")
			}
		})
	}
}
