package agentservice_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"radar/internal/agentservice"
	"radar/internal/integration/obsidian"
	"radar/internal/integration/workspace"
	"radar/internal/protocol"
	"radar/internal/workspacelease"
)

// Actual Source capture -> full original native workspace plan -> original
// manager startup continuation -> real Node readiness, all in disposable local
// state. No cloud account, explicit-binding fallback or duplicate executor.
func TestNativeStartPlanManagedWorkspaceIntegration(t *testing.T) {
	for _, kind := range []string{"healthy", "intent_bytes", "exclusive_bundle", "denied"} {
		t.Run(kind, func(t *testing.T) {
			short, err := os.MkdirTemp("", "ras-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(short) })
			root, configHome := t.TempDir(), t.TempDir()
			if err := os.MkdirAll(filepath.Join(configHome, "radar"), 0700); err != nil {
				t.Fatal(err)
			}
			cfg := fmt.Sprintf("workspace:\n  root_dir: %q\n  auto_confirm: true\nsbx:\n  enabled: false\n", root)
			if err := os.WriteFile(filepath.Join(configHome, "radar/config.yaml"), []byte(cfg), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CONFIG_HOME", configHome)
			t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "state.db"))
			t.Setenv("RADAR_SOCKET", filepath.Join(short, "radar.sock"))
			t.Setenv("RADAR_AGENT_ROOT", filepath.Join(short, "agents"))
			_, file, _, _ := runtime.Caller(0)
			repo := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
			t.Setenv("RADAR_AGENT_HOST", filepath.Join(repo, "agent-host/src/runner.ts"))
			source := workspace.NewSource(obsidian.NewSourceAt(t.TempDir()))
			manager := agentservice.New(source)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			value, err := manager.Handle(ctx, protocol.AgentRequest{ID: "counter", Operation: "add", Entrypoint: filepath.Join(repo, "agent-host/examples/counter.ts")})
			if err != nil {
				t.Fatal(err)
			}
			var added protocol.AgentStatus
			if err := json.Unmarshal(value, &added); err != nil {
				t.Fatal(err)
			}
			agentservice.UseWorkspaceBindingFixture(t, added.Workspace)
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_, _ = manager.Handle(ctx, protocol.AgentRequest{ID: "counter", Operation: "stop"})
			})
			guardCalls := 0
			plan, err := manager.PrepareStart(ctx, "counter", added.Workspace, func(_ context.Context, execute func() error) error {
				guardCalls++
				if kind == "denied" {
					return fmt.Errorf("fixture denied")
				}
				return execute()
			})
			if err != nil {
				t.Fatal(err)
			}
			intentPath := filepath.Join(added.DataDir, "workspace.json")
			intent, err := os.ReadFile(intentPath)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "intent_bytes" {
				intent = append(intent, '\n')
				if err := os.WriteFile(intentPath, intent, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "exclusive_bundle" {
				release, err := workspacelease.Acquire(added.Workspace.Path, true)
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			regPath := filepath.Join(added.DataDir, "registration.json")
			before, err := os.ReadFile(regPath)
			if err != nil {
				t.Fatal(err)
			}
			err = plan.Execute(ctx)
			if kind == "healthy" && err != nil || kind != "healthy" && err == nil {
				t.Fatal("incorrect retained native startup result", kind, err)
			}
			if plan.Execute(ctx) == nil {
				t.Fatal("native integration replayed")
			}
			if kind == "healthy" {
				inspected, err := manager.Handle(ctx, protocol.AgentRequest{ID: "counter", Operation: "inspect"})
				var status protocol.AgentStatus
				if err != nil || json.Unmarshal(inspected, &status) != nil || !status.Running || !status.Desired {
					t.Fatal("original native runner did not become ready", err)
				}
			} else {
				after, err := os.ReadFile(regPath)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatal("refused integration enabled desired state", err)
				}
			}
			after, err := os.ReadFile(intentPath)
			if err != nil || !bytes.Equal(intent, after) {
				t.Fatal("retained native path rewrote ownership intent", err)
			}
			if guardCalls != 1 {
				t.Fatal("original guard lost or replayed", guardCalls)
			}
		})
	}
}
