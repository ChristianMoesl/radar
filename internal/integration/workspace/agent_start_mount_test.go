package workspace

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/protocol"
)

func TestAgentWorkspaceStartMountPreviewOriginalOrderedAccess(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(map[bool]string{false: "original_execution", true: "changed_options_refused"}[changed], func(t *testing.T) {
			options, req, r := workspaceStartPlanFixture(t)
			readonly := t.TempDir()
			writable := t.TempDir()
			options.AdditionalSandboxMounts = []string{readonly + ":ro", writable}
			before := workspaceStartEffects(r)
			p := mustWorkspaceStartPlan(t, options, req, r)
			view := p.MountPreview()
			ordered, err := sandboxPrimaryMounts(p.capture.native.plan.group.Path, p.capture.native.plan.group.Sandbox.Mounts)
			if err != nil || view.Count() != len(ordered) || !view.ValidFor(*req.Expected) || p.RetainedBytes() < 64*1024+view.RetainedBytes() {
				t.Fatal("missing original ordered/budgeted mounts", err)
			}
			sawRO, sawRW := false, false
			for i, arg := range ordered {
				got, ok := view.Mount(i)
				if !ok || got.Path != strings.TrimSuffix(arg, ":ro") || got.ReadOnly != strings.HasSuffix(arg, ":ro") {
					t.Fatal("not exact native execution order/access", i)
				}
				sawRO = sawRO || got.Path == readonly && got.ReadOnly
				sawRW = sawRW || got.Path == writable && !got.ReadOnly
			}
			if !sawRO || !sawRW {
				t.Fatal("lost read-only/writable effects")
			}
			assertWorkspaceStartNoEffects(t, r, before)
			calls := len(r.calls)
			p.capture.native.plan.Changes = append([]WorkspaceChange(nil), p.capture.native.plan.Changes...)
			got, _ := view.Mount(0)
			got.Path = "/private/caller-change"
			got.ReadOnly = true
			if p.MountPreview() != view || len(r.calls) != calls {
				t.Fatal("inspection read/rebound original mounts")
			}
			raw, _ := json.Marshal(view)
			if string(raw) != "{}" {
				t.Fatal("private mounts serialized", string(raw))
			}
			completed := 0
			if changed {
				options.AdditionalSandboxMounts = []string{writable + ":ro"}
			}
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if changed {
				if err == nil || binding != (protocol.AgentWorkspaceBinding{}) || completed != 0 {
					t.Fatal("changed mounts adopted")
				}
				assertWorkspaceStartNoEffects(t, r, before)
			} else {
				if err != nil || binding != *req.Expected || completed != 1 {
					t.Fatal("original native effects failed", err)
				}
				var actual []string
				for _, call := range r.calls[calls:] {
					if call.name == "sbx" && len(call.args) > 0 && call.args[0] == "create" {
						actual = sandboxCreateMountArgs(call.args)
					}
				}
				if len(actual) != view.Count() {
					t.Fatal("new runtime did not use disclosed mounts", actual)
				}
				for i, arg := range actual {
					mount, _ := view.Mount(i)
					if arg != mount.Path+map[bool]string{true: ":ro", false: ""}[mount.ReadOnly] {
						t.Fatal("runtime created with different mount/access")
					}
				}
			}
			calls = len(r.calls)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("mount snapshot restored admission")
				return nil
			})
			if p.MountPreview() != view || len(r.calls) != calls {
				t.Fatal("refusal refreshed/executed mounts")
			}
		})
	}
}
func TestAgentWorkspaceStartMountPreviewUsesPrivateEffectiveSet(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	plan := p.capture.native.plan
	// Use the existing ordering over an ancestor plus a more-specific read-only
	// binding; all effective mounts are disclosed even without public changes.
	plan.group.Sandbox.Mounts = []string{filepath.Dir(plan.group.Path), plan.group.Path + "/readonly:ro"}
	plan.Changes = []WorkspaceChange{{Action: "private", Resource: "sandbox_mount", Path: "/not-authority"}}
	view, err := workspaceStartMountPreview(plan)
	if err != nil || view.Count() != 3 || !view.ValidFor(*req.Expected) {
		t.Fatal("lost primary/ancestor/readonly effective bindings", err)
	}
	first, _ := view.Mount(0)
	if first.Path != plan.group.Path || first.ReadOnly {
		t.Fatal("primary ordering changed")
	}
	for i := 0; i < view.Count(); i++ {
		m, _ := view.Mount(i)
		if m.Path == "/not-authority" {
			t.Fatal("display changes became mount authority")
		}
	}
	for _, unsafe := range [][]string{{"relative"}, {plan.group.Path + ":ro"}, {plan.group.Path, "/host:/guest"}, {plan.group.Path, "/duplicate", "/duplicate:ro"}} {
		plan.group.Sandbox.Mounts = unsafe
		if _, err := workspaceStartMountPreview(plan); err == nil {
			t.Fatal("ambiguous/unsafe native mount projection admitted")
		}
	}
}
func TestAgentWorkspaceStartMountPreviewLocalHasNoProviderIO(t *testing.T) {
	view, err := workspaceStartMountPreview(ReconcileWorkspacePlan{})
	if err != nil || view.Count() != 0 || !view.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) {
		t.Fatal("local mount projection has sandbox evidence")
	}
	options, req, runner := agentWorkspaceFixture(t)
	options.Sandbox = false
	binding, _, err := prepareAgentWorkspace(context.Background(), runner, options, req, true)
	if err != nil {
		t.Fatal(err)
	}
	req.Expected, req.Path = &binding, binding.Path
	before := len(runner.calls)
	p := mustWorkspaceStartPlan(t, &options, req, runner)
	if p.MountPreview().Count() != 0 || !p.MountPreview().ValidFor(binding) || len(runner.calls) != before {
		t.Fatal("local native capture observed sandbox provider or disclosed mounts")
	}
}
