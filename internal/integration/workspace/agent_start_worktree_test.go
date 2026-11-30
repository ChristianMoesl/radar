package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentWorkspaceStartWorktreeOriginalNativeAdditionAndCopy(t *testing.T) {
	for _, kind := range []string{"new", "existing_branch", "reuse_checkout", "changed_policy", "copy_failure"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r, repo := startSetupFixture(t, nil)
			names := []string{"private-fixture-copy", "private-fixture-copy"}
			raw, _ := json.Marshal(names)
			if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), append([]byte("copy_files: "), raw...), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, names[0]), []byte("private fixture bytes"), 0600); err != nil {
				t.Fatal(err)
			}
			desired := DesiredWorkspaceWorktree{Repository: repo, BranchMode: integration.WorkspaceBranchNew, Name: "additional-work", Base: "HEAD"}
			branch := BranchName(desired.Name)
			destination := filepath.Join(req.Path, WorktreeDirectoryName(repo, branch))
			if kind == "existing_branch" {
				if _, err := r.Run(context.Background(), repo, "git", "branch", branch); err != nil {
					t.Fatal(err)
				}
				desired.BranchMode, desired.Branch, desired.Name, desired.Base = integration.WorkspaceBranchExisting, branch, "", ""
			}
			if kind == "reuse_checkout" {
				plan, err := PlanWorktree(context.Background(), r, WorktreeOptions{Repo: repo, BranchMode: integration.WorkspaceBranchNew, Name: desired.Name, Base: "HEAD", Path: destination, WorkspaceRoot: req.Path})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := EnsureWorktree(context.Background(), r, plan); err != nil {
					t.Fatal(err)
				}
			}
			options.Worktrees = append(options.Worktrees, desired)
			p := captureStartSetup(t, options, req, r)
			view := p.WorktreePreview()
			w, ok := view.Worktree(0)
			if !ok || view.Count() != 1 || !view.ValidFor(*req.Expected) || w.Repository != repo || w.Path != destination || w.Branch != branch || w.BranchMode != desired.BranchMode || w.Base != desired.Base || w.Existing != (kind == "reuse_checkout") || !reflect.DeepEqual(w.CopyFiles, names) {
				t.Fatal("lost original exact request", w)
			}
			if kind != "reuse_checkout" {
				if _, err := os.Stat(destination); !os.IsNotExist(err) {
					t.Fatal("capture created destination")
				}
			}
			raw, _ = json.Marshal(view)
			if string(raw) != "{}" {
				t.Fatal("private worktree disclosure serialized")
			}
			if kind == "changed_policy" {
				if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte("copy_files: [private-replacement]"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "copy_failure" {
				if err := os.Remove(filepath.Join(repo, names[0])); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(repo, names[0]), 0700); err != nil {
					t.Fatal(err)
				}
			}
			completed := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if kind == "changed_policy" || kind == "copy_failure" {
				if err == nil || binding != (protocol.AgentWorkspaceBinding{}) || completed != 0 {
					t.Fatal("failed worktree preparation completed startup")
				}
				if kind == "changed_policy" {
					if _, err := os.Stat(destination); !os.IsNotExist(err) {
						t.Fatal("changed policy created destination")
					}
				}
				if kind == "copy_failure" {
					if _, err := r.Run(context.Background(), repo, "git", "show-ref", "--verify", "refs/heads/"+branch); err != nil {
						t.Fatal("native partial branch effect unexpectedly absent", err)
					}
				}
			} else {
				if err != nil || completed != 1 || binding != *req.Expected {
					t.Fatal("native worktree preparation failed", err)
				}
				content, err := os.ReadFile(filepath.Join(w.Path, names[0]))
				if err != nil || string(content) != "private fixture bytes" {
					t.Fatal("native configured copy differs", err)
				}
				actual, err := r.Run(context.Background(), w.Path, "git", "branch", "--show-current")
				if err != nil || actual != branch {
					t.Fatal("wrong native branch", actual, err)
				}
			}
			if p.WorktreePreview() != view {
				t.Fatal("effects refreshed original request")
			}
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("worktree replay completed")
				return nil
			})
		})
	}
}

func TestAgentWorkspaceStartWorktreeKnownEmptyPrivatePlanAndNoRemovals(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	view := p.WorktreePreview()
	calls := len(r.calls)
	if !view.ValidFor(*req.Expected) || view.Count() != 0 || p.RetainedBytes() < view.RetainedBytes() {
		t.Fatal("lost known empty")
	}
	plan := p.capture.native.plan
	plan.Changes = []WorkspaceChange{{Action: "remove", Resource: "worktree", Path: "/private/not-authority"}}
	if got := workspaceStartWorktreePreview(plan); !got.ValidFor(*req.Expected) || got.Count() != 0 || len(r.calls) != calls {
		t.Fatal("generic changes became worktree authority")
	}
	plan.removals = []reconcileRemoval{{member: workspacegroup.Member{Path: "/private/member"}, deleteBranch: true}}
	if workspaceStartWorktreePreview(plan).ValidFor(*req.Expected) {
		t.Fatal("unexpected removal silently omitted")
	}
	plan.removals = nil
	plan.additions = []reconcileAddition{
		{plan: WorktreePlan{Repo: "/private/repo", Path: filepath.Join(req.Path, "second"), BranchMode: integration.WorkspaceBranchNew, Branch: "second", Base: "HEAD", RepoConfig: RepoConfig{CopyFiles: []string{"nested/second", "first"}}}},
		{plan: WorktreePlan{Repo: "/private/repo", Path: filepath.Join(req.Path, "first"), BranchMode: integration.WorkspaceBranchExisting, Branch: "first", Existing: true}},
	}
	ordered := workspaceStartWorktreePreview(plan)
	first, _ := ordered.Worktree(0)
	second, _ := ordered.Worktree(1)
	plan.additions[0].plan.RepoConfig.CopyFiles[0] = "changed"
	if !ordered.ValidFor(*req.Expected) || ordered.Count() != 2 || first.Branch != "second" || second.Branch != "first" || !second.Existing || first.CopyFiles[0] != "nested/second" || len(r.calls) != calls {
		t.Fatal("projection reordered, refreshed or aliased original private additions")
	}
	if original, _ := ordered.Worktree(0); original.CopyFiles[0] != "nested/second" {
		t.Fatal("native policy mutation changed original disclosure")
	}
	var zero agentWorkspaceStartPlan
	if zero.WorktreePreview().ValidFor(*req.Expected) {
		t.Fatal("zero plan claimed known empty")
	}
}
