package workspace_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"radar/internal/cleanup"
	"radar/internal/integration"
	gitsource "radar/internal/integration/git"
	"radar/internal/integration/obsidian"
	"radar/internal/integration/sbx"
	"radar/internal/integration/tmux"
	"radar/internal/integration/workspace"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
	"radar/internal/taskdb"
	"radar/internal/workspacelease"
)

// Run all four real providers in one Service execution. Only tmux/SBX's native
// transport is offline; Git, rooted anchor deletion, registry and note archival
// are real. Pause at a command boundary, not a stand-in cleanup provider.
type bundleOverlapFixture struct {
	ctx                    context.Context
	home, root, repo, path string
	group                  workspacegroup.Workspace
	other                  workspacegroup.Workspace
	preview                protocol.CleanupPreview
	bin                    string
	resume                 func()
}

func newBundleOverlapFixture(t *testing.T, phase string) *bundleOverlapFixture {
	t.Helper()
	root, owner, other, _ := sandboxOverlapFixture(t, true)
	f := &bundleOverlapFixture{ctx: context.Background(), root: root, home: filepath.Dir(root), group: owner}
	f.repo = filepath.Join(f.home, "repo")
	f.path = filepath.Join(owner.Path, "repo--feature")
	for _, args := range [][]string{{"init", "-b", "main", f.repo}, {"-C", f.repo, "config", "user.name", "Radar Test"}, {"-C", f.repo, "config", "user.email", "radar@example.test"}, {"-C", f.repo, "commit", "--allow-empty", "-m", "initial"}, {"-C", f.repo, "worktree", "add", "-b", "feature", f.path}} {
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git fixture %v: %v: %s", args, err, output)
		}
	}
	f.group.Members = []workspacegroup.Member{{Repository: f.repo, Path: f.path, Branch: "feature"}}
	t.Setenv("RADAR_AGENT_ROOT", filepath.Join(f.home, "agents"))
	t.Setenv("RADAR_SOCKET", filepath.Join(f.home, "run", "radar.sock"))
	t.Setenv("RADAR_STATE", filepath.Join(f.home, "state.db"))
	vault := filepath.Join(f.home, "vault")
	if err := os.Mkdir(vault, 0700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf("workspace: {root_dir: %q, cleanup: {disposable_entries: [scratch]}}\nobsidian: {vault_path: %q}\nlinking_mark_prefixes: [ABC]\n", f.root, vault)
	if err := os.WriteFile(filepath.Join(f.home, "config", "radar", "config.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	author := obsidian.NewSourceAt(vault)
	if _, err := author.Create(f.ctx, "Cleanup"); err != nil {
		t.Fatal(err)
	}
	collected := author.Collect(f.ctx, integration.CollectRequest{})
	if !collected.Complete || len(collected.Observations) != 1 {
		t.Fatal("note fixture collection", collected)
	}
	ref := collected.Observations[0].Ref
	f.group.NotePath, f.group.NoteLinkingKey = ref.Metadata["note_path"], ref.ID
	f.group.SessionName = "cleanup-session"
	f.group.Sandbox = &workspacegroup.Sandbox{Name: "cleanup-sandbox", Agent: "shell", Mounts: []string{f.group.Path}}
	if err := workspacegroup.Save(f.root, workspacegroup.Registry{Workspaces: []workspacegroup.Workspace{f.group, other}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.group.Path, "notes.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.group.NotePath, filepath.Join(f.group.Path, "notes.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := author.SetLifecycle(f.ctx, ref, "done", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(f.group.Path, "scratch"), 0700); err != nil {
		t.Fatal(err)
	}
	other.Sandbox.Name = "unrelated-sandbox"
	if err := workspacegroup.Update(f.root, func(r *workspacegroup.Registry) error {
		for i := range r.Workspaces {
			if r.Workspaces[i].ID == other.ID {
				r.Workspaces[i] = other
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	anchor, err := (workspace.Source{}).PreviewCleanup(f.ctx, integration.CleanupPreviewRequest{Task: protocol.Task{SourceRefs: []protocol.SourceRef{{Source: "workspace", Kind: "workspace", ID: "workspace:" + f.group.ID}}}, Mode: integration.CleanupConfirmed})
	if err != nil || len(anchor) != 1 {
		t.Fatal("anchor preview", anchor, err)
	}
	members, err := (gitsource.Source{}).PreviewCleanup(f.ctx, integration.CleanupPreviewRequest{Task: protocol.Task{SourceRefs: []protocol.SourceRef{{Source: "git", Kind: "worktree", ID: "git:worktree:" + f.path, Path: f.path, Repo: f.repo, Branch: "feature", WorkspaceID: f.group.ID}}}, Mode: integration.CleanupConfirmed})
	if err != nil || len(members) != 1 {
		t.Fatal("member preview", members, err)
	}
	preview := protocol.CleanupPreview{Targets: []protocol.CleanupTarget{
		{Source: "tmux", Kind: "session", ResourceID: "$7", Title: f.group.SessionName, SourceRefID: "tmux:session:12:34:$7", Path: f.group.Path, WorkspaceID: f.group.ID},
		{Source: "sbx", Kind: "sandbox", ResourceID: f.group.Sandbox.Name, Path: f.group.Path, WorkspaceID: f.group.ID, Operation: map[string]string{"session_name": f.group.SessionName, "sandbox_name": f.group.Sandbox.Name, "runtime_id": "lifetime-1"}},
		members[0], anchor[0],
	}}
	bin := t.TempDir()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	common := fmt.Sprintf(`fixture=%q
phase=%q
pause() {
 if [ ! -e "$fixture/entered" ]; then
  touch "$fixture/entered"
  while [ ! -e "$fixture/resume" ]; do sleep 0.01; done
 fi
 [ ! -e "$fixture/fail" ] || exit 23
}
`, bin, phase)
	scripts := map[string]string{
		"tmux": `printf 'tmux %s\n' "$*" >> "$fixture/calls"
case "$1" in
display-message)
 if [ -e "$fixture/tmux-removed" ]; then printf '12::\n'
 elif [ "$5" = '#{session_name}' ]; then printf 'cleanup-session\n'
 else printf '12:34:$7\n'; fi ;;
kill-session)
 [ "$phase" != tmux ] || pause
 touch "$fixture/tmux-removed" ;;
*) exit 99 ;;
esac
`,
		"sbx": fmt.Sprintf(`[ "$1" = --no-input ] || exit 98
shift
printf 'sbx %%s\n' "$*" >> "$fixture/calls"
case "$1" in
ls)
 if [ -e "$fixture/sbx-removed" ]; then printf '[]'
 else printf '%%s' '[{"id":"lifetime-1","name":%q,"status":"running","workspaces":[%q]}]'; fi ;;
rm)
 [ "$phase" != sbx ] || pause
 touch "$fixture/sbx-removed" ;;
*) exit 99 ;;
esac
`, f.group.Sandbox.Name, f.group.Path),
		"git": fmt.Sprintf(`printf 'git %%s\n' "$*" >> "$fixture/calls"
case "$phase:$*" in
git:*'worktree remove '*) pause ;;
observation:'worktree list --porcelain -z') pause ;;
esac
exec %q "$@"
`, realGit),
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+common+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var once sync.Once
	resume := func() { once.Do(func() { _ = os.WriteFile(filepath.Join(bin, "resume"), nil, 0600) }) }
	t.Cleanup(resume)
	f.other, f.preview, f.bin, f.resume = other, preview, bin, resume
	return f
}

type bundleOutcome struct {
	result protocol.CleanupResult
	err    error
}

func (f *bundleOverlapFixture) start(t *testing.T) <-chan bundleOutcome {
	t.Helper()
	finished, done := make(chan bundleOutcome, 1), make(chan struct{})
	go func() {
		defer close(done)
		result, err := cleanup.New([]integration.CleanupProvider{tmux.Source{}, sbx.NewSource(), gitsource.Source{}, workspace.Source{}}).Execute(f.ctx, f.preview, cleanup.ExecuteOptions{Mode: integration.CleanupConfirmed})
		finished <- bundleOutcome{result, err}
	}()
	t.Cleanup(func() { f.resume(); <-done })
	deadline := time.After(8 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(f.bin, "entered")); err == nil {
			return finished
		}
		select {
		case got := <-finished:
			t.Fatal("whole bundle did not reach actual native boundary", got.err)
		case <-deadline:
			t.Fatal("whole bundle did not reach actual native boundary")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func (f *bundleOverlapFixture) activate(t *testing.T, selected workspacegroup.Workspace, live bool, entry string) (*recoverySandboxRunner, error) {
	t.Helper()
	runner := &recoverySandboxRunner{}
	if live {
		runner.sessions = map[string]string{selected.SessionName: "$9"}
	}
	finished, done := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(done)
		var err error
		if entry == "open" {
			_, err = workspace.OpenRegisteredWorkspace(f.ctx, runner, selected.Path, true)
		} else {
			_, err = workspace.Create(f.ctx, runner, workspace.CreateOptions{WorkspaceRoot: f.root, TaskLinkingKey: selected.NoteKey(), Switch: true})
		}
		finished <- err
	}()
	t.Cleanup(func() { f.resume(); <-done })
	select {
	case err := <-finished:
		return runner, err
	case <-time.After(3 * time.Second):
		f.resume()
		<-done
		t.Fatal("activation waited for paused complete cleanup bundle")
		return nil, nil
	}
}

func TestWholeCleanupBundleAllowsUnrelatedActivation(t *testing.T) {
	for _, phase := range []string{"tmux", "sbx", "git", "observation"} {
		for _, live := range []bool{false, true} {
			for _, entry := range []string{"open", "create-existing"} {
				t.Run(fmt.Sprintf("%s/live=%t/%s", phase, live, entry), func(t *testing.T) {
					f := newBundleOverlapFixture(t, phase)
					finished := f.start(t)
					runner, err := f.activate(t, f.other, live, entry)
					if err != nil {
						t.Fatal("unrelated activation", err)
					}
					calls := strings.Join(runner.calls, "\n")
					// Open's live-session path is navigation only. Create(existing)
					// also repairs the absent sandbox even with a live session.
					wantSandbox := !live || entry == "create-existing"
					if !strings.Contains(calls, "tmux switch-client") || strings.Contains(calls, "tmux new-session") == live || strings.Contains(calls, "sbx create") != wantSandbox {
						t.Fatal("did not qualify distinct live/recreated runtime paths", calls)
					}
					if _, err := os.Stat(f.group.NotePath); err != nil {
						t.Fatal("cleanup note moved before bundle completion", err)
					}
					f.resume()
					got := <-finished
					if got.err != nil || len(got.result.Targets) != 4 || got.result.ExecutionObservation.Stage != "completed" {
						t.Fatal("complete cleanup result", got.result, got.err)
					}
					for i, source := range []string{"tmux", "sbx", "git", "workspace"} {
						if got.result.Targets[i].Source != source {
							t.Fatal("completed provider order changed", got.result.Targets)
						}
					}
					if _, err := os.Stat(f.group.Path); !os.IsNotExist(err) {
						t.Fatal("anchor remains", err)
					}
					for _, marker := range []string{"tmux-removed", "sbx-removed"} {
						if _, err := os.Stat(filepath.Join(f.bin, marker)); err != nil {
							t.Fatal("acknowledged runtime cleanup did not execute", marker, err)
						}
					}
					if output, err := exec.Command("git", "-C", f.repo, "worktree", "list", "--porcelain").CombinedOutput(); err != nil || strings.Contains(string(output), "worktree "+f.path+"\n") {
						t.Fatal("native member administration remains", string(output), err)
					}
					registry, err := workspacegroup.Load(f.root)
					if err != nil || len(registry.Workspaces) != 1 || !reflect.DeepEqual(registry.Workspaces[0], f.other) {
						t.Fatal("unrelated registration changed", registry, err)
					}
					current, err := taskdb.Find(strings.TrimPrefix(f.group.NoteKey(), "obsidian:task:"))
					if err != nil || current.State != "done" || current.Path != filepath.Join(filepath.Dir(filepath.Dir(f.group.NotePath)), "Archived", "Cleanup.md") {
						t.Fatal("completed note was not archived after unregister", current, err)
					}
					if _, err := os.ReadFile(current.Path); err != nil {
						t.Fatal("archived canonical note is missing", err)
					}
					if data, err := os.ReadFile(f.other.NotePath); err != nil || string(data) != "canonical unrelated\n" {
						t.Fatal("unrelated canonical note changed", err)
					}
					f.assertReleased(t)
				})
			}
		}
	}
}

func (f *bundleOverlapFixture) assertReleased(t *testing.T) {
	t.Helper()
	for _, path := range []string{f.group.Path, f.path} {
		release, err := workspacelease.Acquire(path, true)
		if err != nil {
			t.Fatal("bundle path admission leaked", err)
		}
		release()
		release, err = workspacelease.AcquireMutation(path)
		if err != nil {
			t.Fatal("bundle mutation admission leaked", err)
		}
		release()
	}
	for _, acquire := range []func() (func(), error){
		func() (func(), error) { return workspacelease.AcquireSandbox(f.group.Sandbox.Name, true) },
		func() (func(), error) { return workspacelease.AcquireSandboxMutation(f.group.Sandbox.Name) },
		func() (func(), error) { return workspacelease.AcquireTmux("name:"+f.group.SessionName, true) },
		func() (func(), error) { return workspacelease.AcquireTmux("runtime:tmux:session:12:34:$7", true) },
	} {
		release, err := acquire()
		if err != nil {
			t.Fatal("complete bundle leaked admission", err)
		}
		release()
	}
}

func TestWholeCleanupBundleProtectsCanonicalAndSharedConflicts(t *testing.T) {
	for _, conflict := range []string{"same-target", "shared-session", "shared-sandbox", "reference-alias"} {
		for _, live := range []bool{false, true} {
			for _, entry := range []string{"open", "create-existing"} {
				t.Run(fmt.Sprintf("%s/live=%t/%s", conflict, live, entry), func(t *testing.T) {
					f := newBundleOverlapFixture(t, "tmux")
					finished := f.start(t)
					selected := f.group
					if conflict != "same-target" {
						selected = f.other
						switch conflict {
						case "shared-session":
							selected.SessionName = f.group.SessionName
						case "shared-sandbox":
							selected.Sandbox.Name = f.group.Sandbox.Name
						case "reference-alias":
							alias := filepath.Join(f.home, "alias")
							if err := os.Symlink(f.group.Path, alias); err != nil {
								t.Fatal(err)
							}
							selected.Sandbox.AdditionalMounts = []workspacegroup.SandboxMount{{Path: filepath.Join(alias, filepath.Base(f.path)), ReadOnly: true}}
						}
						if err := workspacegroup.WithNoteLock(f.root, func() error {
							return workspacegroup.Update(f.root, func(registry *workspacegroup.Registry) error {
								for i := range registry.Workspaces {
									if registry.Workspaces[i].ID == selected.ID {
										registry.Workspaces[i] = selected
									}
								}
								return nil
							})
						}); err != nil {
							t.Fatal(err)
						}
					}
					runner, err := f.activate(t, selected, live, entry)
					if err == nil || !strings.Contains(err.Error(), "in use by another operation") {
						t.Fatal("resource conflict did not return meaningful refusal", err)
					}
					calls := strings.Join(runner.calls, "\n")
					for _, effect := range []string{"tmux new-session", "tmux switch-client", "sbx create", "sbx rm"} {
						if strings.Contains(calls, effect) {
							t.Fatal("conflicting activation reached native effects", calls)
						}
					}
					f.resume()
					got := <-finished
					if conflict == "same-target" {
						if got.err != nil || len(got.result.Targets) != 4 {
							t.Fatal("refused activation prevented valid cleanup", got.result, got.err)
						}
					} else {
						if got.err == nil || len(got.result.Targets) >= 4 {
							t.Fatal("new shared ownership did not stop subsequent cleanup", got.result, got.err)
						}
						if _, err := os.Stat(f.group.Path); err != nil {
							t.Fatal("failed bundle removed the anchor", err)
						}
					}
					f.assertReleased(t)
				})
			}
		}
	}
}

func TestWholeCleanupBundleReportsHonestFailedPrefix(t *testing.T) {
	for phase, prefix := range map[string]int{"tmux": 0, "sbx": 1, "git": 2, "observation": 2} {
		t.Run(phase, func(t *testing.T) {
			f := newBundleOverlapFixture(t, phase)
			finished := f.start(t)
			if err := os.WriteFile(filepath.Join(f.bin, "fail"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			f.resume()
			got := <-finished
			if got.err == nil || len(got.result.Targets) != prefix || got.result.ExecutionObservation.AttemptedTargets != prefix+1 || got.result.ExecutionObservation.Stage != "provider_call" {
				t.Fatal("failed provider was acknowledged as completed", got.result, got.err)
			}
			for i, target := range got.result.Targets {
				if target.Source != f.preview.Targets[i].Source {
					t.Fatal("completed prefix changed order", got.result.Targets)
				}
			}
			_, err := os.Stat(f.path)
			if phase == "observation" && !os.IsNotExist(err) || phase != "observation" && err != nil {
				t.Fatal("native effect does not match failed phase", err)
			}
			registry, err := workspacegroup.Load(f.root)
			owner, found := workspacegroup.FindByID(registry, f.group.ID)
			if err != nil || !found || !reflect.DeepEqual(owner, f.group) {
				t.Fatal("failed or unobserved member removal lost registration", registry, err)
			}
			if _, err := os.ReadFile(filepath.Join(f.group.Path, "notes.md")); err != nil {
				t.Fatal("later anchor/archive effects ran after failure", err)
			}
			if _, err := f.activate(t, f.other, false, "open"); err != nil {
				t.Fatal("failed bundle stranded unrelated recovery", err)
			}
			f.assertReleased(t)
		})
	}
}

func TestWholeCleanupBundlePreservesLateNoteReferencesAndArchiveFailures(t *testing.T) {
	for _, outcome := range []string{"late-reference", "archive-collision"} {
		t.Run(outcome, func(t *testing.T) {
			f := newBundleOverlapFixture(t, "observation")
			finished := f.start(t)
			archive := filepath.Join(filepath.Dir(filepath.Dir(f.group.NotePath)), "Archived", "Cleanup.md")
			if outcome == "late-reference" {
				alias := filepath.Join(f.home, "shared-note.md")
				if err := os.Symlink(f.group.NotePath, alias); err != nil {
					t.Fatal(err)
				}
				if err := workspacegroup.WithNoteLock(f.root, func() error {
					return workspacegroup.Update(f.root, func(registry *workspacegroup.Registry) error {
						for i := range registry.Workspaces {
							if registry.Workspaces[i].ID == f.other.ID {
								registry.Workspaces[i].NotePath = alias
							}
						}
						return nil
					})
				}); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(filepath.Dir(archive), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(archive, []byte("keep existing note\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			f.resume()
			got := <-finished
			if outcome == "late-reference" {
				if got.err != nil || len(got.result.Targets) != 4 {
					t.Fatal("late note reference blocked unrelated resource cleanup", got.result, got.err)
				}
			} else if got.err == nil || !strings.Contains(got.err.Error(), "workspace removed, but note archiving failed") || len(got.result.Targets) != 3 {
				t.Fatal("post-unregister archive failure was not reported honestly", got.result, got.err)
			}
			registry, err := workspacegroup.Load(f.root)
			if err != nil || len(registry.Workspaces) != 1 || registry.Workspaces[0].ID != f.other.ID {
				t.Fatal("completed unregister was rolled back or unrelated owner lost", registry, err)
			}
			if _, err := os.Stat(f.group.Path); !os.IsNotExist(err) {
				t.Fatal("completed anchor removal was misreported", err)
			}
			current, err := taskdb.Find(strings.TrimPrefix(f.group.NoteKey(), "obsidian:task:"))
			if err != nil || current.Path != f.group.NotePath || current.State != "done" {
				t.Fatal("canonical note association moved despite reference or collision", current, err)
			}
			if _, err := os.ReadFile(f.group.NotePath); err != nil {
				t.Fatal("canonical note disappeared", err)
			}
			if outcome == "archive-collision" {
				if data, err := os.ReadFile(archive); err != nil || string(data) != "keep existing note\n" {
					t.Fatal("existing archive destination was overwritten", string(data), err)
				}
			} else if _, err := os.ReadFile(registry.Workspaces[0].NotePath); err != nil {
				t.Fatal("late physical note reference was broken", err)
			}
			f.assertReleased(t)
		})
	}
}
