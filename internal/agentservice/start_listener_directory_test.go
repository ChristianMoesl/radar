package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartListenerDirectoryCaptureAndDeniedApprovalAreEffectFree(t *testing.T) {
	for _, kind := range []string{"denied", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, workspace := nativeStartPlanFixture(t)
			parent := filepath.Join(filepath.Dir(os.Getenv("RADAR_SOCKET")), "l", "n")
			t.Setenv("RADAR_SOCKET", filepath.Join(parent, "radar.sock"))
			t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/unexecuted-runner.js")
			manager.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			guards := 0
			plan := prepareNativeStart(t, manager, reg, func(context.Context, func() error) error {
				guards++
				return errors.New("fixture denied")
			})
			declaration, known := plan.Preview().Runner.Declaration()
			if !known || filepath.Dir(declaration.ListenerSocket) != parent {
				t.Fatal("original listener directory policy unavailable")
			}
			if _, err := os.Lstat(filepath.Dir(parent)); !os.IsNotExist(err) {
				t.Fatal("capture created native listener directories", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancelled" {
				cancel()
			}
			requireStartRefusal(t, plan.Execute(ctx))
			wantGuards := 1
			if kind == "cancelled" {
				wantGuards = 0
			}
			if guards != wantGuards || workspace.plan.calls.Load() != 0 || workspace.ordinary.Load() != 0 {
				t.Fatal("denied/cancelled admission reached native workspace execution")
			}
			if _, err := os.Lstat(filepath.Dir(parent)); !os.IsNotExist(err) {
				t.Fatal("denied/cancelled admission created listener directories", err)
			}
			if _, err := os.Lstat(declaration.LogPath); !os.IsNotExist(err) {
				t.Fatal("denied/cancelled admission prepared runner log", err)
			}
			assertNativeStartUnchanged(t, reg, before, manager)
			requireStartRefusal(t, plan.Execute(context.Background()))
			if guards != wantGuards {
				t.Fatal("refusal restored consumed approval")
			}
		})
	}
}

func TestNativeStartListenerDirectoryEffectsSurviveLaterRunnerFailure(t *testing.T) {
	for _, mode := range []string{"ordinary", "retained"} {
		for _, kind := range []string{"missing_ancestors", "existing", "symlink"} {
			t.Run(mode+"/"+kind, func(t *testing.T) {
				reg, manager, workspace := nativeStartPlanFixture(t)
				root := filepath.Dir(os.Getenv("RADAR_SOCKET"))
				parent := filepath.Join(root, "l", "n")
				physical := parent
				if kind != "missing_ancestors" {
					if kind == "symlink" {
						physical = filepath.Join(root, "target")
						if err := os.Mkdir(filepath.Dir(parent), 0700); err != nil {
							t.Fatal(err)
						}
					}
					if err := os.MkdirAll(physical, 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(physical, 0755); err != nil {
						t.Fatal(err)
					}
					if kind == "symlink" {
						if err := os.Symlink(physical, parent); err != nil {
							t.Fatal(err)
						}
					}
				}
				t.Setenv("RADAR_SOCKET", filepath.Join(parent, "radar.sock"))
				dir, _ := instanceDir(reg.ID)
				marker, host := filepath.Join(dir, "child-launched"), filepath.Join(dir, "fixture.cjs")
				quoted, _ := json.Marshal(marker)
				// Use the original native continuation and a real Node child, not
				// another mkdir/launch implementation. Failure is after preparation.
				if err := os.WriteFile(host, []byte("require('node:fs').writeFileSync("+string(quoted)+", 'launched'); process.exit(23);\n"), 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("RADAR_AGENT_HOST", host)
				manager.retry[reg.ID] = retryState{attempts: 3}
				path, err := socketPath(reg.ID)
				if err != nil {
					t.Fatal(err)
				}
				var plan StartPlan
				if mode == "retained" {
					plan = prepareNativeStart(t, manager, reg, allowStartGuard)
					declaration, known := plan.Preview().Runner.Declaration()
					if !known || declaration.ListenerSocket != path || filepath.Dir(declaration.ListenerSocket) != parent {
						t.Fatal("native directory effect lost its original declared target")
					}
					if kind == "missing_ancestors" {
						if _, err := os.Lstat(filepath.Dir(parent)); !os.IsNotExist(err) {
							t.Fatal("capture created listener directory ancestors", err)
						}
					}
					requireStartRefusal(t, plan.Execute(context.Background()))
				} else {
					manager.workspace = runnerCompletionWorkspace{binding: reg.Workspace, prepare: func(ctx context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
						return reg.Workspace, integration.WorkspaceReconcilePlan{}, req.Complete(ctx, reg.Workspace)
					}}
					if err := manager.start(context.Background(), reg, protocol.AgentRequest{}); err == nil {
						t.Fatal("fixture child unexpectedly became ready")
					}
				}
				if data, err := os.ReadFile(marker); err != nil || string(data) != "launched" {
					t.Fatal("fixture never reached original native child launch", err)
				}
				info, err := os.Stat(physical)
				if err != nil || !info.IsDir() {
					t.Fatal("later failure removed/prevented accepted directory effect", err)
				}
				if kind == "missing_ancestors" {
					for _, directory := range []string{filepath.Dir(parent), parent} {
						info, err := os.Stat(directory)
						if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
							t.Fatal("native recursive creation lost private mode", err)
						}
					}
				} else if info.Mode().Perm() != 0755 {
					t.Fatal("native mkdir unexpectedly repaired existing permissions")
				}
				if kind == "symlink" {
					if info, err := os.Lstat(parent); err != nil || info.Mode()&os.ModeSymlink == 0 {
						t.Fatal("native mkdir replaced original directory symlink", err)
					}
				}
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("directory preparation was mistaken for listener creation", err)
				}
				current, err := load(reg.ID)
				if err != nil || !current.Desired {
					t.Fatal("later failure rolled back accepted desired intent", err)
				}
				if _, exists := manager.retry[reg.ID]; exists {
					t.Fatal("later failure restored cleared retry")
				}
				if mode == "retained" {
					want := integration.AgentStartListenerDirectoryPresent
					if kind == "symlink" {
						want = integration.AgentStartListenerDirectoryUnknown
					}
					if plan.Observation().ListenerDirectory != want {
						t.Fatal("later native error erased directory evidence or followed a symlink", plan.Observation())
					}
					calls := workspace.plan.calls.Load()
					requireStartRefusal(t, plan.Execute(context.Background()))
					if calls != 1 || workspace.plan.calls.Load() != calls {
						t.Fatal("later failure restored consumed native admission")
					}
				}
			})
		}
	}
}
