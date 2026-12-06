package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/app"
	"radar/internal/integration"
	"radar/internal/integration/contracttest"
	"radar/internal/integration/github"
	"radar/internal/integration/jira"
	"radar/internal/protocol"
	"radar/internal/state"
)

func TestCollectEndToEndKeepsLinkedWorkActiveWhenGitHubPRIsDone(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	tmp := t.TempDir()

	setupIsolatedEnvironment(t, tmp)
	setupFakeGitHubCLI(t, tmp, "feature/linked-work", "Related https://jira.example.test/browse/XYZ-123")
	jiraServer := setupFakeJira(t)
	setupGitWorktree(t, ctx, tmp)

	contracttest.InstallTWGFixture(t, jiraServer.URL)

	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}

	integrations := app.DefaultIntegrations()
	first := Collect(ctx, nil, logger, integrations.Sources())
	store.SetTasks(first.Tasks)
	firstTasks := store.Tasks()
	active := taskBySourceRef(firstTasks, "github:pr:acme/app:7")
	if active == nil {
		t.Fatalf("first collect did not include GitHub PR; tasks=%+v", firstTasks)
	}
	if active.Attention != "in_progress" {
		t.Fatalf("linked task = %s/%s, want in_progress", active.Kind, active.Attention)
	}
	assertHasSourceRef(t, *active, "github:pr:acme/app:7")
	assertHasSourceRef(t, *active, "jira:issue:XYZ-123")
	assertHasSourceRefPrefix(t, *active, "git:worktree:")

	if sourceStatus(first.Sources, "jira").SourceRefCount != 1 {
		t.Fatalf("jira source status = %+v, want one source ref", sourceStatus(first.Sources, "jira"))
	}
	if sourceStatus(first.Sources, "git").SourceRefCount < 1 {
		t.Fatalf("git source status = %+v, want at least one source ref", sourceStatus(first.Sources, "git"))
	}

	if err := os.WriteFile(filepath.Join(tmp, "gh-mode"), []byte("closed"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := Collect(ctx, firstTasks, logger, integrations.Sources())
	store.SetTasks(second.Tasks)
	secondTasks := store.Tasks()
	activeLinked := taskBySourceRef(secondTasks, "github:pr:acme/app:7")
	if activeLinked == nil {
		t.Fatalf("second collect did not keep closed GitHub PR; tasks=%+v", secondTasks)
	}
	if activeLinked.Attention != "in_progress" {
		t.Fatalf("linked task = %s/%s/%s, want active work to remain in_progress", activeLinked.Kind, activeLinked.Attention, activeLinked.Reason)
	}
	assertHasSourceRef(t, *activeLinked, "jira:issue:XYZ-123")
	assertHasSourceRefPrefix(t, *activeLinked, "git:worktree:")
}

func setupIsolatedEnvironment(t *testing.T, tmp string) {
	t.Helper()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("TMUX", "")
	configPath := filepath.Join(tmp, "config", "radar", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte(`linking_mark_prefixes:
  - XYZ
jira:
  base_url: https://jira.example.test
  cloud_id: cloud-fixture
  profile: radar
  account_id: fixture-account`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func setupFakeGitHubCLI(t *testing.T, tmp, branch, description string) {
	t.Helper()
	bin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	modeFile := filepath.Join(tmp, "gh-mode")
	if err := os.WriteFile(modeFile, []byte("open"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`#!/bin/sh
set -eu
mode=$(cat %q)
if [ "$1 $2" = "auth token" ]; then
  printf "test-token\n"
  exit 0
fi
if [ "$1" = "api" ] && [ "$2" = "rate_limit" ]; then
  cat <<'JSON'
{"resources":{"core":{"limit":5000,"remaining":4999,"reset":4102444800},"search":{"limit":30,"remaining":30,"reset":4102444800},"graphql":{"limit":5000,"remaining":4999,"reset":4102444800}}}
JSON
  exit 0
fi
if [ "$1" = "api" ] && [ "$2" = "graphql" ]; then
  case "$*" in
    *"commits(first: 100"*)
      printf '%%s\n' '{"data":{"repository":{"pullRequest":{"number":7,"url":"https://github.com/acme/app/pull/7","headRefName":"feature/linked-work","headRefOid":"head7","commits":{"totalCount":1,"nodes":[{"commit":{"oid":"head7","message":"Ship XYZ-123"}}],"pageInfo":{"hasNextPage":false}}}}}}'
      exit 0 ;;
  esac
  if [ "$mode" = "open" ]; then
    cat <<'JSON'
{"data":{"viewer":{"login":"octo"},"reviewRequested":{"nodes":[],"pageInfo":{"hasNextPage":false}},"authored":{"nodes":[{"number":7,"title":"Ship linked work","url":"https://github.com/acme/app/pull/7","state":"OPEN","isDraft":false,"headRefName":%s,"headRefOid":"head7","body":%s,"author":{"login":"octo"},"repository":{"nameWithOwner":"acme/app"},"comments":{"nodes":[]},"reviews":{"nodes":[]},"reviewThreads":{"nodes":[]}}]},"participated":{"nodes":[]}}}
JSON
  else
    cat <<'JSON'
{"data":{"viewer":{"login":"octo"},"reviewRequested":{"nodes":[],"pageInfo":{"hasNextPage":false}},"authored":{"nodes":[]},"participated":{"nodes":[]}}}
JSON
  fi
  exit 0
fi
if [ "$1" = "api" ] && [ "$2" = "/repos/acme/app/pulls/7" ]; then
  printf '{"html_url":"https://github.com/acme/app/pull/7","state":"closed","merged":true,"closed_at":"%%s","requested_reviewers":[]}\n' "$(date -u +%%Y-%%m-%%dT12:00:00Z)"
  exit 0
fi
echo "unexpected gh args: $*" >&2
exit 1
`, modeFile, fixtureJSONString(branch), fixtureJSONString(description))
	path := filepath.Join(bin, "gh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func fixtureJSONString(value string) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func setupFakeJira(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/jql":
			_, _ = w.Write([]byte(`{"issues":[{"id":"10001","key":"XYZ-123","fields":{"summary":"Ship linked work","issuetype":{"name":"Story"},"priority":{"name":"High"},"status":{"name":"In Progress","statusCategory":{"key":"indeterminate","name":"In Progress"}}}}]}`))
		default:
			t.Errorf("unexpected Jira request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func setupGitWorktree(t *testing.T, ctx context.Context, tmp string) {
	t.Helper()
	repo := filepath.Join(tmp, "repo")
	wt := filepath.Join(tmp, "data", "radar", "workspaces", "repo--linked")
	runGit(t, ctx, tmp, "init", repo)
	runGit(t, ctx, repo, "config", "user.email", "radar@example.test")
	runGit(t, ctx, repo, "config", "user.name", "Radar Test")
	runGit(t, ctx, repo, "remote", "add", "origin", "https://github.com/acme/app.git")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, ctx, repo, "add", "README.md")
	runGit(t, ctx, repo, "commit", "-m", "initial")
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, ctx, repo, "worktree", "add", "-b", "feature/linked-work", wt)
}

func runGit(t *testing.T, ctx context.Context, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, output)
	}
}

func taskBySourceRef(tasks []protocol.Task, id string) *protocol.Task {
	for i := range tasks {
		for _, ref := range tasks[i].SourceRefs {
			if ref.ID == id {
				return &tasks[i]
			}
		}
	}
	return nil
}

func assertHasSourceRef(t *testing.T, task protocol.Task, id string) {
	t.Helper()
	for _, ref := range task.SourceRefs {
		if ref.ID == id {
			return
		}
	}
	t.Fatalf("task %q missing source ref %q; refs=%+v", task.Title, id, task.SourceRefs)
}

func assertHasSourceRefPrefix(t *testing.T, task protocol.Task, prefix string) {
	t.Helper()
	for _, ref := range task.SourceRefs {
		if strings.HasPrefix(ref.ID, prefix) {
			return
		}
	}
	t.Fatalf("task %q missing source ref prefix %q; refs=%+v", task.Title, prefix, task.SourceRefs)
}

func sourceStatus(statuses []protocol.SourceStatus, name string) protocol.SourceStatus {
	for _, status := range statuses {
		if status.Name == name {
			return status
		}
	}
	return protocol.SourceStatus{}
}

func TestTWGFixtureProcess(t *testing.T) { contracttest.RunTWGFixtureProcess(t) }

func TestConfiguredJiraFooterAdoptsBlockedPRWithoutMovingWorkspace(t *testing.T) {
	tmp := t.TempDir()
	setupIsolatedEnvironment(t, tmp)
	configPath := filepath.Join(tmp, "config", "radar", "config.yaml")
	cfg, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, append(cfg, []byte("\ngithub:\n  pr_description_jira_ref: 'refs: {key}'\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	setupFakeGitHubCLI(t, tmp, "feat-XYZ-123-work", "Optional follow-up XYZ-99\nrefs: XYZ-456")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var query struct{ JQL string }
		if r.URL.Path != "/search/jql" || json.NewDecoder(r.Body).Decode(&query) != nil {
			t.Errorf("unexpected Jira request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		key := "XYZ-123"
		if strings.Contains(query.JQL, "XYZ-456") {
			key = "XYZ-456"
		}
		if strings.Contains(query.JQL, "XYZ-99") {
			t.Errorf("incidental description mention was queried: %s", query.JQL)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"issues":[{"id":"%s","key":"%s","fields":{"summary":"Issue %s","issuetype":{"name":"Task"},"status":{"name":"In Progress","statusCategory":{"key":"indeterminate"}}}}]}`, strings.TrimPrefix(key, "XYZ-"), key, key)
	}))
	t.Cleanup(server.Close)
	contracttest.InstallTWGFixture(t, server.URL)
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	const noteA, noteB = "obsidian:task:a", "obsidian:task:b"
	const worktree, pr = "git:worktree:/fixture/registered", "github:pr:acme/app:7"
	owner := func(id string, keys ...string) protocol.Task {
		return protocol.Task{Title: id, Attention: "in_progress", SourceRefs: []protocol.SourceRef{{
			ID: id, CanonicalKey: id, Source: "obsidian", Kind: "task", Authored: true, Role: protocol.SourceRefRoleAuthoritative,
			Lifecycle: protocol.SourceRefLifecycleWorkItem, Authority: protocol.SourceRefAuthorityPrimary, LinkingKeys: keys,
		}}}
	}
	// The exact branch exists in the registered workspace, but its ownership
	// keys are workspace-only. A separate retained branch alias creates the
	// competing path that makes the PR's two inferred joins unsafe together.
	branchAlias := "branch:acme/app:feat-XYZ-123-work"
	store.SetTasks([]protocol.Task{owner(noteA, "mark:XYZ-123", "workspace-group:a"), owner(noteB, "source-ref:jira:issue:jira:issue:XYZ-456", branchAlias), {
		Title: "Registered member", Attention: "in_progress", SourceRefs: []protocol.SourceRef{{
			ID: worktree, Source: "git", Kind: "worktree", Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkspace,
			Branch: "feat-XYZ-123-work", WorkspaceID: "a", LinkingKeys: []string{"workspace-group:a"},
		}},
	}})
	refresh := func(store *state.Store) []protocol.Task {
		collected := CollectRemote(context.Background(), store.CollectionTasks(), logger, []integration.Source{github.NewSource(), jira.Source{}})
		store.SetCollection(collected.Tasks, collected.SourceNames, collected.Sources, collected.Complete)
		return store.Tasks()
	}
	first := refresh(store)
	standalone := taskBySourceRef(first, pr)
	if standalone == nil || len(standalone.SourceRefs) != 1 || !standalone.SourceRefs[0].FallbackLinkBlocked || taskBySourceRef(first, "jira:issue:XYZ-456") != nil {
		t.Fatalf("PR must wait for the discovered issue: %+v", first)
	}
	assertLinked := func(tasks []protocol.Task) {
		t.Helper()
		left, right, linked := taskBySourceRef(tasks, noteA), taskBySourceRef(tasks, noteB), taskBySourceRef(tasks, pr)
		if left == nil || right == nil || linked == nil || left.ID == right.ID || linked.ID != right.ID {
			t.Fatalf("adoption changed the authored owners or failed: %+v", tasks)
		}
		assertHasSourceRef(t, *left, worktree)
		assertHasSourceRef(t, *left, "jira:issue:XYZ-123")
		assertHasSourceRef(t, *right, "jira:issue:XYZ-456")
		count := 0
		for _, task := range tasks {
			for _, ref := range task.SourceRefs {
				if ref.ID == pr {
					count++
				}
			}
		}
		if count != 1 {
			t.Fatalf("PR appeared %d times", count)
		}
	}
	assertLinked(refresh(store))
	store, err = state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	assertLinked(refresh(store))
}
