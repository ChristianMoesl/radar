package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/notification"
	"radar/internal/protocol"
	"radar/internal/workspacegc"
)

type gcRefreshProbe struct {
	integration.WorkspaceManager
	root           string
	names          []string
	invalidate     func()
	invalidateRead bool
	invalidatePlan int
	failedPreview  bool
	publishAt      int
	publish        func()
	titleSuffix    string
	done           string
	previews       []string
	calls          []string
}

func (*gcRefreshProbe) Descriptor() integration.Descriptor {
	return integration.Descriptor{Name: "workspace"}
}
func (p *gcRefreshProbe) DefaultRoot() (string, error) { return p.root, nil }
func (*gcRefreshProbe) Local() bool                    { return true }
func (p *gcRefreshProbe) Collect(context.Context, integration.CollectRequest) integration.CollectResult {
	if p.invalidateRead {
		p.invalidateRead = false
		p.invalidate()
	}
	var observations []integration.Observation
	for _, name := range p.names {
		key := "fixture:" + name
		work := protocol.SourceRef{ID: key + ":task", CanonicalKey: key + ":task", LinkingKeys: []string{key},
			Kind: "item", Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkItem,
			Authority: protocol.SourceRefAuthorityPrimary, Title: name + p.titleSuffix, Metadata: map[string]string{"completed_at": p.done}}
		anchor := protocol.SourceRef{ID: key + ":anchor", CanonicalKey: key + ":anchor", LinkingKeys: []string{key},
			Kind: "workspace", Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkspace,
			Path: filepath.Join(p.root, name), WorkspaceID: name, ProvidesWorkspace: true, WorkspaceEntry: true}
		observations = append(observations, integration.Observation{Ref: work, Signal: integration.SignalDone}, integration.Observation{Ref: anchor, Signal: integration.SignalInProgress})
	}
	return integration.CollectResult{Complete: true, Observations: observations}
}

func (p *gcRefreshProbe) PreviewCleanup(_ context.Context, req integration.CleanupPreviewRequest) ([]protocol.CleanupTarget, error) {
	for _, ref := range req.Task.SourceRefs {
		if !ref.ProvidesWorkspace {
			continue
		}
		p.previews = append(p.previews, ref.WorkspaceID)
		if len(p.previews) == p.publishAt {
			p.publish()
		}
		if len(p.previews) == p.invalidatePlan {
			p.invalidate()
			if p.failedPreview {
				return nil, errors.New("could not prepare candidate during invalidation")
			}
		}
		return []protocol.CleanupTarget{{SourceRefID: ref.ID, Source: ref.Source, Kind: ref.Kind, Path: ref.Path,
			WorkspaceID: ref.WorkspaceID, ProvidesWorkspace: true}}, nil
	}
	return nil, nil
}

func (p *gcRefreshProbe) Cleanup(_ context.Context, req integration.CleanupRequest) (protocol.CleanupTarget, error) {
	p.calls = append(p.calls, req.Target.WorkspaceID)
	if len(p.calls) == 1 {
		return protocol.CleanupTarget{}, errors.New("cleanup returned an ambiguous failure")
	}
	return req.Target, nil
}

func TestScheduledGCResumesOnlyUntouchedCandidatesAfterCollection(t *testing.T) {
	t.Run("admission declined stale data", func(t *testing.T) { testScheduledGCResume(t, false) })
	t.Run("preview failed during invalidation", func(t *testing.T) { testScheduledGCResume(t, true) })
}

func testScheduledGCResume(t *testing.T, failedPreview bool) {
	t.Helper()
	p := &gcRefreshProbe{root: t.TempDir(), names: []string{"one", "two", "three", "four", "five"},
		invalidatePlan: 3, failedPreview: failedPreview, done: time.Now().Add(-8 * 24 * time.Hour).Format(time.RFC3339)}
	store, tasks, registry, logger := refreshProbeFixture(t, p)
	p.invalidate = tasks.MarkResourceRefreshPending
	ctx := context.Background()
	var mu sync.Mutex
	refresh := refresher(ctx, store, logger, &mu, registry, cleanup.New(registry.CleanupProviders()), notification.Service{}, tasks)

	refresh(refreshLocal, false)
	if len(p.previews) != 3 || len(p.calls) != 2 || !tasks.ResourceSnapshot().ResourceRefreshPending {
		t.Fatalf("first pass did not pause before stale dispatch: previews=%v cleanup=%v", p.previews, p.calls)
	}
	if !mu.TryLock() {
		t.Fatal("paused GC still owns collection mutex")
	}
	mu.Unlock()
	deferred := p.previews[2]
	// Change the next publication. One untouched candidate disappears and an
	// unrelated, newly observed old task must wait for the next hourly sweep.
	removed := ""
	for _, id := range p.names {
		if !slices.Contains(p.previews, id) {
			removed = id
			break
		}
	}
	p.names = append(slices.DeleteFunc(p.names, func(id string) bool { return id == removed }), "new")

	refresh(refreshLocal, false)
	if len(p.calls) != 4 || p.calls[2] != deferred || slices.Contains(p.calls, removed) || slices.Contains(p.calls, "new") || len(p.previews) != 5 {
		t.Fatalf("resume did not replan only unhandled candidates: previews=%v cleanup=%v", p.previews, p.calls)
	}
	for _, id := range p.calls[:2] {
		if slices.Contains(p.calls[2:], id) || slices.Contains(p.previews[3:], id) {
			t.Fatalf("replayed handled candidate %s: previews=%v cleanup=%v", id, p.previews, p.calls)
		}
	}
	refresh(refreshLocal, false)
	if len(p.previews) != 5 || len(p.calls) != 4 {
		t.Fatalf("completed hourly sweep immediately reran: previews=%v cleanup=%v", p.previews, p.calls)
	}
}

func TestScheduledGCReplansAfterTaskPublicationWithoutResourceInvalidation(t *testing.T) {
	p := &gcRefreshProbe{root: t.TempDir(), names: []string{"one", "two", "three", "four"},
		publishAt: 3, done: time.Now().Add(-8 * 24 * time.Hour).Format(time.RFC3339)}
	store, tasks, registry, logger := refreshProbeFixture(t, p)
	ctx := context.Background()
	p.publish = func() {
		p.titleSuffix = " updated"
		tasks.Refresh(ctx, true)
		if tasks.ResourceSnapshot().ResourceRefreshPending {
			t.Fatal("fixture changed the resource freshness epoch")
		}
	}
	var mu sync.Mutex
	refresh := refresher(ctx, store, logger, &mu, registry, cleanup.New(registry.CleanupProviders()), notification.Service{}, tasks)
	refresh(refreshLocal, false)
	if len(p.previews) != 3 || len(p.calls) != 2 {
		t.Fatalf("sweep did not pause after task publication: previews=%v cleanup=%v", p.previews, p.calls)
	}
	// Let the queued collection publish first. The scheduled refresh can use
	// the fresh graph directly and must replan the untouched workspace.
	localRefresher(ctx, &mu, tasks)()
	refresh(refreshLocal, false)
	if len(p.calls) != 4 || p.calls[2] != p.previews[2] || len(p.previews) != 5 {
		t.Fatalf("sweep abandoned or replayed candidates: previews=%v cleanup=%v", p.previews, p.calls)
	}
}

func TestScheduledGCWaitsForFirstFreshPublication(t *testing.T) {
	p := &gcRefreshProbe{root: t.TempDir(), names: []string{"one"}, invalidateRead: true,
		done: time.Now().Add(-workspacegc.ExpiryRetention - time.Hour).Format(time.RFC3339)}
	store, tasks, registry, logger := refreshProbeFixture(t, p)
	p.invalidate = tasks.MarkResourceRefreshPending
	refresh := refresher(context.Background(), store, logger, &sync.Mutex{}, registry, cleanup.New(registry.CleanupProviders()), notification.Service{}, tasks)
	refresh(refreshLocal, false)
	if len(p.previews) != 0 || !tasks.ResourceSnapshot().ResourceRefreshPending {
		t.Fatalf("started before collection was fresh: previews=%v", p.previews)
	}
	refresh(refreshLocal, false)
	if len(p.previews) != 1 || len(p.calls) != 1 {
		t.Fatalf("fresh publication did not start the due sweep: previews=%v cleanup=%v", p.previews, p.calls)
	}
}
