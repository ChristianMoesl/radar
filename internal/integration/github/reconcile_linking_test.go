package github

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"radar/internal/integration"
	gitsource "radar/internal/integration/git"
	"radar/internal/integration/workspace"
	"radar/internal/integration/workspace/group"
	"radar/internal/linking"
	"radar/internal/protocol"
	"radar/internal/state"
)

func TestStackedPullRequestKeepsWorkspaceBundlesSeparate(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	store, err := state.NewStore(testLogger())
	if err != nil {
		t.Fatal(err)
	}
	var tasks []protocol.Task
	for _, key := range []string{"ABC-1", "ABC-2"} {
		for _, source := range []string{"jira", "git", "workspace", "sbx"} {
			ref := protocol.SourceRef{ID: source + ":" + key, EntityID: source + ":" + key, Source: source,
				Role: protocol.SourceRefRoleAuthoritative, Title: key, Signal: "in_progress",
				LinkingKeys: []string{linking.MarkKey(key)}}
			if source == "git" {
				ref.LinkingKeys = append(ref.LinkingKeys, linking.BranchKey("acme/app", key+"-work"))
			}
			tasks = append(tasks, taskForLinkingTest(ref))
		}
	}
	store.SetTasks(tasks)
	for range 2 {
		ref := githubPullRequestRef("github:pr:acme/app:7", "acme/app", 7, "ABC-1 base issue", "https://github.com/acme/app/pull/7", "open PR", "ABC-2-work")
		ref.Metadata = map[string]string{"body": "ABC-1", "commit_marks": "ABC-1"}
		pullRequests := []protocol.Task{taskForLinkingTest(ref)}
		applyLinkingMarks(pullRequests, linking.NewMarkMatcher([]string{"ABC"}), "")
		store.SetTasksForSources(pullRequests, []string{"github"})
		if got := store.Tasks(); len(got) != 2 {
			t.Fatalf("stacked PR merged independent tasks: %+v", got)
		}
		for _, task := range store.Tasks() {
			if !taskHasSourceRef(task, ref.ID) {
				continue
			}
			for _, linked := range task.SourceRefs {
				if slices.Contains(linked.LinkingKeys, "mark:ABC-1") {
					t.Fatalf("PR joined its base issue's bundle: %+v", task)
				}
			}
		}
	}
}

func TestReconciledWorktreeDoesNotTransferJiraTaskOwnership(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	if _, err := exec.LookPath("fd"); err != nil {
		t.Skip("fd not found")
	}

	ctx := context.Background()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sources := filepath.Join(tmp, "sources")
	workspaceRoot := filepath.Join(tmp, "workspaces")
	primaryRepo := filepath.Join(sources, "primary")
	anchor := filepath.Join(workspaceRoot, "work")
	primaryPath := filepath.Join(anchor, "primary--work")

	initLinkingRepository(t, ctx, primaryRepo, "https://github.com/acme/primary.git")
	runLinkingGit(t, ctx, primaryRepo, "branch", "ABC-2-work")
	if err := os.MkdirAll(filepath.Dir(primaryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	runLinkingGit(t, ctx, primaryRepo, "worktree", "add", "-b", "work", primaryPath, "HEAD")

	group := workspacegroup.Workspace{
		ID: workspacegroup.ID(anchor), Name: "work", Path: anchor, TaskLinkingKey: "mark:ABC-1",
		Members: []workspacegroup.Member{{Repository: primaryRepo, Path: primaryPath, Branch: "work", SetupScheduled: true}},
	}
	if err := workspacegroup.Save(workspaceRoot, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{group}}); err != nil {
		t.Fatal(err)
	}

	configHome := filepath.Join(tmp, "config")
	if err := os.MkdirAll(filepath.Join(configHome, "radar"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `{linking_mark_prefixes: ["ABC"],workspace: {root_dir: "` + workspaceRoot + `"},"repository_dirs":["` + sources + `"]}`
	if err := os.WriteFile(filepath.Join(configHome, "radar", "config.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("RADAR_STATE", filepath.Join(tmp, "state.json"))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	pr := githubPullRequestRef("github:pr:acme/primary:7", "acme/primary", 7, "Feature without ticket", "https://github.com/acme/primary/pull/7", "open PR", "ABC-2-work")
	prTasks := []protocol.Task{taskForLinkingTest(pr)}
	applyLinkingMarks(prTasks, linking.NewMarkMatcher([]string{"ABC"}), "")
	pr = prTasks[0].SourceRefs[0]
	jira := func(key string) protocol.SourceRef {
		return protocol.SourceRef{ID: "jira:issue:" + key, EntityID: "jira:issue:" + key, Source: "jira", Kind: "issue",
			Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkItem,
			Authority: protocol.SourceRefAuthorityContributing, CanonicalKey: "jira:issue:" + key, LinkingKeys: []string{linking.MarkKey(key)}}
	}
	owner, other := jira("ABC-1"), jira("ABC-2")
	anchors := (workspace.Source{}).Collect(ctx, integration.CollectRequest{Logger: logger})
	if !anchors.Complete || len(anchors.Observations) != 1 {
		t.Fatalf("anchors=%+v", anchors)
	}
	anchorRef := anchors.Observations[0].Ref
	initialWorktrees, status := gitsource.FetchWorktrees(ctx, logger, linking.NewMarkMatcher([]string{"ABC"}))
	if status.Status != "ok" || len(initialWorktrees) != 1 {
		t.Fatalf("initial worktrees=%+v status=%+v", initialWorktrees, status)
	}
	store.SetTasks([]protocol.Task{
		taskForLinkingTest(pr),
		taskForLinkingTest(initialWorktrees[0]),
		taskForLinkingTest(owner), taskForLinkingTest(other), taskForLinkingTest(anchorRef),
	})
	if tasks := store.Tasks(); len(tasks) != 2 {
		t.Fatalf("tasks before reconciliation=%+v, want separate PR and workspace tasks", tasks)
	}

	inspected, err := workspace.InspectWorkspace(ctx, workspace.ExecRunner{}, primaryPath, workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	desired := inspected.Desired
	desired.Worktrees = append(desired.Worktrees, integration.DesiredWorkspaceWorktree{
		Repository: primaryRepo, BranchMode: integration.WorkspaceBranchExisting, Branch: "ABC-2-work",
	})
	request := integration.WorkspaceReconcileRequest{
		Workspace: primaryPath, WorkspaceRoot: workspaceRoot, Revision: inspected.Revision, Desired: desired,
	}
	plan, err := (workspace.Source{}).PreviewReconcile(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	request.ExpectedPlanID = plan.PlanID
	result, err := (workspace.Source{}).ApplyReconcile(ctx, nil, request)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.WorktreesAdded != 1 {
		t.Fatalf("reconciliation result=%+v", result)
	}

	refreshedWorktrees, status := gitsource.FetchWorktrees(ctx, logger, linking.NewMarkMatcher([]string{"ABC"}))
	if status.Status != "ok" || len(refreshedWorktrees) != 2 {
		t.Fatalf("refreshed worktrees=%+v status=%+v", refreshedWorktrees, status)
	}
	localTasks := make([]protocol.Task, 0, len(refreshedWorktrees))
	if refreshedWorktrees[0].ID == refreshedWorktrees[1].ID {
		t.Fatalf("duplicate refreshed worktrees: %+v", refreshedWorktrees)
	}
	for _, ref := range refreshedWorktrees {
		localTasks = append(localTasks, taskForLinkingTest(ref))
	}
	store.SetTasksForSources(localTasks, []string{"git"})

	assertOwnership := func(memberPresent bool) {
		t.Helper()
		tasks := store.Tasks()
		if len(tasks) != 2 {
			t.Fatalf("membership merged independent Jira tasks: %+v", tasks)
		}
		for _, task := range tasks {
			if taskHasSourceRef(task, owner.ID) {
				if !taskHasSourceRef(task, anchorRef.ID) || !taskHasSourceRef(task, initialWorktrees[0].ID) || taskHasSourceRef(task, pr.ID) || taskHasSourceRef(task, other.ID) {
					t.Fatalf("workspace owner changed: %+v", task)
				}
				if taskHasSourceRef(task, "git:worktree:"+plan.Changes[0].Path) != memberPresent {
					t.Fatalf("member projection changed: %+v", task)
				}
			} else if !taskHasSourceRef(task, other.ID) || !taskHasSourceRef(task, pr.ID) || len(task.SourceRefs) != 2 {
				t.Fatalf("other issue acquired workspace association or lost its PR: %+v", task)
			}
		}
	}
	assertOwnership(true)
	// Repeated collection and persistent-store reload must not recreate a bridge.
	for range 2 {
		store.SetTasksForSources(localTasks, []string{"git"})
		assertOwnership(true)
	}
	store, err = state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	assertOwnership(true)
	// A normal resource edit removes the added member without splitting records.
	inspected, err = workspace.InspectWorkspace(ctx, workspace.ExecRunner{}, primaryPath, workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	desired = inspected.Desired
	desired.Worktrees = slices.DeleteFunc(desired.Worktrees, func(w integration.DesiredWorkspaceWorktree) bool { return w.Branch == "ABC-2-work" })
	request = integration.WorkspaceReconcileRequest{Workspace: primaryPath, WorkspaceRoot: workspaceRoot, Revision: inspected.Revision, Desired: desired}
	removal, err := (workspace.Source{}).PreviewReconcile(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	request.ExpectedPlanID = removal.PlanID
	removed, err := (workspace.Source{}).ApplyReconcile(ctx, nil, request)
	if err != nil || !removed.OK || removed.WorktreesRemoved != 1 {
		t.Fatalf("remove=%+v err=%v", removed, err)
	}
	refreshedWorktrees, status = gitsource.FetchWorktrees(ctx, logger, linking.NewMarkMatcher([]string{"ABC"}))
	if status.Status != "ok" || len(refreshedWorktrees) != 1 {
		t.Fatalf("removed worktrees=%+v status=%+v", refreshedWorktrees, status)
	}
	store.SetTasksForSources([]protocol.Task{taskForLinkingTest(refreshedWorktrees[0])}, []string{"git"})
	store.SetTasksForSources([]protocol.Task{taskForLinkingTest(pr)}, []string{"github"})
	assertOwnership(false)
	store, err = state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	assertOwnership(false)
	loaded, err := workspacegroup.Load(workspaceRoot)
	if err != nil || len(loaded.Workspaces) != 1 || loaded.Workspaces[0].TaskLinkingKey != "mark:ABC-1" {
		t.Fatalf("workspace ownership registry changed: %+v err=%v", loaded, err)
	}
}

func initLinkingRepository(t *testing.T, ctx context.Context, path, origin string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	runLinkingGit(t, ctx, filepath.Dir(path), "init", filepath.Base(path))
	runLinkingGit(t, ctx, path, "config", "user.name", "Radar Test")
	runLinkingGit(t, ctx, path, "config", "user.email", "radar@example.test")
	if err := os.WriteFile(filepath.Join(path, "README.md"), []byte("test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runLinkingGit(t, ctx, path, "add", "README.md")
	runLinkingGit(t, ctx, path, "commit", "-m", "initial")
	runLinkingGit(t, ctx, path, "remote", "add", "origin", origin)
}

func runLinkingGit(t *testing.T, ctx context.Context, directory string, args ...string) {
	t.Helper()
	command := exec.CommandContext(ctx, "git", args...)
	command.Dir = directory
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_DATE=2026-01-01T12:00:00Z",
		"GIT_COMMITTER_DATE=2026-01-01T12:00:00Z",
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, output)
	}
}

func taskForLinkingTest(ref protocol.SourceRef) protocol.Task {
	return protocol.Task{Title: ref.Title, Repo: ref.Repo, Attention: "in_progress", SourceRefs: []protocol.SourceRef{ref}}
}

func taskHasSourceRef(task protocol.Task, id string) bool {
	for _, ref := range task.SourceRefs {
		if ref.ID == id {
			return true
		}
	}
	return false
}
