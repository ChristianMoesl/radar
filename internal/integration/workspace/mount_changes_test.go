package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"radar/internal/integration/workspace/group"
)

func TestReconcileMountConfirmationPolicy(t *testing.T) {
	withWorkspaceGOOS(t, "darwin")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	anchor, host := filepath.Join(root, "work"), filepath.Join(root, "data")
	child := filepath.Join(host, "child")
	for _, dir := range []string{anchor, child} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	shared, err := newSharedDirectory(anchor)
	if err != nil {
		t.Fatal(err)
	}
	ro := workspacegroup.SandboxMount{Path: host, ReadOnly: true}
	rw := workspacegroup.SandboxMount{Path: host}
	nested := workspacegroup.SandboxMount{Path: child, ReadOnly: true}
	type mounts = []workspacegroup.SandboxMount
	const (
		ask       = "always ask"
		skip      = "never ask"
		useConfig = "follow config"
	)
	for _, tc := range []struct {
		name, policy                      string
		before, after                     mounts
		port, provisionShared, modeChange bool
	}{
		{name: "new read-only", after: mounts{ro}, policy: ask},
		{name: "new writable", after: mounts{rw}, policy: ask},
		{name: "upgrade", before: mounts{ro}, after: mounts{rw}, modeChange: true, policy: ask},
		{name: "downgrade", before: mounts{rw}, after: mounts{ro}, modeChange: true, policy: skip},
		{name: "removal", before: mounts{ro}, policy: skip},
		{name: "multiple restrictions", before: mounts{rw, nested}, after: mounts{ro}, policy: skip},
		{name: "unmask writable parent", before: mounts{rw, nested}, after: mounts{rw}, policy: ask},
		{name: "replace path", before: mounts{rw}, after: mounts{nested}, policy: ask},
		{name: "unchanged with port", before: mounts{ro}, after: mounts{ro}, port: true, policy: useConfig},
		{name: "remove with port", before: mounts{rw}, port: true, policy: useConfig},
		{name: "downgrade with port", before: mounts{rw}, after: mounts{ro}, port: true, policy: useConfig},
		{name: "grant with port", after: mounts{ro}, port: true, policy: ask},
		{name: "managed shared directory", provisionShared: true, policy: useConfig},
		{name: "remove with managed change", before: mounts{ro}, provisionShared: true, policy: useConfig},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sb := &workspacegroup.Sandbox{Name: "fixture", Agent: "shell", Mounts: []string{anchor}, AdditionalMounts: tc.before}
			if !tc.provisionShared {
				sb.SharedDirectory = shared
				sb.Mounts = append(sb.Mounts, shared)
			}
			for _, m := range tc.before {
				sb.Mounts = append(sb.Mounts, sandboxMountArgument(m))
			}
			group := workspacegroup.Workspace{ID: workspacegroup.ID(anchor), Name: "work", Path: anchor, Sandbox: sb}
			if err := workspacegroup.Save(root, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{group}}); err != nil {
				t.Fatal(err)
			}
			runner := &sandboxPlanningRunner{sandboxName: sb.Name, mounts: sb.Mounts, exists: true}
			request := writerRequest(t, root, group)
			request.Desired.Sandbox.AdditionalMounts = nil
			for _, m := range tc.after {
				request.Desired.Sandbox.AdditionalMounts = append(request.Desired.Sandbox.AdditionalMounts, DesiredSandboxMount{Path: m.Path, ReadOnly: &m.ReadOnly})
			}
			if tc.port {
				request.Desired.Sandbox.Ports = []workspacegroup.SandboxPort{{HostPort: 3000, SandboxPort: 3000}}
			}
			for _, configured := range []bool{false, true} {
				want := tc.policy == skip || tc.policy == useConfig && configured
				request.autoConfirm = configured
				plan, err := PreviewReconcileWorkspace(context.Background(), runner, request)
				if err != nil {
					t.Fatal(err)
				}
				if got := integrationPlan(plan).AutoConfirm; got != want {
					t.Fatalf("configured %t, auto_confirm = %t, want %t: %+v", configured, got, want, plan.Changes)
				}
				if tc.modeChange {
					change := plan.Changes[0]
					if change.Action != "replace" || change.Path != host || change.ReadOnly == nil || *change.ReadOnly != tc.after[0].ReadOnly {
						t.Fatalf("mode change not disclosed: %+v", plan.Changes)
					}
				}
			}
		})
	}
}

func TestRequestedMountCanonicalDirectory(t *testing.T) {
	host := t.TempDir()
	canonical, err := filepath.EvalSymlinks(host)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(host, alias); err != nil {
		t.Fatal(err)
	}
	mounts, err := normalizeDesiredSandboxMounts([]DesiredSandboxMount{{Path: alias}})
	if err != nil || len(mounts) != 1 || mounts[0].Path != canonical || !mounts[0].ReadOnly {
		t.Fatal("expected read-only physical directory", mounts, err)
	}
	file := filepath.Join(host, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, request := range [][]DesiredSandboxMount{
		{{Path: alias}, {Path: host}}, {{Path: file}}, {{Path: "relative"}}, {{Path: filepath.Join(host, "missing")}},
	} {
		if _, err := normalizeDesiredSandboxMounts(request); err == nil {
			t.Fatalf("accepted invalid request %+v", request)
		}
	}
}
