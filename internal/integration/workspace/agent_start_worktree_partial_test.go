package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// Only the cleanup error is injected. Git planning, branch/worktree creation,
// ordered file copying and successful cleanup use the real native executor.
type startPartialCopyRunner struct {
	Runner
	adds, removals int
	failCleanup    bool
	beforeCleanup  func()
}

func (r *startPartialCopyRunner) Run(ctx context.Context, cwd, name string, args ...string) (string, error) {
	if name == "git" && len(args) >= 2 && args[0] == "worktree" {
		switch args[1] {
		case "add":
			r.adds++
		case "remove":
			r.removals++
			if r.beforeCleanup != nil {
				r.beforeCleanup()
			}
			if r.failCleanup {
				return "", errors.New("PRIVATE-native-cleanup-failure")
			}
		}
	}
	return r.Runner.Run(ctx, cwd, name, args...)
}

func TestAgentWorkspaceStartWorktreePartialCopyNeverRestoresAdmission(t *testing.T) {
	for _, kind := range []string{"new_cleanup_succeeds", "new_cleanup_fails", "existing_checkout"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r, repo := startSetupFixture(t, []string{"printf PRIVATE-must-not-run"})
			ctx := context.Background()
			names := []string{"fixture-first-copy", "fixture-second-copy"}
			first, second := []byte("PRIVATE-first-copy"), []byte("PRIVATE-second-copy")
			policy, err := json.Marshal(map[string]any{"copy_files": names, "setup": []string{"printf PRIVATE-must-not-run"}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), policy, 0600); err != nil {
				t.Fatal(err)
			}
			for i, content := range [][]byte{first, second} {
				if err := os.WriteFile(filepath.Join(repo, names[i]), content, 0600); err != nil {
					t.Fatal(err)
				}
			}
			desired := DesiredWorkspaceWorktree{Repository: repo, BranchMode: integration.WorkspaceBranchNew, Name: "partial-copy-work", Base: "HEAD"}
			branch := BranchName(desired.Name)
			destination := filepath.Join(req.Path, WorktreeDirectoryName(repo, branch))
			options.Worktrees = append(options.Worktrees, desired)
			existing := kind == "existing_checkout"
			if existing {
				w, err := PlanWorktree(ctx, r, WorktreeOptions{Repo: repo, BranchMode: desired.BranchMode, Name: desired.Name, Base: desired.Base, Path: destination, WorkspaceRoot: req.Path})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := EnsureWorktree(ctx, r, w); err != nil {
					t.Fatal(err)
				}
				for _, name := range names {
					if err := os.Remove(filepath.Join(destination, name)); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(destination, "fixture-retained-local"), []byte("PRIVATE-local-content"), 0600); err != nil {
					t.Fatal(err)
				}
			} else if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatal("new fixture destination already exists", err)
			}
			tracked := &startPartialCopyRunner{Runner: r.Runner, failCleanup: kind == "new_cleanup_fails"}
			r.Runner = tracked
			p := captureStartSetup(t, options, req, r)
			view := p.WorktreePreview()
			w, known := view.Worktree(0)
			if !known || view.Count() != 1 || w.Path != destination || w.Existing != existing || p.SetupPreview().Commands < 1 || tracked.adds != 0 || tracked.removals != 0 {
				t.Fatal("fixture did not capture the intended unattempted native policy")
			}
			registryPath, intentPath := workspacegroup.Path(options.WorkspaceRoot), filepath.Join(req.DataDir, "workspace.json")
			read := func(path string) []byte {
				t.Helper()
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			registryBefore, intentBefore := read(registryPath), read(intentPath)
			head, err := r.Run(ctx, repo, "git", "rev-parse", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			// File contents/types are not frozen by the copy-name declaration.
			// Fail only the second native copy, after the first has taken effect.
			if err := os.Remove(filepath.Join(repo, names[1])); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(repo, names[1]), 0700); err != nil {
				t.Fatal(err)
			}
			firstCopiedBeforeCleanup := false
			tracked.beforeCleanup = func() {
				if !bytes.Equal(read(filepath.Join(destination, names[0])), first) {
					t.Fatal("cleanup was not reached after the first actual file copy")
				}
				firstCopiedBeforeCleanup = true
			}
			completed := 0
			binding, err := p.Execute(ctx, func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if err == nil || err.Error() != agentWorkspaceStartUnavailable().Error() || strings.Contains(err.Error(), "PRIVATE") || binding != (protocol.AgentWorkspaceBinding{}) || completed != 0 || len(r.commands) != 0 {
				t.Fatal("partial native copy became startup completion, setup or private error disclosure", err)
			}
			wantAdds, wantRemovals := 1, 1
			if existing {
				wantAdds, wantRemovals = 0, 0
			}
			if tracked.adds != wantAdds || tracked.removals != wantRemovals || firstCopiedBeforeCleanup == existing {
				t.Fatal("copy failure occurred in the wrong native phase", tracked.adds, tracked.removals)
			}
			actual, err := r.Run(ctx, repo, "git", "rev-parse", "--verify", "refs/heads/"+branch+"^{commit}")
			if err != nil || actual != head {
				t.Fatal("accepted branch effect was rolled back or rebound", err)
			}
			listing, err := r.Run(ctx, repo, "git", "worktree", "list", "--porcelain")
			if err != nil {
				t.Fatal(err)
			}
			retained := kind != "new_cleanup_succeeds"
			if strings.Contains(listing, "worktree "+destination+"\n") != retained {
				t.Fatal("actual Git registration does not match the cleanup outcome")
			}
			if retained {
				if !bytes.Equal(read(filepath.Join(destination, names[0])), first) {
					t.Fatal("accepted first copy was rolled back")
				}
				if _, err := os.Lstat(filepath.Join(destination, names[1])); !os.IsNotExist(err) {
					t.Fatal("failed second copy fabricated a destination", err)
				}
				if existing && !bytes.Equal(read(filepath.Join(destination, "fixture-retained-local")), []byte("PRIVATE-local-content")) {
					t.Fatal("copy failure changed unrelated existing local contents")
				}
			} else if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatal("successful native cleanup left the new worktree", err)
			}
			if !bytes.Equal(read(registryPath), registryBefore) || !bytes.Equal(read(intentPath), intentBefore) {
				t.Fatal("failed addition published a registry checkpoint or rewrote ownership")
			}
			observed := p.ObserveRegistry(ctx)
			if observed.Same(observed) {
				t.Fatal("partial Git/filesystem effects became final registry evidence")
			}
			// Inspecting/replaying the consumed capture cannot repair or overwrite
			// later external contents, repeat cleanup, or reach setup/continuation.
			if err := os.MkdirAll(destination, 0700); err != nil {
				t.Fatal(err)
			}
			later := []byte("PRIVATE-after-attempt")
			if err := os.WriteFile(filepath.Join(destination, names[0]), later, 0600); err != nil {
				t.Fatal(err)
			}
			copy := p
			requireWorkspaceStartRefusal(t, copy, ctx, func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("partial copy restored continuation")
				return nil
			})
			if p.WorktreePreview() != view || tracked.adds != wantAdds || tracked.removals != wantRemovals || len(r.commands) != 0 || !bytes.Equal(read(filepath.Join(destination, names[0])), later) || !bytes.Equal(read(registryPath), registryBefore) || !bytes.Equal(read(intentPath), intentBefore) {
				t.Fatal("consumed capture refreshed, replayed, repaired or overwrote later state")
			}
			afterListing, err := r.Run(ctx, repo, "git", "worktree", "list", "--porcelain")
			if err != nil || afterListing != listing {
				t.Fatal("replay changed native Git registration", err)
			}
			if raw, err := json.Marshal(p); err != nil || string(raw) != "{}" {
				t.Fatal("partial native authority serialized", err)
			}
		})
	}
}
