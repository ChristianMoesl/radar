package taskservice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/integration/workspace"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
	"radar/internal/workspacegc"
)

func TestResourceMutationDoesNotWaitForCollectionOrPublication(t *testing.T) {
	local := &testSource{name: "local", local: true}
	f := newFixture(t, local)
	local.ref = f.linkedRef("local", "in_progress")
	f.service.Refresh(context.Background(), true)
	if f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("fresh collection remained pending")
	}
	// Model unrelated lifecycle reconciliation inside the publication lock.
	f.service.applyMu.Lock()
	finished := make(chan protocol.Response, 1)
	go func() { f.service.MarkResourceRefreshPending(); finished <- f.service.ResourceSnapshot() }()
	select {
	case response := <-finished:
		if !response.ResourceRefreshPending {
			t.Fatal("mutation snapshot falsely fresh")
		}
	case <-time.After(time.Second):
		f.service.applyMu.Unlock()
		t.Fatal("acknowledgement waited for unrelated publication")
	}
	f.service.applyMu.Unlock()
}
func TestOldCollectionCannotClearPendingOrPublishAcrossMutation(t *testing.T) {
	local := &testSource{name: "local", local: true}
	f := newFixture(t, local)
	local.ref = f.linkedRef("local", "in_progress")
	f.service.Refresh(context.Background(), true)
	local.started, local.release = make(chan struct{}, 1), make(chan struct{})
	finished := make(chan struct{})
	go func() { defer close(finished); f.service.Refresh(context.Background(), true) }()
	<-local.started
	previousRevision := f.store.Revision()
	f.service.MarkResourceRefreshPending()
	markedRevision := f.store.Revision()
	if markedRevision <= previousRevision {
		t.Fatal("pending state did not wake revision subscribers")
	}
	close(local.release)
	<-finished
	if f.store.Revision() != markedRevision {
		t.Fatal("pre-mutation collection was published")
	}
	if !f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("stale collection cleared pending state")
	}
	f.service.Refresh(context.Background(), true)
	if f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("fresh collection did not complete pending publication")
	}
}
func TestCanceledOrPartialCollectionDoesNotClaimFreshResources(t *testing.T) {
	f := newFixture(t)
	f.service.MarkResourceRefreshPending()
	f.author.collectError = context.DeadlineExceeded
	f.service.Refresh(context.Background(), true)
	if !f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("partial collection claimed freshness")
	}
	f.author.collectError = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.service.Refresh(ctx, true)
	if !f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("canceled collection claimed freshness")
	}
	f.service.Refresh(context.Background(), true)
	if f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("healthy retry remained pending")
	}
}
func TestOccupiedWorkspaceNoteLinkDoesNotHoldResourcePublicationOrExpiry(t *testing.T) {
	t.Setenv("RADAR_SOCKET", filepath.Join(t.TempDir(), "radar.sock"))
	ctx := context.Background()
	provider := workspace.Source{}
	f := newFixture(t, provider)
	other := f.mutate(t, "task-create", &protocol.TaskMutation{Title: "Other work"})
	root, err := workspace.DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	occupied, clean := filepath.Join(root, "occupied"), filepath.Join(root, "clean")
	canonical := filepath.Join(t.TempDir(), "Canonical.md")
	if err := os.MkdirAll(occupied, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{canonical: "canonical", filepath.Join(occupied, "notes.md"): "workspace content"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspacegroup.Save(root, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{
		{ID: workspacegroup.ID(occupied), Name: "Occupied", Path: occupied, TaskLinkingKey: f.task.SourceRefs[0].ID, NotePath: canonical, NoteLinkingKey: "local:note"},
		{ID: workspacegroup.ID(clean), Name: "Clean", Path: clean, TaskLinkingKey: other.SourceRefs[0].ID},
	}}); err != nil {
		t.Fatal(err)
	}
	f.service.Refresh(ctx, true)
	if !f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("an independently missing workspace anchor did not keep the inventory pending")
	}
	if err := os.MkdirAll(clean, 0o700); err != nil {
		t.Fatal(err)
	}
	f.service.Refresh(ctx, true)
	snapshot := f.service.ResourceSnapshot()
	if snapshot.ResourceRefreshPending {
		t.Fatal("a verified note-link conflict kept the inventory pending")
	}
	marked := 0
	workspaceTasks := map[string]int{}
	for _, task := range snapshot.Tasks {
		for _, ref := range task.SourceRefs {
			if ref.WorkspaceEntry {
				workspaceTasks[ref.Path] = task.ID
			}
			if ref.Presentation.WorkspaceNoteLinkConflict {
				marked++
				if ref.Path != occupied || !strings.Contains(strings.Join(ref.CleanupIssues, "\n"), "managed note path is occupied") {
					t.Fatalf("warning not scoped to the conflicting ref: %+v", ref)
				}
			}
		}
	}
	if marked != 1 {
		t.Fatalf("marked %d refs, want exactly one", marked)
	}
	if got, err := os.ReadFile(filepath.Join(occupied, "notes.md")); err != nil || string(got) != "workspace content" {
		t.Fatalf("collection changed the workspace note: %q, %v", got, err)
	}

	for _, path := range []string{occupied, clean} {
		if workspaceTasks[path] == 0 {
			t.Fatalf("no task for workspace %s", path)
		}
		f.mutate(t, "task-done", &protocol.TaskMutation{TaskID: workspaceTasks[path]})
	}
	result, err := workspacegc.Run(ctx, f.store, cleanup.New([]integration.CleanupProvider{provider}), f.service.logger,
		time.Now().Add(workspacegc.ExpiryRetention+time.Minute), workspacegc.Options{WorkspaceRoot: root, GuardExecution: f.service.GuardCleanup})
	if err != nil || len(result.Deleted) != 2 || len(result.Skipped) != 0 {
		t.Fatalf("expiry result = %+v, %v", result, err)
	}
	if got, err := os.ReadFile(canonical); err != nil || string(got) != "canonical" {
		t.Fatalf("expiry changed the canonical note: %q, %v", got, err)
	}
}

func TestResourceSnapshotDoesNotPairOldProjectionWithFreshMarker(t *testing.T) {
	f := newFixture(t)
	epoch := f.service.resourceRevision.Load()
	f.service.resourcePublication.Store(&resourcePublication{epoch: epoch, storeRevision: f.store.Revision() + 1})
	if !f.service.ResourceSnapshot().ResourceRefreshPending {
		t.Fatal("old projection carried a newer freshness marker")
	}
}
