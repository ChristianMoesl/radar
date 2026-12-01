package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/integration/github"
	"radar/internal/integration/obsidian"
	"radar/internal/protocol"
	"radar/internal/state"
	"radar/internal/taskservice"
)

func TestWatchOldRevisionReturnsTasksImmediately(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	store.SetTasks([]protocol.Task{{Title: "one", Attention: "attention", SourceRefs: []protocol.SourceRef{{ID: "github:pr:org/repo:1", Source: "github", Kind: "pull_request", Role: protocol.SourceRefRoleAuthoritative}}}})

	server, client := net.Pipe()
	done := make(chan struct{})
	s := New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New(nil))
	go func() {
		defer close(done)
		s.handle(server)
	}()
	if err := json.NewEncoder(client).Encode(protocol.Request{Method: "watch:0", WatchDaemonID: store.DaemonID()}); err != nil {
		t.Fatal(err)
	}
	var response protocol.Response
	if err := json.NewDecoder(client).Decode(&response); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	<-done

	if !response.OK || response.Revision != 1 || len(response.Tasks) != 1 {
		t.Fatalf("watch response = %+v, want revision 1 with tasks", response)
	}
}

func TestWatchCurrentRevisionTimesOutWithoutTasks(t *testing.T) {
	previousTimeout := watchTimeout
	watchTimeout = 10 * time.Millisecond
	defer func() { watchTimeout = previousTimeout }()

	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	store.SetTasks([]protocol.Task{{Title: "one", Attention: "attention", SourceRefs: []protocol.SourceRef{{ID: "github:pr:org/repo:1", Source: "github", Kind: "pull_request", Role: protocol.SourceRefRoleAuthoritative}}}})

	server, client := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New(nil)).handle(server)
	}()
	if err := json.NewEncoder(client).Encode(protocol.Request{Method: "watch:1", WatchDaemonID: store.DaemonID()}); err != nil {
		t.Fatal(err)
	}
	var response protocol.Response
	if err := json.NewDecoder(client).Decode(&response); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	<-done

	if !response.OK || response.Revision != 1 || response.Tasks != nil {
		t.Fatalf("watch timeout response = %+v, want revision only", response)
	}
}

func TestRefreshLocalOnlyCollectsLocalSources(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	fullRefreshes := 0
	localRefreshes := 0
	serverConn, clientConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		New(store, logger, func() { fullRefreshes++ }, nil, nil, integration.NewRegistry(), cleanup.New(nil)).
			SetLocalRefresh(func() { localRefreshes++ }).
			handle(serverConn)
	}()
	if _, err := clientConn.Write([]byte("{\"method\":\"refresh-local\"}\n")); err != nil {
		t.Fatal(err)
	}
	var response protocol.Response
	if err := json.NewDecoder(clientConn).Decode(&response); err != nil {
		t.Fatal(err)
	}
	_ = clientConn.Close()
	<-done

	if !response.OK || localRefreshes != 1 || fullRefreshes != 0 {
		t.Fatalf("response=%+v local=%d full=%d, want one local refresh only", response, localRefreshes, fullRefreshes)
	}
}

func TestStructuredTaskMutations(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	if err := os.MkdirAll(filepath.Join(configHome, "radar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "radar", "config.yaml"), []byte(fmt.Sprintf(`{workspace: {root_dir: %q},linking_mark_prefixes: ["ABC"]}`, filepath.Join(t.TempDir(), "workspaces"))), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	vault := filepath.Join(t.TempDir(), "Work")
	if err := os.MkdirAll(filepath.Join(vault, ".obsidian"), 0o755); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	source := obsidian.NewSourceAt(vault)
	registry := integration.NewRegistry(source)
	tasks := taskservice.New(store, logger, registry)
	serverConn, clientConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		New(store, logger, nil, nil, nil, registry, cleanup.New(nil)).SetTaskMutation(tasks.MutateTask).SetTaskDeletion(tasks.PreviewDeleteTask, tasks.DeleteTask).handle(serverConn)
	}()
	encoder := json.NewEncoder(clientConn)
	decoder := json.NewDecoder(clientConn)
	requests := []protocol.Request{
		{Method: "task-create", TaskMutation: &protocol.TaskMutation{Title: "Write release notes"}},
		{Method: "task-done", TaskMutation: &protocol.TaskMutation{TaskID: 1}},
		{Method: "task-reopen", TaskMutation: &protocol.TaskMutation{TaskID: 1}},
		{Method: "task-priority", TaskMutation: &protocol.TaskMutation{TaskID: 1, Priority: "urgent"}},
		{Method: "task-priority", TaskMutation: &protocol.TaskMutation{TaskID: 1, Priority: "normal"}},
		{Method: "task-mute", TaskMutation: &protocol.TaskMutation{TaskID: 1}},
		{Method: "task-unmute", TaskMutation: &protocol.TaskMutation{TaskID: 1}},
	}
	var revision int64
	for _, request := range requests {
		if err := encoder.Encode(request); err != nil {
			t.Fatal(err)
		}
		var response protocol.Response
		if err := decoder.Decode(&response); err != nil {
			t.Fatal(err)
		}
		if !response.OK || response.Task == nil || response.Task.ID != 1 {
			t.Fatalf("response for %s = %+v", request.Method, response)
		}
		if len(response.Tasks) != 1 || response.Summary == nil || response.Revision <= revision {
			t.Fatalf("mutation did not return a fresh task projection: %+v", response)
		}
		revision = response.Revision
		if (response.Task.Attention == "done") != (request.Method == "task-done") {
			t.Fatalf("incorrect lifecycle in mutation response: %+v", response.Task)
		}
		if request.Method == "task-priority" && response.Task.SourceRefs[0].Metadata["priority"] != request.TaskMutation.Priority {
			t.Fatalf("incorrect priority in mutation response: %+v", response.Task)
		}
		if response.Task.Muted != (request.Method == "task-mute") {
			t.Fatalf("incorrect mute preference in mutation response: %+v", response.Task)
		}
		if request.Method == "task-mute" && (response.Summary.Muted != 1 || response.Summary.LowPriority != 0 || response.Task.Attention != "low_priority") {
			t.Fatalf("mute response changed lifecycle/signal or did not summarize display group: %+v", response)
		}
	}
	exchange := func(request protocol.Request) protocol.Response {
		t.Helper()
		if err := encoder.Encode(request); err != nil {
			t.Fatal(err)
		}
		var response protocol.Response
		if err := decoder.Decode(&response); err != nil {
			t.Fatal(err)
		}
		return response
	}
	invalid := exchange(protocol.Request{Method: "task-delete"})
	if invalid.OK {
		t.Fatal("accepted deletion without preview")
	}
	// The rejected execution publishes operation failure, but the following
	// read-only preview must not change that revision or the task projection.
	revision = invalid.Revision
	previewResponse := exchange(protocol.Request{Method: "task-delete-preview", TaskID: 1})
	if !previewResponse.OK || previewResponse.TaskDeletionPreview == nil || previewResponse.Revision != revision {
		t.Fatalf("preview mutated cache or failed: %+v", previewResponse)
	}
	preview := previewResponse.TaskDeletionPreview
	wrong := *preview
	wrong.Revision = "stale"
	if response := exchange(protocol.Request{Method: "task-delete", TaskDeletion: &wrong}); response.OK {
		t.Fatal("accepted stale deletion")
	}
	response := exchange(protocol.Request{Method: "task-delete", TaskDeletion: preview})
	if !response.OK || response.Task != nil || response.TaskDeletionResult == nil || response.TaskDeletionResult.TaskID != 1 || response.Tasks == nil || len(response.Tasks) != 0 || response.Revision <= revision || response.Summary == nil {
		t.Fatalf("deletion response = %+v", response)
	}
	if _, err := os.Stat(response.TaskDeletionResult.TrashPath); err != nil {
		t.Fatal(err)
	}
	watch := exchange(protocol.Request{Method: fmt.Sprintf("watch:%d", revision)})
	if !watch.OK || watch.Tasks == nil || len(watch.Tasks) != 0 {
		t.Fatalf("watch did not clear last task: %+v", watch)
	}
	if response := exchange(protocol.Request{Method: "task-delete", TaskDeletion: preview}); response.OK {
		t.Fatal("replayed deletion succeeded")
	}
	_ = clientConn.Close()
	<-done
	if got := store.Tasks(); len(got) != 0 {
		t.Fatalf("stored tasks = %+v", got)
	}
}

func TestGarbageCollectionReturnsCallbackResult(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	garbageCollect := func() (protocol.GarbageCollectionResult, error) {
		return protocol.GarbageCollectionResult{Deleted: []protocol.GarbageCollectionItem{{TaskID: 7, Path: "/workspaces/ship"}}}, nil
	}

	serverConn, clientConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		New(store, logger, nil, nil, garbageCollect, integration.NewRegistry(), cleanup.New(nil)).handle(serverConn)
	}()
	if _, err := clientConn.Write([]byte("{\"method\":\"gc\"}\n")); err != nil {
		t.Fatal(err)
	}
	var response protocol.Response
	if err := json.NewDecoder(clientConn).Decode(&response); err != nil {
		t.Fatal(err)
	}
	_ = clientConn.Close()
	<-done

	if !response.OK || response.GarbageCollectionResult == nil || len(response.GarbageCollectionResult.Deleted) != 1 {
		t.Fatalf("gc response = %+v, want one deleted workspace", response)
	}
}

func TestCleanupPreviewCollectsEveryLocalTarget(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	store.SetTasks([]protocol.Task{{Title: "cleanup", SourceRefs: []protocol.SourceRef{
		{ID: "fake-a:ref:1", Source: "fake-a", Kind: "thing", Role: protocol.SourceRefRoleAuthoritative, Path: "/tmp/one"},
		{ID: "fake-b:ref:2", Source: "fake-b", Kind: "thing", Role: protocol.SourceRefRoleAuthoritative, Path: "/tmp/two"},
	}}})

	preview, err := New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New([]integration.CleanupProvider{
		fakeCleanupSource{name: "fake-a"},
		fakeCleanupSource{name: "fake-b"},
	})).cleanupPreview(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Targets) != 2 || preview.Targets[0].Path != "/tmp/one" || preview.Targets[1].Path != "/tmp/two" {
		t.Fatalf("cleanup preview = %+v", preview)
	}
}

func TestCleanupExecutesEveryPreviewTarget(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	targets := []protocol.CleanupTarget{
		{Source: "fake", SourceRefID: "fake:ref:1", Path: "/tmp/one"},
		{Source: "fake", SourceRefID: "fake:ref:2", Path: "/tmp/two"},
	}
	refreshed := false
	server := New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New([]integration.CleanupProvider{fakeCleanupSource{name: "fake", targets: targets}})).SetLocalRefresh(func() {
		refreshed = true
	})
	preview := previewFixtureCleanup(t, server)
	result, err := server.cleanup(context.Background(), &preview)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Targets) != 2 || result.Targets[0].Path != "/tmp/one" || result.Targets[1].Path != "/tmp/two" {
		t.Fatalf("cleanup result = %+v", result)
	}
	if refreshed || !result.ResourceRefreshPending {
		t.Fatal("cleanup must acknowledge pending resources without global collection")
	}
}

func TestCleanupResponseMarksItsRetainedSnapshotPending(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	store.SetTasks([]protocol.Task{{
		Title: "workspace",
		SourceRefs: []protocol.SourceRef{{
			ID: "fake:ref:1", Source: "fake", Kind: "worktree", Role: protocol.SourceRefRoleAuthoritative,
		}},
	}})

	serverConn, clientConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New([]integration.CleanupProvider{fakeCleanupSource{name: "fake"}})).SetLocalRefresh(func() {
			store.SetTasks([]protocol.Task{})
		}).handle(serverConn)
	}()

	if err := json.NewEncoder(clientConn).Encode(protocol.Request{Method: "cleanup-preview", TaskID: 1}); err != nil {
		t.Fatal(err)
	}
	var planned protocol.Response
	if err := json.NewDecoder(clientConn).Decode(&planned); err != nil || !planned.OK || planned.CleanupPreview == nil {
		t.Fatal("cleanup preview unavailable", planned, err)
	}
	request := protocol.Request{Method: "cleanup", Cleanup: planned.CleanupPreview}
	if err := json.NewEncoder(clientConn).Encode(request); err != nil {
		t.Fatal(err)
	}
	var response protocol.Response
	if err := json.NewDecoder(clientConn).Decode(&response); err != nil {
		t.Fatal(err)
	}
	_ = clientConn.Close()
	<-done

	if !response.OK || response.CleanupResult == nil {
		t.Fatalf("cleanup response = %+v", response)
	}
	if response.Tasks == nil || len(response.Tasks) != 1 || !response.ResourceRefreshPending {
		t.Fatalf("cleanup response tasks = %+v, want retained tasks explicitly pending", response.Tasks)
	}
}

func TestAckResponseAppliesFilters(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("RADAR_STATE", filepath.Join(tmp, "state", "tasks.json"))

	configPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "radar", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte(`linking_mark_prefixes:
  - XYZ
github:
  pull_request_rules:
    - repos: [org/noisy]
      action: mute`), 0o600); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	store.SetTasks([]protocol.Task{
		{Repo: "org/noisy", Attention: "attention", SourceRefs: []protocol.SourceRef{{ID: "github:pr:org/noisy:1", Source: "github", Kind: "pull_request", Role: protocol.SourceRefRoleAuthoritative, Repo: "org/noisy"}}},
		{Repo: "org/useful", Attention: "attention", SourceRefs: []protocol.SourceRef{{ID: "github:pr:org/useful:2", Source: "github", Kind: "pull_request", Role: protocol.SourceRefRoleAuthoritative, Repo: "org/useful"}}},
	})

	server, client := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		New(store, logger, nil, nil, nil, integration.NewRegistry(github.NewSource()), cleanup.New(nil)).handle(server)
	}()

	if _, err := client.Write([]byte("{\"method\":\"ack:2\"}\n")); err != nil {
		t.Fatal(err)
	}
	var response protocol.Response
	if err := json.NewDecoder(client).Decode(&response); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("server handler did not exit")
	}

	if !response.OK {
		t.Fatalf("response not ok: %s", response.Error)
	}
	if len(response.Tasks) != 1 || response.Tasks[0].Repo != "org/useful" {
		t.Fatalf("ack response tasks = %+v, want only useful task", response.Tasks)
	}
	if response.Summary == nil || response.Summary.Attention != 1 {
		t.Fatalf("summary = %+v, want one attention task", response.Summary)
	}
}

type fakeCleanupSource struct {
	name    string
	targets []protocol.CleanupTarget
}

func (f fakeCleanupSource) Descriptor() integration.Descriptor {
	return integration.Descriptor{Name: f.name}
}

func (fakeCleanupSource) Collect(context.Context, integration.CollectRequest) integration.CollectResult {
	return integration.CollectResult{}
}

func (f fakeCleanupSource) PreviewCleanup(_ context.Context, req integration.CleanupPreviewRequest) ([]protocol.CleanupTarget, error) {
	if f.targets != nil {
		return cloneCleanupPreview(protocol.CleanupPreview{Targets: f.targets}).Targets, nil
	}
	targets := make([]protocol.CleanupTarget, 0)
	for _, ref := range req.Task.SourceRefs {
		if ref.Source == f.name {
			targets = append(targets, protocol.CleanupTarget{SourceRefID: ref.ID, Source: ref.Source, Kind: ref.Kind, Path: ref.Path})
		}
	}
	return targets, nil
}

func (fakeCleanupSource) Cleanup(_ context.Context, req integration.CleanupRequest) (protocol.CleanupTarget, error) {
	return req.Target, nil
}

func TestReadyWorkDoesNotBlockRequestsAndIsJoinedOnShutdown(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "tasks.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("", "radar-ready-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready, stopped := make(chan struct{}), make(chan struct{})
	s := New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New(nil)).SetOnReady(func(ctx context.Context) {
		close(ready)
		<-ctx.Done()
		close(stopped)
	})
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe(ctx, path) }()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("server never became ready")
	}
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte("{\"method\":\"version\"}\n")); err != nil {
		t.Fatal(err)
	}
	var response protocol.Response
	if err := json.NewDecoder(conn).Decode(&response); err != nil || !response.OK {
		t.Fatalf("blocked by startup work: %+v %v", response, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not join startup work")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("server returned before startup work stopped")
	}
}

func TestReadyWorkNeverRunsWhenListenFails(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	called := false
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := New(nil, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New(nil)).SetOnReady(func(context.Context) { called = true })
	if err := s.ListenAndServe(context.Background(), filepath.Join(file, "socket")); err == nil {
		t.Fatal("expected bind error")
	}
	if called {
		t.Fatal("startup work ran before server was healthy")
	}
}
