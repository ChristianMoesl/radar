package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentWorkspaceStartSharedDirectoryOriginalNativePreparation(t *testing.T) {
	for _, kind := range []string{"existing", "missing_child", "missing_parent", "wrong_mode", "symlink", "file", "partial_readiness_failure", "registry_drift"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv(hostTempDirEnv, t.TempDir())
			options, req, r := workspaceStartPlanFixture(t)
			registry, err := workspacegroup.Load(options.WorkspaceRoot)
			if err != nil {
				t.Fatal(err)
			}
			path := registry.Workspaces[0].Sandbox.SharedDirectory
			parent := filepath.Dir(path)
			missing := kind == "missing_child" || kind == "missing_parent" || kind == "partial_readiness_failure"
			if missing {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "missing_parent" || kind == "partial_readiness_failure" {
				if err := os.Remove(parent); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "partial_readiness_failure" {
				if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
					reg.Workspaces[0].Sandbox.ReadyCommand = []string{"private-ready"}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			before := workspaceStartEffects(r)
			p := mustWorkspaceStartPlan(t, options, req, r)
			view := p.SharedDirectoryPreview()
			got, known := view.Directory()
			if !known || !view.ValidFor(*req.Expected) || got != (integration.AgentStartSharedDirectory{Effect: integration.AgentStartSharedDirectoryEnsurePrivate, Path: path, Parent: parent, Mode: 0o700}) || p.RetainedBytes() < view.RetainedBytes() {
				t.Fatal("lost original exact private-directory policy", got)
			}
			assertWorkspaceStartNoEffects(t, r, before)
			if missing {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("capture created shared directory")
				}
			}
			switch kind {
			case "wrong_mode":
				if err := os.Chmod(path, 0o755); err != nil {
					t.Fatal(err)
				}
			case "symlink", "file":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if kind == "symlink" {
					err = os.Symlink(t.TempDir(), path)
				} else {
					err = os.WriteFile(path, []byte("private conflicting content"), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
			case "partial_readiness_failure":
				r.failReady = req.Expected.Sandbox
			case "registry_drift":
				if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
					reg.Workspaces[0].Sandbox.SharedDirectory = filepath.Join(t.TempDir(), workspacegroup.SharedDirectoryParent, req.Expected.ID)
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			completed := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			success := kind == "existing" || kind == "missing_child" || kind == "missing_parent"
			if success {
				if err != nil || binding != *req.Expected || completed != 1 {
					t.Fatal("native shared preparation failed", err)
				}
			} else if err == nil || binding != (protocol.AgentWorkspaceBinding{}) || completed != 0 || err.Error() != agentWorkspaceStartUnavailable().Error() {
				t.Fatal("unsafe/partial preparation completed startup or leaked", err)
			}
			if success || kind == "partial_readiness_failure" {
				for _, target := range []string{parent, path} {
					info, err := os.Lstat(target)
					if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
						t.Fatal("native private directory not ensured", target, err)
					}
				}
			}
			if kind == "wrong_mode" {
				info, err := os.Lstat(path)
				if err != nil || info.Mode().Perm() != 0o755 {
					t.Fatal("policy promised permission repair", err)
				}
			}
			calls := len(r.calls)
			if p.SharedDirectoryPreview() != view {
				t.Fatal("execution refreshed original")
			}
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("shared policy replayed")
				return nil
			})
			if p.SharedDirectoryPreview() != view || len(r.calls) != calls {
				t.Fatal("replay refreshed/executed")
			}
			raw, _ := json.Marshal(view)
			if string(raw) != "{}" {
				t.Fatal("private shared policy serialized")
			}
		})
	}
}

func TestAgentWorkspaceStartSharedDirectoryOriginalNotDisplayOrProbe(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	plan := p.capture.native.plan
	want, _ := p.SharedDirectoryPreview().Directory()
	plan.Changes = []WorkspaceChange{{Action: "private-not-authority", Resource: "sandbox_mount", Path: "/private/other"}}
	calls := len(r.calls)
	got, _ := workspaceStartSharedDirectoryPreview(plan).Directory()
	if got != want || len(r.calls) != calls {
		t.Fatal("display became policy authority")
	}
	// The native provider, not core integration metadata, owns this identity
	// rule. Do not weaken it to satisfy the concrete-import architecture gate.
	for _, path := range []string{
		filepath.Join("/private/exchange", "wrong-parent", req.Expected.ID),
		filepath.Join("/private/exchange", workspacegroup.SharedDirectoryParent, workspacegroup.ID("/private/other")),
	} {
		bad := plan
		sandbox := *plan.group.Sandbox
		sandbox.SharedDirectory = path
		bad.group.Sandbox = &sandbox
		if workspaceStartSharedDirectoryPreview(bad).ValidFor(*req.Expected) {
			t.Fatal("native provider admitted wrong shared ownership")
		}
	}
	var zero agentWorkspaceStartPlan
	if zero.SharedDirectoryPreview().ValidFor(*req.Expected) {
		t.Fatal("zero capture claimed known none")
	}
	plan.group.Path = "relative"
	if workspaceStartSharedDirectoryPreview(plan).ValidFor(*req.Expected) {
		t.Fatal("invalid anchor admitted")
	}
	localOptions, localReq, localRunner, _ := startSetupFixture(t, nil)
	local := captureStartSetup(t, localOptions, localReq, localRunner)
	known, ok := local.SharedDirectoryPreview().Directory()
	if !ok || !local.SharedDirectoryPreview().ValidFor(*localReq.Expected) || known != (integration.AgentStartSharedDirectory{Effect: integration.AgentStartSharedDirectoryNone}) {
		t.Fatal("local policy invented shared effects")
	}
}
