package agentservice

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func nativeNodeEnvironmentFixture(t *testing.T, key string) (host, value, bootstrapMarker, hostMarker string) {
	t.Helper()
	dir := t.TempDir()
	bootstrapMarker, hostMarker = filepath.Join(dir, "bootstrap-ran"), filepath.Join(dir, "host-ran")
	bootstrap := filepath.Join(dir, "bootstrap.cjs")
	if key == "NODE_PATH" {
		bootstrap = filepath.Join(dir, "modules", "radar-bootstrap-fixture", "index.js")
		if err := os.MkdirAll(filepath.Dir(bootstrap), 0700); err != nil {
			t.Fatal(err)
		}
		value = filepath.Join(dir, "modules")
	} else {
		quoted, _ := json.Marshal(bootstrap)
		value = "--require " + string(quoted)
	}
	quoted, _ := json.Marshal(bootstrapMarker)
	if err := os.WriteFile(bootstrap, []byte("require('node:fs').writeFileSync("+string(quoted)+", 'bootstrap');\n"), 0600); err != nil {
		t.Fatal(err)
	}
	host = filepath.Join(dir, "host.cjs")
	quoted, _ = json.Marshal(hostMarker)
	script := "try { require('radar-bootstrap-fixture'); } catch(e) { if(e.code !== 'MODULE_NOT_FOUND') throw e; }\n" +
		"require('node:fs').writeFileSync(" + string(quoted) + ", JSON.stringify({options:process.env.NODE_OPTIONS || '',path:process.env.NODE_PATH || '',socket:process.env.RADAR_SOCKET,binary:process.env.RADAR_BINARY,other:process.env.RADAR_NODE_ENV_FIXTURE}));\n"
	if err := os.WriteFile(host, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	return
}

func TestNativeStartRefusesUndisclosedNodeEnvironmentAtEveryAdmissionBoundary(t *testing.T) {
	for _, key := range []string{"NODE_OPTIONS", "NODE_PATH"} {
		for _, stage := range []string{"capture", "guard", "preparation", "final_launch"} {
			t.Run(key+"/"+stage, func(t *testing.T) {
				t.Setenv("NODE_OPTIONS", "")
				t.Setenv("NODE_PATH", "")
				reg, manager, workspace := nativeStartPlanFixture(t)
				host, value, bootstrapMarker, hostMarker := nativeNodeEnvironmentFixture(t, key)
				t.Setenv("RADAR_AGENT_HOST", host)
				manager.retry[reg.ID] = retryState{attempts: 3}
				before := startFixtureRegistration(t, reg)
				guards := 0
				if stage == "capture" {
					t.Setenv(key, value)
				}
				plan, err := manager.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(ctx context.Context, execute func() error) error {
					guards++
					if stage == "guard" {
						t.Setenv(key, value)
					}
					return execute()
				})
				if stage == "capture" {
					requireStartRefusal(t, err)
					if plan.capture != nil || guards != 0 || workspace.plan.calls.Load() != 0 {
						t.Fatal("inherited Node override reached retained capture/effects")
					}
					assertNativeStartUnchanged(t, reg, before, manager)
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if stage == "preparation" {
					workspace.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
						t.Setenv(key, value)
						return reg.Workspace, complete(ctx, reg.Workspace)
					}
				}
				injected := false
				if stage == "final_launch" {
					dir, _ := instanceDir(reg.ID)
					workspace.lookup = func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
						if !injected {
							if _, err := os.Stat(filepath.Join(dir, "runner.log")); err == nil {
								injected = true
								t.Setenv(key, value)
							}
						}
						return reg.Workspace, nil
					}
				}
				requireStartRefusal(t, plan.Execute(context.Background()))
				if stage == "final_launch" && !injected {
					t.Fatal("fixture did not reach final native admission")
				}
				for _, marker := range []string{bootstrapMarker, hostMarker} {
					if _, err := os.Stat(marker); !os.IsNotExist(err) {
						t.Fatal("undisclosed Node environment reached child code", err)
					}
				}
				wantCalls := int32(1)
				if stage == "guard" {
					wantCalls = 0
				}
				if guards != 1 || workspace.plan.calls.Load() != wantCalls || workspace.ordinary.Load() != 0 {
					t.Fatal("Node override crossed original admission boundary")
				}
				if stage == "final_launch" {
					current, err := load(reg.ID)
					if err != nil || !current.Desired {
						t.Fatal("late refusal rolled back accepted desired intent", err)
					}
					if _, exists := manager.retry[reg.ID]; exists {
						t.Fatal("late refusal restored cleared retry")
					}
				} else {
					assertNativeStartUnchanged(t, reg, before, manager)
				}
				requireStartRefusal(t, plan.Execute(context.Background()))
				if workspace.plan.calls.Load() != wantCalls || guards != 1 {
					t.Fatal("Node environment refusal restored consumed admission")
				}
			})
		}
	}
}

func TestNativeStartRetainedEnvironmentPinsNoNodeBootstrapOverrides(t *testing.T) {
	for _, key := range []string{"NODE_OPTIONS", "NODE_PATH"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("NODE_OPTIONS", "")
			t.Setenv("NODE_PATH", "")
			t.Setenv("RADAR_NODE_ENV_FIXTURE", "ordinary-value")
			reg, manager, _ := nativeStartPlanFixture(t)
			host, value, bootstrapMarker, hostMarker := nativeNodeEnvironmentFixture(t, key)
			t.Setenv("RADAR_AGENT_HOST", host)
			plan := prepareNativeStart(t, manager, reg, allowStartGuard)
			// Exercise the actual child-environment constructor with a late
			// override. This does not execute or renew the retained admission.
			t.Setenv(key, value)
			t.Setenv("RADAR_SOCKET", "/PRIVATE/later-daemon.sock")
			t.Setenv("RADAR_BINARY", "/PRIVATE/later-radar")
			command := exec.Command(plan.capture.launch.node, host)
			command.Env = plan.capture.control.retainedEnvironment()
			if err := command.Run(); err != nil {
				t.Fatal("original environment constructor failed actual Node child", err)
			}
			if _, err := os.Stat(bootstrapMarker); !os.IsNotExist(err) {
				t.Fatal("late bootstrap/search override entered retained child environment", err)
			}
			var child struct{ Options, Path, Socket, Binary, Other string }
			data, err := os.ReadFile(hostMarker)
			if err != nil || json.Unmarshal(data, &child) != nil || child.Options != "" || child.Path != "" || child.Socket != plan.capture.control.socket || child.Binary != plan.capture.control.binary || child.Other != "ordinary-value" {
				t.Fatal("retained child lost pinned selectors or unrelated environment passthrough", err)
			}
		})
	}
}

func TestNativeStartOrdinaryNodeEnvironmentRemainsInherited(t *testing.T) {
	for _, key := range []string{"NODE_OPTIONS", "NODE_PATH"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("NODE_OPTIONS", "")
			t.Setenv("NODE_PATH", "")
			reg, manager, _ := nativeStartPlanFixture(t)
			host, value, bootstrapMarker, hostMarker := nativeNodeEnvironmentFixture(t, key)
			t.Setenv("RADAR_AGENT_HOST", host)
			t.Setenv(key, value)
			manager.workspace = runnerCompletionWorkspace{binding: reg.Workspace, prepare: func(ctx context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
				return reg.Workspace, integration.WorkspaceReconcilePlan{}, req.Complete(ctx, reg.Workspace)
			}}
			if err := manager.start(context.Background(), reg, protocol.AgentRequest{}); err == nil {
				t.Fatal("fixture child unexpectedly became ready")
			}
			for _, marker := range []string{bootstrapMarker, hostMarker} {
				if _, err := os.Stat(marker); err != nil {
					t.Fatal("ordinary native startup no longer inherits Node environment", err)
				}
			}
		})
	}
}
