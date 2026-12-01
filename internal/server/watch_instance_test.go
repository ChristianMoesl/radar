package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/protocol"
	"radar/internal/state"
)

func TestWatchAheadRevisionReturnsRecoverySnapshot(t *testing.T) {
	previous := watchTimeout
	watchTimeout = 10 * time.Millisecond
	t.Cleanup(func() { watchTimeout = previous })
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "state.db"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	s := New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New(nil))
	// The next connection can reach a new daemon without a failed connection
	// first. A cursor from the old process must not suppress the new snapshot.
	response := managedPipeCall(t, s, protocol.Request{Method: "watch:1000"})
	if !response.OK || response.Tasks == nil || response.Summary == nil || response.Operations == nil {
		t.Fatalf("old daemon cursor suppressed recovery snapshot: %+v", response)
	}
}

func TestWatchForeignDaemonReturnsFullSnapshotAtAnyRevision(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "state.db"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	store.NotifyChange()
	s := New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New(nil))
	for _, revision := range []int64{0, store.Revision(), store.Revision() + 100} {
		for _, id := range []string{"", "previous-daemon"} {
			response := managedPipeCall(t, s, protocol.Request{Method: fmt.Sprintf("watch:%d", revision), WatchDaemonID: id})
			if !response.OK || response.DaemonID != store.DaemonID() || response.Tasks == nil || response.Summary == nil || response.Operations == nil {
				t.Fatalf("foreign watch cursor lost full snapshot: %+v", response)
			}
		}
	}
}

func TestWatchCurrentDaemonDeliversNextPublication(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "state.db"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	s := New(store, logger, nil, nil, nil, integration.NewRegistry(), cleanup.New(nil))
	before := store.Revision()
	finished := make(chan protocol.Response, 1)
	go func() {
		finished <- managedPipeCall(t, s, protocol.Request{Method: fmt.Sprintf("watch:%d", before), WatchDaemonID: store.DaemonID()})
	}()
	store.BeginOperation("cleanup", 7, "workspace-one")
	select {
	case response := <-finished:
		if response.DaemonID != store.DaemonID() || response.Revision <= before || len(response.Operations) != 1 || response.Operations[0].Status != "running" {
			t.Fatalf("native publication lost: %+v", response)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("current-daemon watch failed to deliver publication")
	}
	// This change is observer metadata, not a request to execute or reconcile.
	if got := store.WaitForRevision(context.Background(), before); got != store.Revision() {
		t.Fatal("watch changed the native revision")
	}
}
