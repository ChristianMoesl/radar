package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// Real native planning/registration/worktree preparation, with only repository
// setup intercepted. No fixture command or external sandbox is launched.
type startSetupRunner struct {
	Runner
	commands    []string
	directories []string
	afterSetup  func()
}

func (r *startSetupRunner) Run(ctx context.Context, cwd, name string, args ...string) (string, error) {
	if name == "sh" && len(args) == 2 && args[0] == "-lc" {
		r.commands = append(r.commands, args[1])
		r.directories = append(r.directories, cwd)
		if r.afterSetup != nil {
			r.afterSetup()
		}
		return "", nil
	}
	return r.Runner.Run(ctx, cwd, name, args...)
}
func writeStartSetup(t *testing.T, repo string, commands []string) {
	t.Helper()
	raw, err := json.Marshal(commands)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), append([]byte("setup: "), raw...), 0600); err != nil {
		t.Fatal(err)
	}
}
func startSetupFixture(t *testing.T, commands []string) (*CreateOptions, integration.AgentWorkspaceRequest, *startSetupRunner, string) {
	t.Helper()
	options, req, _ := agentWorkspaceFixture(t)
	options.Sandbox = false
	// Git records physical checkout paths. Use the same physical workspace
	// parent before provisioning, including macOS's /var -> /private/var alias,
	// so native existing-checkout containment compares the same root spelling.
	parent, err := filepath.EvalSymlinks(filepath.Dir(options.WorkspaceRoot))
	if err != nil {
		t.Fatal(err)
	}
	options.WorkspaceRoot = filepath.Join(parent, filepath.Base(options.WorkspaceRoot))
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initRepository(t, context.Background(), repo)
	writeStartSetup(t, repo, commands)
	options.Worktrees = []DesiredWorkspaceWorktree{{Repository: repo, BranchMode: integration.WorkspaceBranchNew, Name: "fixture-work", Base: "HEAD"}}
	runner := &startSetupRunner{Runner: ExecRunner{}}
	binding, _, err := prepareAgentWorkspace(context.Background(), runner, options, req, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := workspacegroup.Update(options.WorkspaceRoot, func(registry *workspacegroup.Registry) error {
		for i := range registry.Workspaces {
			for j := range registry.Workspaces[i].Members {
				registry.Workspaces[i].Members[j].SetupScheduled = false
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	req.Path, req.Expected = binding.Path, &binding
	runner.commands = nil
	runner.directories = nil
	return &options, req, runner, repo
}
func captureStartSetup(t *testing.T, options *CreateOptions, req integration.AgentWorkspaceRequest, r *startSetupRunner) agentWorkspaceStartPlan {
	t.Helper()
	p, err := captureAgentWorkspaceStart(context.Background(), r, func() (CreateOptions, error) { return *options, nil }, req)
	if err != nil {
		t.Fatal(err)
	}
	return p.(agentWorkspaceStartPlan)
}
func TestAgentWorkspaceStartSetupRejectsChangedEffectiveCommands(t *testing.T) {
	original := []string{"printf original-first", "printf original-second"}
	for _, kind := range []string{"same_count", "reordered", "removed", "invalid", "unreadable", "after_first_command", "after_last_command"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r, repo := startSetupFixture(t, original)
			p := captureStartSetup(t, options, req, r)
			switch kind {
			case "same_count":
				writeStartSetup(t, repo, []string{"printf private-replacement", "printf original-second"})
			case "reordered":
				writeStartSetup(t, repo, []string{original[1], original[0]})
			case "removed":
				writeStartSetup(t, repo, nil)
			case "invalid":
				if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte("setup: ["), 0600); err != nil {
					t.Fatal(err)
				}
			case "unreadable":
				if err := os.Remove(filepath.Join(repo, ".radar.yaml")); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(repo, ".radar.yaml"), 0700); err != nil {
					t.Fatal(err)
				}
			case "after_first_command":
				r.afterSetup = func() { writeStartSetup(t, repo, []string{original[0], "printf private-late-replacement"}) }
			case "after_last_command":
				r.afterSetup = func() {
					if len(r.commands) == len(original) {
						writeStartSetup(t, repo, []string{"printf private-after-last"})
					}
				}
			}
			completes := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completes++; return nil })
			if err == nil || err.Error() != agentWorkspaceStartUnavailable().Error() || binding != (protocol.AgentWorkspaceBinding{}) || completes != 0 {
				t.Fatal("changed setup was admitted or leaked private failure", err, binding, completes)
			}
			var want []string
			if kind == "after_first_command" {
				want = original[:1]
			}
			if kind == "after_last_command" {
				want = original
			}
			if !reflect.DeepEqual(r.commands, want) {
				t.Fatal("changed or undisclosed setup executed", r.commands)
			}
			before := len(r.commands)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("failed setup restored admission")
				return nil
			})
			if len(r.commands) != before {
				t.Fatal("setup replayed")
			}
		})
	}
}
func TestAgentWorkspaceStartSetupStablePolicyKeepsOriginalNativeCompletion(t *testing.T) {
	original := []string{"printf original-first", "printf original-second"}
	options, req, r, repo := startSetupFixture(t, original)
	p := captureStartSetup(t, options, req, r)
	// Effective command content/order, not YAML formatting or unrelated settings.
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte("# formatting only\nsetup:\n  - printf original-first\n  - printf original-second\nmodel: fixture-model\n"), 0600); err != nil {
		t.Fatal(err)
	}
	completes := 0
	binding, err := p.Execute(context.Background(), func(ctx context.Context, b protocol.AgentWorkspaceBinding) error {
		completes++
		assertAgentPreparationAdmissionHeld(t, options.WorkspaceRoot, b)
		return nil
	})
	if err != nil || binding != *req.Expected || completes != 1 || !reflect.DeepEqual(r.commands, original) {
		t.Fatal("stable setup lost native execution/completion", err, binding, completes, r.commands)
	}
	raw, err := json.Marshal(p)
	if err != nil || string(raw) != "{}" || strings.Contains(string(raw), original[0]) {
		t.Fatal("private policy serialized", string(raw), err)
	}
	for _, value := range []any{p.capture.native.plan, integrationPlan(p.capture.native.plan)} {
		raw, err := json.Marshal(value)
		if err != nil || strings.Contains(string(raw), original[0]) || strings.Contains(string(raw), original[1]) {
			t.Fatal("native/public reconciliation projection exposed setup commands", string(raw), err)
		}
	}
}

func TestAgentWorkspaceStartSetupBoundedPolicyReadAndImmutableCommands(t *testing.T) {
	for _, kind := range []string{"stable", "empty_absent", "empty_added", "changed", "reordered", "missing", "invalid", "oversized", "symlink", "fifo", "directory", "cancelled", "absolute_expired", "not_retained", "missing_member", "duplicate_member"} {
		t.Run(kind, func(t *testing.T) {
			repo, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			original := []string{"printf private-original-first", "printf private-original-second"}
			writeStartSetup(t, repo, original)
			policy := workspaceStartSetupPolicy{Repository: repo, Path: "member", Commands: append([]string(nil), original...)}
			plan := ReconcileWorkspacePlan{retainedAgentStartup: true, setup: []workspaceStartSetupPolicy{policy}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var readCtx context.Context = ctx
			path := filepath.Join(repo, ".radar.yaml")
			switch kind {
			case "empty_absent", "empty_added":
				plan.setup[0].Commands = nil
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if kind == "empty_added" {
					writeStartSetup(t, repo, original)
				}
			case "changed":
				writeStartSetup(t, repo, []string{"private-changed", original[1]})
			case "reordered":
				writeStartSetup(t, repo, []string{original[1], original[0]})
			case "missing":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "invalid":
				if err := os.WriteFile(path, []byte("setup: ["), 0600); err != nil {
					t.Fatal(err)
				}
			case "oversized":
				writeStartSetup(t, repo, []string{strings.Repeat("private", diagnosticRepositoryLimit)})
			case "symlink", "fifo", "directory":
				if err := os.Rename(path, path+".original"); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "symlink":
					err = os.Symlink(path+".original", path)
				case "fifo":
					err = unix.Mkfifo(path, 0600)
				case "directory":
					err = os.Mkdir(path, 0700)
				}
				if err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				cancel()
			case "absolute_expired":
				readCtx = delayedRepositoryPolicyDeadline{Context: ctx, deadline: time.Now().Add(-time.Second)}
			case "not_retained":
				plan.retainedAgentStartup = false
			case "missing_member":
				plan.setup[0].Path = "other"
			case "duplicate_member":
				plan.setup = append(plan.setup, policy)
			}
			commands, err := retainedWorkspaceStartSetup(readCtx, plan, repo, "member")
			if kind == "stable" || kind == "empty_absent" {
				if err != nil || !reflect.DeepEqual(commands, plan.setup[0].Commands) {
					t.Fatal("stable policy unavailable", err)
				}
				if len(commands) > 0 {
					commands[0] = "private-caller-mutation"
					again, err := retainedWorkspaceStartSetup(ctx, plan, repo, "member")
					if err != nil || !reflect.DeepEqual(again, original) {
						t.Fatal("returned commands mutated authority", again, err)
					}
				}
			} else if err == nil || err.Error() != agentWorkspaceStartUnavailable().Error() || commands != nil {
				t.Fatal("unsafe policy accepted or private details leaked", commands, err)
			}
		})
	}
}
