package agentservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartReadinessRequiresLaunchedChildPID(t *testing.T) {
	for _, mode := range []string{"ordinary", "retained"} {
		for _, peer := range []string{"child_pid", "other_pid"} {
			t.Run(mode+"/"+peer, func(t *testing.T) {
				reg, manager, workspace := nativeStartPlanFixture(t)
				marker, host := filepath.Join(t.TempDir(), "child"), filepath.Join(t.TempDir(), "fixture.cjs")
				quoted, _ := json.Marshal(marker)
				// The real native child stays alive without opening a listener.
				// Install the test peer only after launch, never during admission.
				script := "const fs=require('node:fs'), p=" + string(quoted) + "; fs.writeFileSync(p+'.tmp',String(process.pid)); fs.renameSync(p+'.tmp',p); setInterval(()=>{},1000);\n"
				if err := os.WriteFile(host, []byte(script), 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("RADAR_AGENT_HOST", host)
				ctx, cancel := context.WithCancel(context.Background())
				var plan StartPlan
				if mode == "retained" {
					plan = prepareNativeStart(t, manager, reg, allowStartGuard)
				} else {
					manager = New(runnerCompletionWorkspace{binding: reg.Workspace, prepare: func(c context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
						return reg.Workspace, integration.WorkspaceReconcilePlan{}, req.Complete(c, reg.Workspace)
					}})
				}
				done := make(chan error, 1)
				pid, collected := 0, false
				defer func() {
					cancel()
					if pid > 1 && pid != os.Getpid() && runnerProcessAlive(pid) {
						process, _ := os.FindProcess(pid)
						_ = process.Kill()
					}
					if !collected {
						select {
						case <-done:
						case <-time.After(3 * time.Second):
							t.Error("native readiness did not drain after cancellation")
						}
					}
				}()
				go func() {
					if mode == "retained" {
						done <- plan.Execute(ctx)
					} else {
						done <- manager.start(ctx, reg, protocol.AgentRequest{})
					}
				}()
				until := time.Now().Add(5 * time.Second)
				for pid == 0 && time.Now().Before(until) {
					if raw, err := os.ReadFile(marker); err == nil {
						pid, _ = strconv.Atoi(string(raw))
					}
					select {
					case err := <-done:
						collected = true
						t.Fatal("startup returned before fixture child launched", err)
					default:
					}
					if pid == 0 {
						time.Sleep(5 * time.Millisecond)
					}
				}
				if pid <= 1 || pid == os.Getpid() {
					t.Fatal("fixture child never launched")
				}
				reported := pid
				if peer == "other_pid" {
					reported = os.Getpid() // Valid, live and definitely not this child.
				}
				// This tests reported PID correlation, not an OS-authenticated peer:
				// the fixture listener deliberately runs separately from the child.
				snapshot, _ := json.Marshal(protocol.AgentSnapshot{Protocol: protocol.AgentProtocolVersion, InstanceID: reg.ID, PID: reported, DefinitionVersion: 1})
				methods := nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"worker"}`, string(snapshot))
				if peer == "child_pid" {
					select {
					case err := <-done:
						collected = true
						if err != nil {
							t.Fatal("matching launched-child PID refused readiness", err)
						}
					case <-time.After(3 * time.Second):
						t.Fatal("matching launched-child PID never became ready")
					}
				} else {
					// Allow several native readiness ticks. The old implementation
					// certifies success from this valid but unrelated snapshot PID.
					select {
					case err := <-done:
						collected = true
						t.Fatal("unrelated snapshot PID completed native startup", err)
					case <-time.After(300 * time.Millisecond):
					}
					if !runnerProcessAlive(pid) {
						t.Fatal("mismatched evidence terminated the original child before cancellation")
					}
					cancel()
					select {
					case err := <-done:
						collected = true
						if err == nil {
							t.Fatal("cancelled mismatched-PID startup became success")
						}
					case <-time.After(time.Second):
						t.Fatal("mismatched-PID readiness blocked caller cancellation")
					}
				}
				seenSnapshot := false
				for _, method := range methods() {
					if method != "hello" && method != "snapshot" {
						t.Fatal("readiness sent a control action to the observed peer", method)
					}
					seenSnapshot = seenSnapshot || method == "snapshot"
				}
				if !seenSnapshot {
					t.Fatal("fixture never reached live snapshot evidence")
				}
				current, err := load(reg.ID)
				if err != nil || !current.Desired {
					t.Fatal("readiness outcome rolled back accepted desired intent", err)
				}
				if mode == "retained" {
					calls := workspace.plan.calls.Load()
					requireStartRefusal(t, plan.Execute(context.Background()))
					if workspace.plan.calls.Load() != calls {
						t.Fatal("readiness outcome restored consumed admission")
					}
				}
			})
		}
	}
}
