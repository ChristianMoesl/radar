package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartDirectoryDriftBeforeGuard(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	t.Chdir(t.TempDir())
	m.retry[reg.ID] = retryState{attempts: 3}
	before := startFixtureRegistration(t, reg)
	guards := 0
	p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error {
		guards++
		return errors.New("fixture denied")
	})
	t.Chdir(t.TempDir())
	requireStartRefusal(t, p.Execute(context.Background()))
	if guards != 0 || w.plan.calls.Load() != 0 {
		t.Fatal("changed inherited working directory reached retained startup guard", guards, w.plan.calls.Load())
	}
	assertNativeStartUnchanged(t, reg, before, m)
	requireStartRefusal(t, p.Execute(context.Background()))
}

func TestNativeStartDirectoryCapturePrivateBoundedAndEffectFree(t *testing.T) {
	for _, kind := range []string{"original", "spaces", "control", "unavailable", "cancelled", "capture_drift"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_AGENT_HOST", "")
			directory := t.TempDir()
			if kind == "spaces" || kind == "control" {
				name := "PRIVATE host cwd"
				if kind == "control" {
					name = "PRIVATE\ncwd"
				}
				directory = filepath.Join(directory, name)
				if err := os.Mkdir(directory, 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(directory)
			original, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			if kind == "unavailable" {
				if err := os.Remove(directory); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "capture_drift" {
				replacement := t.TempDir()
				w.plan.onSetup = func() { t.Chdir(replacement) }
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancelled" {
				cancel()
			}
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			guards := 0
			p, err := m.PrepareStart(ctx, reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind == "original" || kind == "spaces" {
				d, known := p.Preview().Runner.Declaration()
				if err != nil || !known || d.WorkingDirectory != original || p.capture.directory != original || !p.capture.launchCurrent(ctx) || p.RetainedBytes() < w.plan.size+p.Preview().Runner.RetainedBytes()+4*len(original) {
					t.Fatal("original host cwd missing or underbudgeted", err)
				}
				for _, value := range []any{p, p.Preview(), p.Preview().Runner} {
					raw, err := json.Marshal(value)
					if err != nil || strings.Contains(string(raw), original) || strings.Contains(string(raw), "PRIVATE") {
						t.Fatal("private host cwd serialized", err)
					}
				}
			} else {
				requireStartRefusal(t, err)
				if p.capture != nil {
					t.Fatal("unsafe/unavailable/changed host cwd retained")
				}
				if kind != "capture_drift" && w.plan.reads.Load() != 0 {
					t.Fatal("invalid host cwd reached workspace capture")
				}
			}
			root, _ := Root()
			if _, err := os.Stat(filepath.Join(root, ".runtime")); !os.IsNotExist(err) {
				t.Fatal("cwd capture materialized supplied runtime", err)
			}
			if guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("cwd capture executed effects")
			}
			assertNativeStartUnchanged(t, reg, before, m)
		})
	}
}

func TestNativeStartDirectoryRecheckedAfterGuardAndPreparation(t *testing.T) {
	for _, boundary := range []string{"guard", "preparation"} {
		t.Run(boundary, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Chdir(t.TempDir())
			replacement := t.TempDir()
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			guards := 0
			p := prepareNativeStart(t, m, reg, func(_ context.Context, execute func() error) error {
				guards++
				if boundary == "guard" {
					t.Chdir(replacement)
				}
				return execute()
			})
			dir, _ := instanceDir(reg.ID)
			marker := filepath.Join(dir, "accepted-workspace-effect")
			w.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				if err := os.WriteFile(marker, []byte("partial"), 0600); err != nil {
					t.Fatal(err)
				}
				t.Chdir(replacement)
				return reg.Workspace, complete(ctx, reg.Workspace)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			assertNativeStartUnchanged(t, reg, before, m)
			wantCalls := int32(0)
			if boundary == "preparation" {
				wantCalls = 1
			}
			if guards != 1 || w.plan.calls.Load() != wantCalls {
				t.Fatal("wrong cwd admission boundary", guards, w.plan.calls.Load())
			}
			_, err := os.Stat(marker)
			if boundary == "preparation" && err != nil || boundary == "guard" && !os.IsNotExist(err) {
				t.Fatal("partial effects rolled back or stale guard dispatched", err)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

func TestNativeStartDirectoryFinalAdmissionAndOriginalChildCwd(t *testing.T) {
	for _, kind := range []string{"original", "directory_drift"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Chdir(t.TempDir())
			original, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			original, err = filepath.EvalSymlinks(original) // Node reports physical cwd.
			if err != nil {
				t.Fatal(err)
			}
			replacement := t.TempDir()
			dir, _ := instanceDir(reg.ID)
			reg.Entrypoint = "relative/original entry.ts"
			if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
				t.Fatal(err)
			}
			marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
			quoted, _ := json.Marshal(marker)
			script := "require('node:fs').writeFileSync(" + string(quoted) + ", JSON.stringify({cwd:process.cwd(),entry:require('node:path').resolve(process.argv[process.argv.indexOf('--entrypoint')+1])}));\n"
			if err := os.WriteFile(host, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", host)
			m.retry[reg.ID] = retryState{attempts: 3}
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			injected := false
			w.lookup = func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
				if !injected {
					if _, err := os.Stat(filepath.Join(dir, "runner.log")); err == nil {
						injected = true
						if kind == "directory_drift" {
							t.Chdir(replacement)
						}
					}
				}
				return reg.Workspace, nil
			}
			requireStartRefusal(t, p.Execute(context.Background())) // Child fixture exits before readiness.
			if !injected {
				t.Fatal("final cwd check not reached")
			}
			data, err := os.ReadFile(marker)
			if kind == "directory_drift" {
				if !os.IsNotExist(err) {
					t.Fatal("changed working directory launched a child", err)
				}
			} else {
				var child struct{ Cwd, Entry string }
				if err != nil || json.Unmarshal(data, &child) != nil || child.Cwd != original || child.Entry != filepath.Join(original, reg.Entrypoint) {
					t.Fatal("original native child lost disclosed cwd or relative entrypoint", err)
				}
			}
			current, err := load(reg.ID)
			if err != nil || !current.Desired {
				t.Fatal("late cwd refusal rolled back accepted intent", err)
			}
			if _, exists := m.retry[reg.ID]; exists {
				t.Fatal("late cwd refusal restored retry")
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

type nativeStartDirectoryOrdinaryWorkspace struct {
	*nativeStartWorkspaceFixture
	change func()
}

func (w nativeStartDirectoryOrdinaryWorkspace) PrepareAgentWorkspace(ctx context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
	w.change()
	return w.binding, integration.WorkspaceReconcilePlan{}, req.Complete(ctx, w.binding)
}

func TestNativeStartDirectoryOrdinaryLaunchStillInheritsCurrentCwd(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	t.Chdir(t.TempDir())
	directory := t.TempDir()
	m.workspace = nativeStartDirectoryOrdinaryWorkspace{nativeStartWorkspaceFixture: w, change: func() { t.Chdir(directory) }}
	marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
	quoted, _ := json.Marshal(marker)
	if err := os.WriteFile(host, []byte("require('node:fs').writeFileSync("+string(quoted)+", process.cwd());\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RADAR_AGENT_HOST", host)
	if err := m.start(context.Background(), reg, protocol.AgentRequest{}); err == nil {
		t.Fatal("fixture child unexpectedly became ready")
	}
	want, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(marker)
	if err != nil || string(got) != want {
		t.Fatal("ordinary native launch no longer inherits current cwd", err)
	}
}
