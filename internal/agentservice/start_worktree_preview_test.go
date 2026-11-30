package agentservice

import (
	"context"
	"path/filepath"
	"testing"

	"radar/internal/integration"
)

func TestNativeStartPlanWorktreeOriginalSnapshotAndAdmission(t *testing.T) {
	for _, kind := range []string{"original", "missing", "wrong_anchor", "changed_during_read", "underreported_combined_bytes"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			anchor := reg.Workspace.Path
			if kind == "wrong_anchor" {
				anchor = "/private/other"
			}
			original, err := integration.NewAgentStartWorktreePreview(anchor, []integration.AgentStartWorktree{{Repository: "/private/repo", Path: filepath.Join(anchor, "member"), BranchMode: integration.WorkspaceBranchNew, Branch: "fixture", Base: "HEAD", CopyFiles: []string{"private-file"}}})
			if err != nil {
				t.Fatal(err)
			}
			w.plan.worktrees = original
			if kind == "missing" {
				w.plan.worktrees = integration.AgentStartWorktreePreview{}
			}
			if kind == "changed_during_read" {
				w.plan.onWorktree = func() {
					changed := reg
					changed.Entrypoint = "private-changed"
					dir, _ := instanceDir(reg.ID)
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "underreported_combined_bytes" {
				w.plan.setup, err = integration.NewAgentStartSetupPreview(integration.AgentStartSetupHost, []integration.AgentStartSetupCommand{{Repository: "/private/repo", Path: reg.Workspace.Path, Command: "printf fixture"}})
				if err != nil {
					t.Fatal(err)
				}
				w.plan.size = w.plan.setup.RetainedBytes() + original.RetainedBytes() - 1
			}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			if kind != "original" {
				requireStartRefusal(t, err)
				if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 {
					t.Fatal("invalid worktree evidence admitted")
				}
				return
			}
			if err != nil || p.Preview().Worktrees != original || w.plan.worktreeReads.Load() != 1 {
				t.Fatal("original worktree snapshot missing", err)
			}
			w.plan.worktrees = integration.AgentStartWorktreePreview{}
			shown := p.Preview()
			entry, _ := shown.Worktrees.Worktree(0)
			entry.CopyFiles[0] = "private mutation"
			_ = p.Execute(context.Background())
			got, _ := p.Preview().Worktrees.Worktree(0)
			if guards != 1 || w.plan.calls.Load() != 0 || p.Preview().Worktrees != original || w.plan.worktreeReads.Load() != 1 || got.CopyFiles[0] != "private-file" {
				t.Fatal("denial refreshed/mutated/executed worktrees")
			}
		})
	}
}
