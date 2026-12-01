package state

import (
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
)

func TestDashboardDaemonIdentityIsVolatileAndSharesOperationNamespace(t *testing.T) {
	t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "state.db"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	initial := store.DashboardSnapshot()
	if initial.DaemonID == "" || initial.DaemonID != store.DaemonID() {
		t.Fatal("empty dashboard has no stable daemon identity")
	}
	id := store.BeginOperation("cleanup", 7, "workspace-one")
	if !strings.HasPrefix(id, initial.DaemonID+":") || store.DashboardSnapshot().DaemonID != initial.DaemonID {
		t.Fatal("operation publication changed the daemon identity")
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.DaemonID() == "" || restarted.DaemonID() == initial.DaemonID || len(restarted.DashboardSnapshot().Operations) != 0 {
		t.Fatal("restart retained the previous observer or operation namespace")
	}
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	if store.DaemonID() != initial.DaemonID || store.DashboardSnapshot().DaemonID != initial.DaemonID {
		t.Fatal("in-process reset changed the still-monotonic revision namespace")
	}
}
