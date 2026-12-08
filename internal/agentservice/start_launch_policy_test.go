package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func TestNativeStartPlanRejectsOriginalLauncherSelectionDriftBeforeGuard(t *testing.T) {
	for _, kind := range []string{"host_changed", "override_added", "override_removed", "node_changed"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_AGENT_HOST", "/original/runner.js")
			if kind == "override_added" {
				t.Setenv("RADAR_AGENT_HOST", "")
			}
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			guards := 0
			p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error { guards++; return errors.New("fixture denied") })
			switch kind {
			case "host_changed", "override_added":
				t.Setenv("RADAR_AGENT_HOST", "/replacement/runner.js")
			case "override_removed":
				t.Setenv("RADAR_AGENT_HOST", "")
			case "node_changed":
				node, err := exec.LookPath("node")
				if err != nil {
					t.Fatal(err)
				}
				dir := t.TempDir()
				if err := os.Symlink(node, filepath.Join(dir, "node")); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			if guards != 0 || w.plan.calls.Load() != 0 {
				t.Fatal("changed launcher selection reached retained startup guard", guards, w.plan.calls.Load())
			}
			assertNativeStartUnchanged(t, reg, before, m)
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

func TestNativeStartLauncherPolicyCaptureBoundedPrivateAndEffectFree(t *testing.T) {
	for _, kind := range []string{"supplied", "explicit", "relative", "unclean", "control", "invalid_utf8", "oversized", "missing_node", "changed_during_capture"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_AGENT_HOST", "")
			switch kind {
			case "explicit":
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/missing runner.js")
			case "relative":
				t.Setenv("RADAR_AGENT_HOST", "PRIVATE/runner.js")
			case "unclean":
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/../runner.js")
			case "control":
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/runner\n.js")
			case "invalid_utf8":
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/\xff.js")
			case "oversized":
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/"+strings.Repeat("a", 4096))
			case "missing_node":
				t.Setenv("PATH", t.TempDir())
			case "changed_during_capture":
				w.plan.onSetup = func() { t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/new.js") }
			}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind == "supplied" || kind == "explicit" {
				if err != nil || p.capture == nil || !p.capture.launchCurrent(context.Background()) || p.RetainedBytes() < w.plan.size+p.capture.launch.retainedBytes() {
					t.Fatal("valid original launcher not captured/accounted", err)
				}
				for _, v := range []any{p, p.Preview()} {
					raw, err := json.Marshal(v)
					if err != nil || strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), p.capture.launch.node) {
						t.Fatal("private launcher selector exposed", err)
					}
				}
			} else {
				requireStartRefusal(t, err)
				if p.capture != nil {
					t.Fatal("unsafe/missing launcher selection captured")
				}
			}
			root, _ := Root()
			if _, err := os.Stat(filepath.Join(root, ".runtime")); !os.IsNotExist(err) {
				t.Fatal("capture materialized supplied runtime", err)
			}
			if guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("capture executed")
			}
		})
	}
}

func TestNativeStartLauncherActualCommandAdmissionBeforeMaterialization(t *testing.T) {
	for _, kind := range []string{"original", "changed", "removed_override", "same_resolution_path_noise"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, _ := nativeStartPlanFixture(t)
			t.Setenv("RADAR_AGENT_HOST", "/original/runner.js")
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			switch kind {
			case "changed":
				t.Setenv("RADAR_AGENT_HOST", "/replacement/runner.js")
			case "removed_override":
				t.Setenv("RADAR_AGENT_HOST", "")
			case "same_resolution_path_noise":
				t.Setenv("PATH", t.TempDir()+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			command, args, err := hostCommand(&p.capture.launch, "")
			if kind == "original" || kind == "same_resolution_path_noise" {
				if err != nil || command != p.capture.launch.node || len(args) != 1 || args[0] != p.capture.launch.override {
					t.Fatal("original actual native command changed", err)
				}
			} else {
				requireStartRefusal(t, err)
			}
			root, _ := Root()
			if _, err := os.Stat(filepath.Join(root, ".runtime")); !os.IsNotExist(err) {
				t.Fatal("changed native selection materialized replacement runtime", err)
			}
		})
	}
}

func TestNativeStartLauncherOrdinaryRelativeOverrideUnchanged(t *testing.T) {
	t.Setenv("RADAR_AGENT_HOST", "relative/runner.js")
	_, args, err := hostCommand(nil, "")
	if err != nil || len(args) != 1 || args[0] != "relative/runner.js" {
		t.Fatal("ordinary override policy changed", err)
	}
}

func TestNativeStartLauncherPolicyRecheckedAfterGuardAndPreparation(t *testing.T) {
	for _, boundary := range []string{"guard", "preparation"} {
		t.Run(boundary, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_AGENT_HOST", "/original/runner.js")
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			change := func() { t.Setenv("RADAR_AGENT_HOST", "/replacement/runner.js") }
			guards := 0
			p := prepareNativeStart(t, m, reg, func(_ context.Context, e func() error) error {
				guards++
				if boundary == "guard" {
					change()
				}
				return e()
			})
			dir, _ := instanceDir(reg.ID)
			marker := filepath.Join(dir, "accepted-workspace-effect")
			w.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				if err := os.WriteFile(marker, []byte("partial"), 0600); err != nil {
					t.Fatal(err)
				}
				change()
				return reg.Workspace, complete(ctx, reg.Workspace)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			assertNativeStartUnchanged(t, reg, before, m)
			wantCalls := int32(0)
			if boundary == "preparation" {
				wantCalls = 1
			}
			if guards != 1 || w.plan.calls.Load() != wantCalls {
				t.Fatal("wrong launcher admission boundary", guards, w.plan.calls.Load())
			}
			_, err := os.Stat(marker)
			if boundary == "preparation" && err != nil || boundary == "guard" && !os.IsNotExist(err) {
				t.Fatal("partial effects rolled back or stale guard dispatched", err)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

func TestNativeStartLauncherFinalAdmissionPreservesAcceptedIntent(t *testing.T) {
	for _, kind := range []string{"host_changed", "node_changed", "same_resolution_path_noise"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
			quoted, _ := json.Marshal(marker)
			if err := os.WriteFile(host, []byte("require('node:fs').writeFileSync("+string(quoted)+", 'launched');\n"), 0600); err != nil {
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
						if kind == "host_changed" {
							t.Setenv("RADAR_AGENT_HOST", "/replacement/runner.js")
						} else {
							path := t.TempDir()
							if kind == "node_changed" {
								if err := os.Symlink(p.capture.launch.node, filepath.Join(path, "node")); err != nil {
									t.Fatal(err)
								}
							}
							t.Setenv("PATH", path+string(os.PathListSeparator)+os.Getenv("PATH"))
						}
					}
				}
				return reg.Workspace, nil
			}
			requireStartRefusal(t, p.Execute(context.Background())) // Fixture child exits before readiness.
			if !injected {
				t.Fatal("final launcher check not reached")
			}
			_, err := os.Stat(marker)
			if kind == "same_resolution_path_noise" && err != nil || kind != "same_resolution_path_noise" && !os.IsNotExist(err) {
				t.Fatal("stale launcher executed or unchanged resolution refused", err)
			}
			current, err := load(reg.ID)
			if err != nil || !current.Desired {
				t.Fatal("late launcher refusal rolled back accepted intent", err)
			}
			if _, exists := m.retry[reg.ID]; exists {
				t.Fatal("late launcher refusal restored retry")
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}
