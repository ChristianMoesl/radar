package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"radar/internal/integration"
	"radar/internal/integration/obsidian"
	sbxsettings "radar/internal/integration/sbx/settings"
	sessionlayout "radar/internal/integration/tmux/layout"
	"radar/internal/integration/workspace/group"
)

type call struct {
	cwd  string
	name string
	args []string
}

type fakeRunner struct {
	repo            string
	gitCommonDir    string
	hasSession      bool
	liveSessionName string
	nativeCreated   map[string]string
	failSetupWindow bool
	sbxListOutput   string
	refs            map[string]bool
	worktrees       string
	calls           []call
}

func (f *fakeRunner) LookPath(string) error { return nil }

func (f *fakeRunner) Run(_ context.Context, cwd string, name string, args ...string) (string, error) {
	if name == "sbx" && len(args) > 0 && args[0] == "version" {
		return `{"client":{"version":"v0.54.0"}}`, nil
	}
	f.calls = append(f.calls, call{cwd: cwd, name: name, args: args})
	if name == "git" && strings.Join(args, " ") == "rev-parse --show-toplevel" {
		return f.repo, nil
	}
	if name == "git" && strings.Join(args, " ") == "rev-parse --path-format=absolute --git-common-dir" {
		if f.gitCommonDir != "" {
			return f.gitCommonDir, nil
		}
		repo := f.repo
		if repo == "" {
			repo = cwd
		}
		// Model the existing directory reported by a successful Git query.
		common := filepath.Join(repo, ".git")
		if err := os.MkdirAll(common, 0o755); err != nil {
			return "", err
		}
		return common, nil
	}
	if name == "tmux" && len(args) > 0 && args[0] == "has-session" {
		f.liveSessionName = strings.TrimPrefix(args[len(args)-1], "=")
		if !f.hasSession {
			// Tests use hasSession=false to model an externally missing runtime.
			// Do not leave an earlier constructor's identity discoverable.
			delete(f.nativeCreated, f.liveSessionName)
			return "", errors.New("missing")
		}
		return "", nil
	}
	if name == "tmux" && len(args) == 5 && args[0] == "display-message" {
		selector := strings.TrimSuffix(strings.TrimPrefix(args[3], "="), ":")
		id, sessionName := f.nativeCreated[selector], selector
		if strings.HasPrefix(selector, "$") {
			for candidate, value := range f.nativeCreated {
				if value == selector {
					id, sessionName = value, candidate
				}
			}
		}
		if id == "" && f.hasSession {
			id, sessionName = "$7", f.liveSessionName
		}
		switch args[4] {
		case "#{pid}:#{session_created}:#{session_id}":
			if id == "" {
				return "12::\n", nil
			}
			return "12:34:" + id + "\n", nil
		case "#{session_name}":
			return sessionName + "\n", nil
		}
	}
	if name == "tmux" && len(args) > 0 && (args[0] == "new-session" || args[0] == "new-window" || args[0] == "split-window") {
		if f.failSetupWindow && args[0] == "new-window" && strings.Contains(strings.Join(args, " "), "-n setup") {
			return "", errors.New("setup window failed")
		}
		if args[0] == "new-session" {
			if f.nativeCreated == nil {
				f.nativeCreated = make(map[string]string)
			}
			id := fmt.Sprintf("$%d", 9+len(f.nativeCreated))
			f.nativeCreated[args[3]] = id
			if strings.Contains(strings.Join(args, " "), "#{pid}") {
				return "12:34:" + id + " @1 %1", nil
			}
		}
		return "@1 %1", nil
	}
	if name == "tmux" && len(args) == 3 && args[0] == "kill-session" {
		for sessionName, id := range f.nativeCreated {
			if args[2] == id || args[2] == sessionName {
				delete(f.nativeCreated, sessionName)
			}
		}
	}
	if name == "git" && len(args) > 0 && args[0] == "show-ref" {
		if f.refs[args[len(args)-1]] {
			return "", nil
		}
		return "", errors.New("missing")
	}
	if name == "git" && len(args) > 0 && strings.Join(args, " ") == "worktree list --porcelain" {
		return f.worktrees, nil
	}
	if name == "git" && len(args) > 5 && args[0] == "worktree" && args[1] == "add" && args[2] == "--track" {
		return "", os.MkdirAll(args[5], 0o755)
	}
	if name == "git" && len(args) > 4 && args[0] == "worktree" && args[1] == "add" && args[2] == "-b" {
		return "", os.MkdirAll(args[4], 0o755)
	}
	if name == "git" && len(args) > 3 && args[0] == "worktree" && args[1] == "add" {
		return "", os.MkdirAll(args[2], 0o755)
	}
	if name == "sbx" && len(args) > 0 && args[0] == "ports" {
		return "[]", nil
	}
	if name == "sbx" && strings.Join(args, " ") == "ls --json" {
		if f.sbxListOutput != "" {
			return f.sbxListOutput, nil
		}
		return `[]`, nil
	}
	return "", nil
}

func TestExecRunnerSkipsPathEntriesWithExecFormatErrors(t *testing.T) {
	badBin := t.TempDir()
	goodBin := t.TempDir()
	name := "radar-test-tool"
	if err := os.WriteFile(filepath.Join(badBin, name), []byte("not a runnable executable\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goodBin, name), []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", badBin+string(os.PathListSeparator)+goodBin)

	output, err := ExecRunner{}.Run(context.Background(), "", name)
	if err != nil {
		t.Fatal(err)
	}
	if output != "ok" {
		t.Fatalf("ExecRunner.Run() = %q, want ok", output)
	}
}

func TestCreateBuildsWorktreeAndTmuxSession(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("SECRET=local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`copy_files:
  - .env
setup:
  - pnpm install --frozen-lockfile
model: anthropic/claude-sonnet-4
thinking: high`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo}

	workspace, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
		Switch:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if workspace.Branch != "small-fix" || workspace.SessionName != filepath.Base(repo)+"-small-fix" {
		t.Fatalf("unexpected workspace: %#v", workspace)
	}
	if want := filepath.Join(root, "small-fix"); workspace.Path != want {
		t.Fatalf("workspace path = %q, want %q", workspace.Path, want)
	}
	memberPath := registeredMemberPath(t, root, workspace.Path)
	data, err := os.ReadFile(filepath.Join(memberPath, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "SECRET=local\n" {
		t.Fatalf("copied .env = %q", data)
	}
	assertCalled(t, runner.calls, "git", "worktree add -b small-fix "+memberPath+" origin/main")
	assertNotCalled(t, runner.calls, "sh")
	assertCalledContains(t, runner.calls, "tmux", "pi --model 'anthropic/claude-sonnet-4' --thinking 'high' --session-id '"+workspace.SessionName+"'")
	assertCalledContains(t, runner.calls, "tmux", "--extension")
	assertNotCalledContains(t, runner.calls, "tmux", "/pi/radar.ts")
	assertNotCalledContains(t, runner.calls, "tmux", "RADAR_BINARY=")
	assertCalled(t, runner.calls, "tmux", "new-session -d -s "+workspace.SessionName)
	assertCalled(t, runner.calls, "tmux", "new-window -t $9:")
	assertCalledContains(t, runner.calls, "tmux", "new-window -t $9: -d -n setup-"+filepath.Base(repo)+" -c "+memberPath+" -P -F #{window_id} #{pane_id}")
	assertSetupWindowIsDetached(t, runner.calls)
	assertCalled(t, runner.calls, "tmux", "set-option -p -t %1 remain-on-exit off")
	assertCalledContains(t, runner.calls, "tmux", "send-keys -l -t %1 sh -lc 'pnpm install --frozen-lockfile' && exit")
	assertCalled(t, runner.calls, "tmux", "send-keys -t %1 Enter")
	assertNotCalledContains(t, runner.calls, "tmux", "kill-window")
	assertCallOrder(t, runner.calls,
		call{name: "tmux", args: []string{"select-pane", "-t"}},
		call{name: "tmux", args: []string{"new-window", "-t", "$9:", "-d", "-n", "setup-" + filepath.Base(repo)}},
	)
	assertCalled(t, runner.calls, "tmux", "switch-client -t $9")
}

func TestCreateNoteWorkspaceStartsAtAnchorWithOnlyNoteLink(t *testing.T) {
	root := t.TempDir()
	taskDirectory := filepath.Join(t.TempDir(), "Plan authentication--2c965c99")
	notePath := filepath.Join(taskDirectory, "Plan authentication.md")
	if err := os.MkdirAll(taskDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notePath, []byte("---\nradar-id: 2c965c99-6a50-446e-834a-72656fbc056a\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	created, err := Create(context.Background(), runner, CreateOptions{
		Name: "Plan authentication", NotePath: notePath, WorkspaceRoot: root,
		TaskLinkingKey: "obsidian:task:2c965c99-6a50-446e-834a-72656fbc056a",
	})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(created.Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "notes.md" || entries[0].Type()&os.ModeSymlink == 0 {
		t.Fatalf("anchor entries = %+v", entries)
	}
	target, err := os.Readlink(filepath.Join(created.Path, "notes.md"))
	if err != nil || target != notePath {
		t.Fatalf("note target = %q, err=%v", target, err)
	}
	registry, err := workspacegroup.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(registry.Workspaces) != 1 || len(registry.Workspaces[0].Members) != 0 || registry.Workspaces[0].Path != created.Path {
		t.Fatalf("registry = %+v", registry)
	}
	assertCalledContains(t, runner.calls, "tmux", "-c "+created.Path)
	assertNotCalledContains(t, runner.calls, "tmux", "Plan the")
}

func TestCreateNoteWorkspaceMountsOnlyAnchorPrivateSharedAndTaskDirectories(t *testing.T) {
	withWorkspaceGOOS(t, "darwin")
	root := t.TempDir()
	taskDirectory := filepath.Join(t.TempDir(), "Plan--12345678")
	notePath := filepath.Join(taskDirectory, "Plan.md")
	if err := os.MkdirAll(taskDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notePath, []byte("---\nradar-id: 12345678-1234-4123-8123-123456789abc\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	created, err := Create(context.Background(), runner, CreateOptions{
		Name: "Plan", NotePath: notePath, WorkspaceRoot: root, Sandbox: true,
		TaskLinkingKey: "obsidian:task:12345678-1234-4123-8123-123456789abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	shared, mountedTaskDirectory := createdPrivateMounts(t, root, created)
	if mountedTaskDirectory != taskDirectory {
		t.Fatalf("mounted task directory = %q, want %q", mountedTaskDirectory, taskDirectory)
	}
	assertExactSandboxCreate(t, runner.calls, created.Path, "create", "--name", created.SandboxName, sbxsettings.DefaultKitName, created.Path, shared, taskDirectory)
}

func TestCreateUsesStableTaskIdentityForPiSession(t *testing.T) {
	repo := t.TempDir()
	runner := &fakeRunner{repo: repo}
	linkingKey := "obsidian:task:550e8400-e29b-41d4-a716-446655440000"

	created, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:     testNoteAuthor(t),
		BranchMode:     integration.WorkspaceBranchNew,
		Repo:           repo,
		Name:           "Readable task title",
		Base:           "origin/main",
		WorkspaceRoot:  t.TempDir(),
		TaskLinkingKey: linkingKey,
	})
	if err != nil {
		t.Fatal(err)
	}

	piSessionID := taskPiSessionID(created.SessionName, linkingKey)
	assertCalledContains(t, runner.calls, "tmux", "pi --session-id '"+piSessionID+"' --name '"+created.SessionName+"'")
	if renamed := taskPiSessionID(filepath.Base(repo)+"-Renamed-task", linkingKey); renamed != piSessionID {
		t.Fatalf("Pi session ID changed after title rename: %q != %q", renamed, piSessionID)
	}
}

func TestCreateTracksExistingOriginBranch(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	runner := &fakeRunner{
		repo: repo,
		refs: map[string]bool{"refs/remotes/origin/main": true},
	}

	created, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		Repo:          repo,
		BranchMode:    integration.WorkspaceBranchExisting,
		Branch:        "main",
		WorkspaceRoot: root,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "main" || created.Branch != "main" {
		t.Fatalf("created workspace = %+v", created)
	}
	assertCalled(t, runner.calls, "git", "worktree add --track -b main "+registeredMemberPath(t, root, created.Path)+" origin/main")
}

func TestCreateExistingWorkspaceRejectsDifferentTaskBeforeStartingSession(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	path := filepath.Join(root, "first-task")
	memberPath := filepath.Join(path, WorktreeDirectoryName(repo, "main"))
	if err := os.MkdirAll(memberPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := workspacegroup.Save(root, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{{
		ID: workspacegroup.ID(path), Name: "first-task", Path: path, SessionName: "repo-first-task", TaskLinkingKey: "obsidian:task:one",
		Members: []workspacegroup.Member{{Repository: repo, Path: memberPath, Branch: "main"}},
	}}}); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{
		repo: repo,
		worktrees: strings.Join([]string{
			"worktree " + memberPath,
			"HEAD abc",
			"branch refs/heads/main",
			"",
		}, "\n"),
	}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor: testNoteAuthor(t),
		Repo:       repo, BranchMode: integration.WorkspaceBranchExisting, Name: "second-task", Branch: "main",
		WorkspaceRoot: root, TaskLinkingKey: "obsidian:task:two",
	})
	if err == nil || !strings.Contains(err.Error(), "already linked to another task") {
		t.Fatalf("Create() error = %v, want task-link conflict", err)
	}
	assertNotCalledContains(t, runner.calls, "tmux", "new-session")
}

func TestCreateNewBranchRejectsExistingOriginBranch(t *testing.T) {
	repo := t.TempDir()
	runner := &fakeRunner{
		repo: repo,
		refs: map[string]bool{"refs/remotes/origin/feature/existing": true},
	}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		Repo:          repo,
		BranchMode:    integration.WorkspaceBranchNew,
		Name:          "feature/existing",
		Branch:        "feature/existing",
		Base:          "origin/main",
		WorkspaceRoot: t.TempDir(),
	})
	if err == nil || !strings.Contains(err.Error(), "choose the existing branch") {
		t.Fatalf("Create() error = %v, want existing branch guidance", err)
	}
}

func TestCreateExistingBranchRejectsSourceCheckout(t *testing.T) {
	repo := t.TempDir()
	runner := &fakeRunner{
		repo: repo,
		worktrees: strings.Join([]string{
			"worktree " + repo,
			"HEAD abc",
			"branch refs/heads/main",
			"",
		}, "\n"),
	}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		Repo:          repo,
		BranchMode:    integration.WorkspaceBranchExisting,
		Branch:        "main",
		WorkspaceRoot: t.TempDir(),
	})
	if err == nil || !strings.Contains(err.Error(), "detach that checkout") {
		t.Fatalf("Create() error = %v, want detach guidance", err)
	}
}

func TestCreateUsesConfiguredTmuxWindowsAndHorizontalPanes(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	runner := &fakeRunner{repo: repo}

	created, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
		Model:         "anthropic/claude-sonnet-4",
		Tmux: sessionlayout.Config{Windows: []sessionlayout.Window{{
			Name:   "workspace",
			Layout: "horizontal",
			Panes: []sessionlayout.Pane{
				{Command: "pi-wrapper " + sessionlayout.PiArgsPlaceholder},
				{Command: "nvim ."},
			},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	assertCalledContains(t, runner.calls, "tmux", "new-session -d -s "+created.SessionName+" -n workspace")
	assertCalledContains(t, runner.calls, "tmux", "pi-wrapper --model 'anthropic/claude-sonnet-4' --session-id '")
	assertCalledContains(t, runner.calls, "tmux", "split-window -d -t %1")
	assertCalledContains(t, runner.calls, "tmux", "nvim .")
	assertCalledContains(t, runner.calls, "tmux", "select-layout -t @1 even-horizontal")
	assertNotCalledContains(t, runner.calls, "tmux", "new-window")
	assertNotCalledContains(t, runner.calls, "tmux", sessionlayout.PiArgsPlaceholder)
}

func TestCreateStartsPiOnHostWithConfiguredSandbox(t *testing.T) {
	withWorkspaceGOOS(t, "darwin")
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`sbx:
  enabled: true`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo}

	workspace, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:     testNoteAuthor(t),
		BranchMode:     integration.WorkspaceBranchNew,
		Repo:           repo,
		Name:           "small fix",
		Base:           "origin/main",
		WorkspaceRoot:  root,
		SandboxKitName: "radar",
		SandboxKitPath: "~/kits/radar",
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := SandboxName(filepath.Base(repo), "small fix"); workspace.SandboxName != want {
		t.Fatalf("sandbox name = %q, want %q", workspace.SandboxName, want)
	}
	shared, taskDirectory := createdPrivateMounts(t, root, workspace)
	assertExactSandboxCreate(t, runner.calls, workspace.Path, "create", "--name", workspace.SandboxName, "--kit", filepath.Join(home, "kits", "radar"), "radar", workspace.Path, shared, filepath.Join(repo, ".git"), taskDirectory)
	assertCalledContains(t, runner.calls, "tmux", "pi --session-id")
	assertNotCalledContains(t, runner.calls, "tmux", "sbx exec")
	assertNotCalledContains(t, runner.calls, "tmux", "PI_CODING_AGENT_DIR=")
	assertNotCalledContains(t, runner.calls, "tmux", "PI_CODING_AGENT_SESSION_DIR=")
	assertNotCalledContains(t, runner.calls, "tmux", "pi --approve")
	assertCalledContains(t, runner.calls, "tmux", "--session-id")
	assertCalledContains(t, runner.calls, "tmux", workspace.SessionName)
	assertNotCalled(t, runner.calls, "docker")
	assertNotCalledContains(t, runner.calls, "tmux", "default-command")
	assertNotCalledContains(t, runner.calls, "tmux", "-n shell")
}

func TestCreateSchedulesSetupInsideConfiguredSandbox(t *testing.T) {
	withWorkspaceGOOS(t, "darwin")
	repo := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`setup:
  - pnpm install --frozen-lockfile
  - pnpm build
sbx:
  enabled: true`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo}

	created, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
	})
	if err != nil {
		t.Fatal(err)
	}

	assertCalled(t, runner.calls, "sbx", "create --name "+created.SandboxName)
	assertNotCalledContains(t, runner.calls, "sbx", "exec")
	assertNotCalled(t, runner.calls, "sh")
	memberPath := registeredMemberPath(t, root, created.Path)
	assertCalledContains(t, runner.calls, "tmux", "new-window -t $9: -d -n setup-"+filepath.Base(repo)+" -c "+memberPath+" -P -F #{window_id} #{pane_id} sbx exec -it --workdir '"+memberPath+"' '"+created.SandboxName+"' sh -i")
	assertSetupWindowIsDetached(t, runner.calls)
	assertCalled(t, runner.calls, "tmux", "set-option -p -t %1 remain-on-exit off")
	assertCalledContains(t, runner.calls, "tmux", "send-keys -l -t %1 sh -lc 'pnpm install --frozen-lockfile' && sh -lc 'pnpm build' && exit")
	assertCalled(t, runner.calls, "tmux", "send-keys -t %1 Enter")
	assertNotCalledContains(t, runner.calls, "tmux", "remain-on-exit on")
	assertNotCalledContains(t, runner.calls, "tmux", "kill-window")
	assertCallOrder(t, runner.calls,
		call{name: "tmux", args: []string{"new-session", "-d", "-s", created.SessionName}},
		call{name: "sbx", args: []string{"create", "--name", created.SandboxName}},
	)
}

func TestCreateDoesNotScheduleSetupWithoutCommands(t *testing.T) {
	repo := t.TempDir()
	runner := &fakeRunner{repo: repo}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}

	assertNotCalledContains(t, runner.calls, "tmux", "-n setup")
}

func TestCreatePreservesWorkspaceWhenSetupCannotBeScheduled(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`setup:
  - pnpm install`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo, failSetupWindow: true}

	created, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: t.TempDir(),
		Switch:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(created.Warning, "setup window failed") {
		t.Fatalf("workspace warning = %q, want setup scheduling failure", created.Warning)
	}
	if _, err := os.Stat(created.Path); err != nil {
		t.Fatalf("workspace path was not preserved: %v", err)
	}
	assertNotCalledContains(t, runner.calls, "tmux", "kill-session")
	assertNotCalledContains(t, runner.calls, "git", "worktree remove")
	assertCalled(t, runner.calls, "tmux", "switch-client -t $9")
}

func TestCreateDoesNotRerunSetupWhenOpeningExistingWorkspace(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	path := filepath.Join(root, "existing")
	memberPath := filepath.Join(path, WorktreeDirectoryName(repo, "existing"))
	if err := os.MkdirAll(memberPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`setup:
  - pnpm install`), 0o600); err != nil {
		t.Fatal(err)
	}
	group := workspacegroup.Workspace{
		ID: workspacegroup.ID(path), Name: "existing", Path: path, SessionName: SessionName(filepath.Base(repo), "existing"),
		Members: []workspacegroup.Member{{Repository: repo, Path: memberPath, Branch: "existing", SetupScheduled: true}},
	}
	addTestWorkspaceNote(t, &group)
	if err := registerWorkspace(root, group); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{
		repo: repo,
		worktrees: strings.Join([]string{
			"worktree " + memberPath,
			"HEAD abc",
			"branch refs/heads/existing",
			"",
		}, "\n"),
	}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchExisting,
		Repo:          repo,
		Branch:        "existing",
		WorkspaceRoot: root,
	})
	if err != nil {
		t.Fatal(err)
	}

	assertNotCalledContains(t, runner.calls, "tmux", "-n setup")
}

func TestSetupInteractiveCommandExitsOnlyAfterEveryCommandSucceeds(t *testing.T) {
	command := setupInteractiveCommand([]string{"printf \"it's ready\"", "pnpm build"})
	want := `sh -lc 'printf "it'"'"'s ready"' && sh -lc 'pnpm build' && exit`
	if command != want {
		t.Fatalf("setupInteractiveCommand() = %q, want %q", command, want)
	}
}

func TestScheduleMemberSetupCreatesDetachedTmuxWindow(t *testing.T) {
	runner := &fakeRunner{nativeCreated: map[string]string{"workspace": "$9"}}
	path := filepath.Join(t.TempDir(), "member")

	if err := scheduleMemberSetup(context.Background(), runner, path, "", "repository", []string{"pnpm install"}, testWorkspaceSession(t, "workspace")); err != nil {
		t.Fatal(err)
	}

	assertCalledContains(t, runner.calls, "tmux", "new-window -t $9: -d -n setup-repository -c "+path)
	assertSetupWindowIsDetached(t, runner.calls)
}

func TestCreateSandboxKitDefaultsAndOverrides(t *testing.T) {
	for _, tt := range []struct {
		name       string
		enabled    bool
		userKit    string
		repoConfig string
		wantKit    string
	}{
		{"user enabled", true, "", `{}`, sbxsettings.DefaultKitName},
		{"repository enabled", false, "", `sbx:
  enabled: true`, sbxsettings.DefaultKitName},
		{"user shell override", true, "shell", `{}`, "shell"},
		{"repository shell override", true, sbxsettings.DefaultKitName, `sbx:
  kit:
    name: shell`, "shell"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			withWorkspaceGOOS(t, "darwin")
			repo, root := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(tt.repoConfig), 0o600); err != nil {
				t.Fatal(err)
			}
			runner := &fakeRunner{repo: repo}
			created, err := Create(context.Background(), runner, CreateOptions{
				NoteAuthor: testNoteAuthor(t), BranchMode: integration.WorkspaceBranchNew,
				Repo: repo, Name: "sandbox defaults", Base: "origin/main", WorkspaceRoot: root,
				Sandbox: tt.enabled, SandboxKitName: tt.userKit,
			})
			if err != nil {
				t.Fatal(err)
			}
			assertCalledContains(t, runner.calls, "sbx", "create --name "+created.SandboxName+" "+tt.wantKit+" ")
			assertNotCalledContains(t, runner.calls, "sbx", "--kit")
			_, stored, found, err := RegisteredWorkspace(created.Path, root)
			if err != nil || !found || stored.Sandbox == nil {
				t.Fatalf("registered workspace = %+v, %t, %v", stored, found, err)
			}
			if stored.Sandbox.Agent != tt.wantKit || stored.Sandbox.KitPath != "" {
				t.Fatalf("recorded sandbox = %+v, want kit %q", stored.Sandbox, tt.wantKit)
			}
		})
	}
}

func TestCreateStartsSandboxEnabledByUserConfig(t *testing.T) {
	withWorkspaceGOOS(t, "darwin")
	repo := t.TempDir()
	root := t.TempDir()
	shared := t.TempDir()
	runner := &fakeRunner{repo: repo}

	workspace, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:              testNoteAuthor(t),
		BranchMode:              integration.WorkspaceBranchNew,
		Repo:                    repo,
		Name:                    "small fix",
		Base:                    "origin/main",
		WorkspaceRoot:           root,
		Sandbox:                 true,
		SandboxKitName:          "radar",
		AdditionalSandboxMounts: []string{shared},
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := SandboxName(filepath.Base(repo), "small fix"); workspace.SandboxName != want {
		t.Fatalf("sandbox name = %q, want %q", workspace.SandboxName, want)
	}
	privateShared, taskDirectory := createdPrivateMounts(t, root, workspace)
	assertExactSandboxCreate(t, runner.calls, workspace.Path, "create", "--name", workspace.SandboxName, "radar", workspace.Path, privateShared, filepath.Join(repo, ".git"), shared, taskDirectory)
	assertCalledContains(t, runner.calls, "tmux", "pi --session-id")
	assertNotCalledContains(t, runner.calls, "tmux", "sbx exec")
	assertNotCalledContains(t, runner.calls, "tmux", "PI_CODING_AGENT_SESSION_DIR=")
	assertNotCalledContains(t, runner.calls, "tmux", "pi --approve")
}

func TestStartSandboxWithPublishedKitReference(t *testing.T) {
	for _, ref := range []string{
		"docker.io/christianmoesl/radar-kit:latest",
		"docker.io/christianmoesl/radar-kit@sha256:" + strings.Repeat("a", 64),
	} {
		t.Run(ref, func(t *testing.T) {
			runner := &fakeRunner{}
			path := t.TempDir()
			if _, err := startSandboxWithMounts(context.Background(), runner, path, "sandbox", SandboxKitConfig{Name: ref}, "", []string{path}); err != nil {
				t.Fatal(err)
			}
			assertCalled(t, runner.calls, "sbx", "create --name sandbox "+ref+" "+path)
			assertNotCalledContains(t, runner.calls, "sbx", "--kit")
		})
	}
}

func TestWorkspaceSandboxConfigAppliesRepoOverrides(t *testing.T) {
	disabled := false
	settings := workspaceSandboxConfig(RepoConfig{SBX: &SandboxConfig{
		Enabled:          &disabled,
		Kit:              &SandboxKitConfig{Name: "repo-kit", Path: "/repo/kit"},
		AdditionalMounts: []string{"/repo/shared"},
	}}, true, "user-kit", "/user/kit", "", nil, []string{"/user/shared"})

	if settings.Enabled {
		t.Fatal("sandbox enabled = true, want repo override to disable it")
	}
	if settings.Kit.Name != "repo-kit" || settings.Kit.Path != "/repo/kit" {
		t.Fatalf("sandbox kit = %#v", settings.Kit)
	}
	wantMounts := []string{"/user/shared", "/repo/shared"}
	if strings.Join(settings.AdditionalMounts, "\n") != strings.Join(wantMounts, "\n") {
		t.Fatalf("additional mounts = %#v, want %#v", settings.AdditionalMounts, wantMounts)
	}
}

func TestWorkspaceSandboxConfigInheritsUserSettings(t *testing.T) {
	settings := workspaceSandboxConfig(RepoConfig{SBX: &SandboxConfig{
		AdditionalMounts: []string{"/repo/shared"},
	}}, true, "user-kit", "/user/kit", "", nil, []string{"/user/shared"})

	if !settings.Enabled || settings.Kit.Name != "user-kit" || settings.Kit.Path != "/user/kit" {
		t.Fatalf("sandbox settings = %+v, want inherited enabled state and kit", settings)
	}
}

func TestCreateRejectsConfiguredSandboxOnUnsupportedPlatform(t *testing.T) {
	withWorkspaceGOOS(t, "freebsd")
	repo := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`sbx:
  enabled: true`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
	})
	if err == nil || !strings.Contains(err.Error(), "requires macOS or native Linux") {
		t.Fatalf("Create() error = %v, want unsupported-platform error", err)
	}
	assertNotCalled(t, runner.calls, "sbx")
}

func TestExplicitNativeLinuxSandboxSelectsExistingSBX(t *testing.T) {
	withWorkspaceGOOS(t, "linux")
	runner := &fakeRunner{}
	client := managedClient(runner)
	if err := client.RequireManaged(); err != nil {
		t.Fatal(err)
	}
	if executable, err := client.Executable(); err != nil || executable != "sbx" {
		t.Fatalf("native Linux backend = %q, %v", executable, err)
	}
	// Backend eligibility is independent of this test host's hardware. KVM
	// validation belongs to the client tests and opt-in real-SBX preflight tests.
	if len(runner.calls) != 0 {
		t.Fatalf("backend selection invoked the runtime: %+v", runner.calls)
	}
}

func TestCreateForksPiSession(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`model: google/gemini-2.5-pro
thinking: xhigh`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo}

	workspace, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "follow up",
		Base:          "HEAD",
		WorkspaceRoot: root,
		Model:         "openai-codex/gpt-5.4",
		Thinking:      "medium",
		ForkPiSession: "repo-current-task",
	})
	if err != nil {
		t.Fatal(err)
	}
	assertCalledContains(t, runner.calls, "tmux", "pi --fork 'repo-current-task' --model 'google/gemini-2.5-pro' --thinking 'xhigh' --session-id '"+workspace.SessionName+"'")
}

func TestCreateRejectsInvalidRepoThinking(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".radar.yaml"), []byte(`thinking: maximum`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
	})
	if err == nil {
		t.Fatal("Create() error = nil, want invalid thinking error")
	}
}

func TestCreateRejectsInvalidDefaultThinking(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	runner := &fakeRunner{repo: repo}

	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
		Thinking:      "maximum",
	})
	if err == nil {
		t.Fatal("Create() error = nil, want invalid thinking error")
	}
}

func TestCreateDoesNotCopyEnvWithoutRepoConfig(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("SECRET=local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{repo: repo}

	workspace, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "small fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
		Model:         "github-copilot/claude-sonnet-4.5",
		Thinking:      "low",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(registeredMemberPath(t, root, workspace.Path), ".env")); !os.IsNotExist(err) {
		t.Fatalf(".env was copied without .radar.yaml config: %v", err)
	}
	assertCalledContains(t, runner.calls, "tmux", "pi --model 'github-copilot/claude-sonnet-4.5' --thinking 'low' --session-id '"+workspace.SessionName+"'")
}

func TestCreateEscapesWorktreeNamePathSegment(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	runner := &fakeRunner{repo: repo}

	workspace, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "feature/nested fix",
		Base:          "origin/main",
		WorkspaceRoot: root,
	})
	if err != nil {
		t.Fatal(err)
	}

	wantPath := filepath.Join(root, "feature-nested-fix")
	if workspace.Path != wantPath {
		t.Fatalf("workspace path = %q, want %q", workspace.Path, wantPath)
	}
	if filepath.Dir(workspace.Path) != root {
		t.Fatalf("workspace path is not flat: %q", workspace.Path)
	}
	if workspace.Branch != "feature-nested-fix" {
		t.Fatalf("workspace branch = %q, want sanitized name", workspace.Branch)
	}
}

func TestCreatePreservesExplicitBranchName(t *testing.T) {
	repo := t.TempDir()
	root := t.TempDir()
	runner := &fakeRunner{repo: repo}

	workspace, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor:    testNoteAuthor(t),
		BranchMode:    integration.WorkspaceBranchNew,
		Repo:          repo,
		Name:          "feature/nested fix",
		Branch:        "feature/nested-fix",
		Base:          "origin/feature/nested-fix",
		WorkspaceRoot: root,
	})
	if err != nil {
		t.Fatal(err)
	}

	if workspace.Branch != "feature/nested-fix" {
		t.Fatalf("workspace branch = %q, want explicit branch", workspace.Branch)
	}
	assertCalled(t, runner.calls, "git", "worktree add -b feature/nested-fix "+registeredMemberPath(t, root, workspace.Path)+" origin/feature/nested-fix")
}

func TestCreateSessionCreatesTmuxSessionForWorktree(t *testing.T) {
	runner := &fakeRunner{}
	path := filepath.Join(t.TempDir(), "repo", "small-fix")
	created, err := CreateSession(context.Background(), runner, path, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if created.SessionName != "repo-small-fix" || created.Path != path {
		t.Fatalf("unexpected session workspace: %#v", created)
	}
	assertCalled(t, runner.calls, "tmux", "new-session -d -s repo-small-fix")
	assertNotCalledContains(t, runner.calls, "tmux", "new-window")
	assertCalled(t, runner.calls, "tmux", "switch-client -t $9")
}

func TestCreateSessionMountsLinkedWorktreeGitDirectoryInNewSandbox(t *testing.T) {
	withWorkspaceGOOS(t, "darwin")
	root := t.TempDir()
	path := filepath.Join(root, "worktrees", "small-fix")
	commonDir := filepath.Join(root, "repo", ".git")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{gitCommonDir: commonDir}

	created, err := CreateSessionWithOptions(context.Background(), runner, CreateSessionOptions{
		Path:        path,
		SessionName: "repo-small-fix",
		Sandbox:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	assertCalled(t, runner.calls, "sbx", "create --name "+created.SandboxName+" "+sbxsettings.DefaultKitName+" "+path+" "+commonDir)
}

func TestSandboxMountsDoesNotRepeatGitDirectoryInsideWorkspace(t *testing.T) {
	path := t.TempDir()
	runner := &fakeRunner{gitCommonDir: filepath.Join(path, ".git")}

	mounts, err := sandboxMounts(context.Background(), runner, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(mounts) != 1 || mounts[0] != path {
		t.Fatalf("sandbox mounts = %#v, want workspace only", mounts)
	}
}

func TestSandboxMountsExpandsAndDeduplicatesAdditionalMounts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := t.TempDir()
	runner := &fakeRunner{gitCommonDir: filepath.Join(path, ".git")}

	mounts, err := sandboxMounts(context.Background(), runner, path, []string{"~/shared", "", path, "~/shared"})
	if err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(home, "shared")
	want := []string{path, shared}
	if strings.Join(mounts, "\n") != strings.Join(want, "\n") {
		t.Fatalf("sandbox mounts = %#v, want %#v", mounts, want)
	}
	if _, err := os.Lstat(shared); !os.IsNotExist(err) {
		t.Fatalf("read-only sandbox mount planning created a directory: %v", err)
	}
}

func TestSandboxMountsRejectsRelativeAdditionalMount(t *testing.T) {
	path := t.TempDir()
	runner := &fakeRunner{gitCommonDir: filepath.Join(path, ".git")}

	_, err := sandboxMounts(context.Background(), runner, path, []string{"shared"})
	if err == nil || !strings.Contains(err.Error(), "must be absolute") {
		t.Fatalf("sandboxMounts() error = %v, want absolute path error", err)
	}
}

func TestCreateSessionUsesLinkedSandboxForHostPiTools(t *testing.T) {
	withWorkspaceGOOS(t, "darwin")
	path := filepath.Join(t.TempDir(), "repo", "small-fix")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{sbxListOutput: `[{"name":"existing-sandbox"}]`}

	created, err := CreateSessionWithOptions(context.Background(), runner, CreateSessionOptions{Path: path, SessionName: "repo-small-fix", SandboxName: "existing-sandbox"})
	if err != nil {
		t.Fatal(err)
	}

	if created.SandboxName != "existing-sandbox" {
		t.Fatalf("sandbox name = %q, want existing-sandbox", created.SandboxName)
	}
	assertCalled(t, runner.calls, "sbx", "ls --json")
	assertNotCalledContains(t, runner.calls, "sbx", "create")
	assertCalledContains(t, runner.calls, "tmux", "pi --session-id 'repo-small-fix'")
	assertCalledContains(t, runner.calls, "tmux", "require-sandbox")
	assertCalledContains(t, runner.calls, "tmux", "PI_SBX_REQUIRED_SANDBOX=existing-sandbox")
	assertNotCalledContains(t, runner.calls, "tmux", "sbx exec")
	assertNotCalledContains(t, runner.calls, "tmux", "PI_CODING_AGENT_SESSION_DIR=")
	assertNotCalledContains(t, runner.calls, "tmux", "pi --approve")
	assertNotCalledContains(t, runner.calls, "tmux", "new-window")
}

func TestSandboxCommandErrorSuggestsLoginForAuthFailure(t *testing.T) {
	err := sbxCommandError(errors.New("sbx create failed: docker Hub session has no access token (run 'sbx login' to refresh)"))
	if err == nil || err.Error() != "sbx is not signed in; run sbx login" {
		t.Fatalf("sbxCommandError() = %v, want login suggestion", err)
	}
}

func TestRemoveSessionKillsExistingSession(t *testing.T) {
	runner := &fakeRunner{hasSession: true}
	deleted, err := RemoveSession(context.Background(), runner, "repo-small-fix")
	if err != nil {
		t.Fatal(err)
	}
	if deleted.SessionName != "repo-small-fix" || deleted.Path != "" {
		t.Fatalf("unexpected deleted session: %#v", deleted)
	}
	assertCalled(t, runner.calls, "tmux", "has-session -t repo-small-fix")
	assertCalled(t, runner.calls, "tmux", "kill-session -t repo-small-fix")
}

func TestRemoveSessionIgnoresMissingSession(t *testing.T) {
	runner := &fakeRunner{}
	if _, err := RemoveSession(context.Background(), runner, "repo-small-fix"); err != nil {
		t.Fatal(err)
	}
	assertNotCalledContains(t, runner.calls, "tmux", "kill-session")
}

func TestRemoveWorktreeRefusesDirtyWorktree(t *testing.T) {
	runner := &dirtyRunner{}
	path := filepath.Join(t.TempDir(), "repo", "small-fix")
	if _, err := RemoveWorktree(context.Background(), runner, path, integration.CleanupSafe); err == nil {
		t.Fatal("RemoveWorktree() error = nil, want dirty worktree error")
	}
	assertNotCalledContains(t, runner.calls, "git", "worktree remove")
}

func TestRemoveWorktreeForceRemovesDirtyWorktree(t *testing.T) {
	runner := &dirtyRunner{}
	path := filepath.Join(t.TempDir(), "repo", "small-fix")
	if _, err := RemoveWorktree(context.Background(), runner, path, integration.CleanupConfirmed); err != nil {
		t.Fatal(err)
	}
	assertCalled(t, runner.calls, "git", "-C "+path+" worktree remove --force "+path)
}

func TestWorktreeNameSanitizesNames(t *testing.T) {
	if got, want := WorktreeName("feature/nested fix"), "feature-nested-fix"; got != want {
		t.Fatalf("WorktreeName() = %q, want %q", got, want)
	}
}

func TestWorktreeDirectoryNameIncludesRepository(t *testing.T) {
	if got, want := WorktreeDirectoryName("/repos/my.repo", "feature/nested fix"), "my-repo--feature-nested-fix"; got != want {
		t.Fatalf("WorktreeDirectoryName() = %q, want %q", got, want)
	}
}

func TestWorktreeDirectoryNameTruncatesWithStableHash(t *testing.T) {
	workspaceName := strings.Repeat("long-workspace-", 12)
	got := WorktreeDirectoryName("/repos/radar", workspaceName)
	if len(got) > maxWorktreeDirectoryNameLength {
		t.Fatalf("WorktreeDirectoryName() length = %d, want <= %d: %q", len(got), maxWorktreeDirectoryNameLength, got)
	}
	if !strings.HasPrefix(got, "radar--long-workspace-") {
		t.Fatalf("WorktreeDirectoryName() = %q, want readable prefix", got)
	}
	if got == WorktreeDirectoryName("/repos/radar", workspaceName+"other") {
		t.Fatalf("different long names produced the same directory name %q", got)
	}
	if got != WorktreeDirectoryName("/repos/radar", workspaceName) {
		t.Fatalf("WorktreeDirectoryName() is not deterministic")
	}
}

func TestBranchNameSanitizesNames(t *testing.T) {
	cases := map[string]string{
		"feature/nested fix": "feature-nested-fix",
		"...":                "workspace",
		"HEAD":               "workspace-HEAD",
	}
	for input, want := range cases {
		if got := BranchName(input); got != want {
			t.Fatalf("BranchName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSessionNameSanitizesNames(t *testing.T) {
	if got, want := SessionName("my.repo", "small fix"), "my-repo-small-fix"; got != want {
		t.Fatalf("SessionName() = %q, want %q", got, want)
	}
}

func TestSandboxNameSanitizesNames(t *testing.T) {
	if got, want := SandboxName("my.repo", "small fix"), "small-fix-1d922a0c"; got != want {
		t.Fatalf("SandboxName() = %q, want %q", got, want)
	}
}

func TestSandboxNameTruncatesLongNames(t *testing.T) {
	got := SandboxName("rb3ca-experience-center", "ABC-602 Page Asset variables displayed incorrectly for none asset based configurations")
	if len(got) > maxSandboxNameLength {
		t.Fatalf("SandboxName() length = %d, want <= %d: %q", len(got), maxSandboxNameLength, got)
	}
	if !strings.HasPrefix(got, "ABC-602-Page-Asset-variables-displayed-incorrectly") {
		t.Fatalf("SandboxName() = %q, want readable workspace prefix", got)
	}
	if !strings.Contains(got, "-") {
		t.Fatalf("SandboxName() = %q, want hash suffix", got)
	}
}

func assertSetupWindowIsDetached(t *testing.T, calls []call) {
	t.Helper()
	for _, call := range calls {
		args := strings.Join(call.args, " ")
		if call.name != "tmux" || !strings.Contains(args, "-n setup") {
			continue
		}
		for _, arg := range call.args {
			if arg == "-d" {
				return
			}
		}
		t.Fatalf("setup window was created in the foreground; call: %#v", call)
	}
	t.Fatalf("setup window was not created; calls: %#v", calls)
}

func assertCallOrder(t *testing.T, calls []call, first call, second call) {
	t.Helper()
	firstIndex := -1
	secondIndex := -1
	for i, actual := range calls {
		args := strings.Join(actual.args, " ")
		if firstIndex == -1 && actual.name == first.name && strings.HasPrefix(args, strings.Join(first.args, " ")) {
			firstIndex = i
		}
		if secondIndex == -1 && actual.name == second.name && strings.HasPrefix(args, strings.Join(second.args, " ")) {
			secondIndex = i
		}
	}
	if firstIndex == -1 || secondIndex == -1 || firstIndex >= secondIndex {
		t.Fatalf("expected %#v before %#v; calls: %#v", first, second, calls)
	}
}

func registeredMemberPath(t *testing.T, root, anchor string) string {
	t.Helper()
	registry, err := workspacegroup.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	group, found := workspacegroup.FindByContainingPath(registry, anchor)
	if !found || len(group.Members) == 0 {
		t.Fatalf("registered member for %s was not found: %+v", anchor, registry)
	}
	return group.Members[0].Path
}

// Check the complete command, not a joined-string prefix: omitted private
// mounts, extra broad mounts, argument splitting and duplicate creates must fail.
func assertExactSandboxCreate(t *testing.T, calls []call, cwd string, args ...string) {
	t.Helper()
	primary := slices.Index(args, cwd)
	if primary < 0 {
		t.Fatal("expected command has no primary workspace mount")
	}
	// Native planning sorts mounts before pinning the anchor first. Their
	// relative path ordering varies with the platform/fixture temp roots.
	// Normalize only the expectation, never the recorded command or mount set.
	slices.Sort(args[primary+1:])
	creates := 0
	for _, call := range calls {
		if call.name != "sbx" || len(call.args) == 0 || call.args[0] != "create" {
			continue
		}
		creates++
		if call.cwd != cwd || !slices.Equal(call.args, args) {
			t.Fatalf("sandbox create = (%q, %q), want (%q, %q)", call.cwd, call.args, cwd, args)
		}
	}
	if creates != 1 {
		t.Fatalf("sandbox create count = %d, want 1", creates)
	}
}

func TestExactSandboxCreateExpectedMountOrdering(t *testing.T) {
	for _, shared := range []string{"/fixture/000-shared", "/fixture/zzz-shared"} {
		t.Run(filepath.Base(shared), func(t *testing.T) {
			const anchor = "/fixture/anchor"
			const git = "/fixture/repo/.git"
			const task = "/fixture/task directory ' literal"
			// The real planner normalizes mounts, then native creation pins the
			// anchor first. Only expected trailing mounts may be sorted; the
			// recorded command remains untouched and is compared token for token.
			mounts := normalizeMountSet([]string{anchor, shared, git, task})
			args, err := sandboxCreateArgs(anchor, "fixture", SandboxKitConfig{Name: "fixture-kit"}, "", mounts)
			if err != nil {
				t.Fatal(err)
			}
			assertExactSandboxCreate(t, []call{{cwd: anchor, name: "sbx", args: args}}, anchor, "create", "--name", "fixture", "fixture-kit", anchor, shared, git, task)
		})
	}
}

// Bind the expected exchange mount to this fixture's original host-temp root
// and workspace identity, and its note mount to the persisted canonical note.
// Neither expected path comes from the recorded sandbox command.
func createdPrivateMounts(t *testing.T, root string, created Workspace) (string, string) {
	t.Helper()
	registry, err := workspacegroup.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	registered, found := workspacegroup.FindByID(registry, workspacegroup.ID(created.Path))
	shared := filepath.Join(os.Getenv(hostTempDirEnv), workspacegroup.SharedDirectoryParent, workspacegroup.ID(created.Path))
	if !found || registered.Path != created.Path || registered.Sandbox == nil || registered.Sandbox.Name != created.SandboxName || registered.Sandbox.SharedDirectory != shared || registered.NotePath == "" {
		t.Fatalf("created sandbox registration lost private mount identity: %+v", registered)
	}
	for _, path := range []string{filepath.Dir(shared), shared} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Fatalf("private exchange directory %q is not a real 0700 directory: %v", path, err)
		}
	}
	note, err := os.Readlink(filepath.Join(created.Path, "notes.md"))
	if err != nil || note != registered.NotePath {
		t.Fatalf("canonical note link = %q, want %q: %v", note, registered.NotePath, err)
	}
	if info, err := os.Stat(note); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("canonical note is not a regular file: %v", err)
	}
	return shared, filepath.Dir(note)
}

func assertCalled(t *testing.T, calls []call, name string, argsPrefix string) {
	t.Helper()
	for _, call := range calls {
		if call.name == name && strings.HasPrefix(strings.Join(call.args, " "), argsPrefix) {
			return
		}
	}
	t.Fatalf("%s %s was not called; calls: %#v", name, argsPrefix, calls)
}

func assertCalledContains(t *testing.T, calls []call, name string, argsPart string) {
	t.Helper()
	for _, call := range calls {
		if call.name == name && strings.Contains(strings.Join(call.args, " "), argsPart) {
			return
		}
	}
	t.Fatalf("%s containing %s was not called; calls: %#v", name, argsPart, calls)
}

func assertNotCalled(t *testing.T, calls []call, name string) {
	t.Helper()
	for _, call := range calls {
		if call.name == name {
			t.Fatalf("%s was called unexpectedly; calls: %#v", name, calls)
		}
	}
}

func assertNotCalledContains(t *testing.T, calls []call, name string, argsPart string) {
	t.Helper()
	for _, call := range calls {
		if call.name == name && strings.Contains(strings.Join(call.args, " "), argsPart) {
			t.Fatalf("%s containing %s was called unexpectedly; calls: %#v", name, argsPart, calls)
		}
	}
}

func withWorkspaceGOOS(t *testing.T, value string) {
	t.Helper()
	previousWSL := workspaceWSL
	workspaceWSL = false
	t.Cleanup(func() { workspaceWSL = previousWSL })
	previous := workspaceGOOS
	workspaceGOOS = value
	t.Cleanup(func() { workspaceGOOS = previous })
}

type dirtyRunner struct {
	fakeRunner
}

func (r *dirtyRunner) Run(ctx context.Context, cwd string, name string, args ...string) (string, error) {
	if name == "git" && len(args) > 3 && args[len(args)-2] == "status" && args[len(args)-1] == "--porcelain" {
		r.calls = append(r.calls, call{cwd: cwd, name: name, args: args})
		return "?? .env", nil
	}
	return r.fakeRunner.Run(ctx, cwd, name, args...)
}

func testNoteAuthor(t *testing.T) obsidian.Source {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "state.db"))
	t.Helper()
	vault := t.TempDir()
	if err := os.Mkdir(filepath.Join(vault, ".obsidian"), 0o755); err != nil {
		t.Fatal(err)
	}
	return obsidian.NewSourceAt(vault)
}

func TestWSLManagedWorkspaceFailsBeforeProvisioning(t *testing.T) {
	withWorkspaceGOOS(t, "linux")
	workspaceWSL = true
	root := t.TempDir()
	repository := filepath.Join(root, "repository")
	if err := os.Mkdir(repository, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, ".radar.yaml"), []byte(`sbx:
  enabled: true`), 0600); err != nil {
		t.Fatal(err)
	}
	runner := &windowsOnlyRunner{fakeRunner: fakeRunner{repo: repository}}
	_, err := Create(context.Background(), runner, CreateOptions{
		NoteAuthor: testNoteAuthor(t), BranchMode: integration.WorkspaceBranchNew,
		Repo: repository, Name: "ABC-123", Base: "origin/main", WorkspaceRoot: filepath.Join(root, "workspaces"),
	})
	if err == nil || !strings.Contains(err.Error(), "Windows SBX") {
		t.Fatalf("got %v", err)
	}
	assertNotCalled(t, runner.calls, "sbx")
	assertNotCalled(t, runner.calls, "sbx.exe")
	assertNotCalled(t, runner.calls, "tmux")
	if _, err := os.Stat(filepath.Join(root, "workspaces", "ABC-123")); !os.IsNotExist(err) {
		t.Fatalf("created workspace anchor: %v", err)
	}
	runner.calls = nil
	_, err = CreateSessionWithOptions(context.Background(), runner, CreateSessionOptions{Path: repository})
	if err == nil || !strings.Contains(err.Error(), "Windows SBX") || len(runner.calls) != 0 {
		t.Fatalf("session provisioned: %v, %+v", err, runner.calls)
	}
}

func TestInstallAdviceCacheFailureDoesNotPreventPiSession(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.WriteFile(filepath.Join(cache, "radar"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	_, err := CreateSessionWithOptions(context.Background(), runner, CreateSessionOptions{
		Path: t.TempDir(), SessionName: "optional-advice", InitialPrompt: "Review ABC-123",
	})
	if err != nil {
		t.Fatal(err)
	}
	assertCalledContains(t, runner.calls, "tmux", "pi --session-id 'optional-advice'")
	assertCalledContains(t, runner.calls, "tmux", "'Review ABC-123'")
	assertNotCalledContains(t, runner.calls, "tmux", "--extension")
}

type windowsOnlyRunner struct{ fakeRunner }

func (r *windowsOnlyRunner) LookPath(name string) error {
	if name == "sbx" {
		return errors.New("missing native SBX")
	}
	return nil
}

func TestSandboxExistsParsesListArray(t *testing.T) {
	for _, tt := range []struct {
		name, output  string
		want, wantErr bool
	}{
		{"empty", `[]`, false, false},
		{"matching", `[{"name":"ABC-456"},{"name":"ABC-123"}]`, true, false},
		{"missing", `[{"name":"ABC-456"}]`, false, false},
		{"malformed", `[`, false, true},
		{"old wrapper", `{"sandboxes":[]}`, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fakeRunner{sbxListOutput: tt.output}
			got, err := sandboxExists(context.Background(), runner, "ABC-123")
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Fatalf("sandboxExists() = %v, %v", got, err)
			}
			if tt.wantErr && !strings.Contains(err.Error(), "unexpected sbx list output") {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(runner.calls) != 1 {
				t.Fatalf("calls = %+v", runner.calls)
			}
			assertCalled(t, runner.calls, "sbx", "ls --json")
		})
	}
}
