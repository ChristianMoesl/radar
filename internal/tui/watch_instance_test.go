package tui

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/protocol"
	"radar/internal/server"
	"radar/internal/state"
	"radar/internal/taskservice"
)

func startWatchInstanceServer(t *testing.T, path string, store *state.Store, logger *slog.Logger) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan struct{}), make(chan error, 1)
	registry := integration.NewRegistry()
	service := taskservice.New(store, logger, registry)
	s := server.New(store, logger, nil, nil, nil, registry, cleanup.New(nil)).
		SetResourcePublication(service.MarkResourceRefreshPending, service.ResourceSnapshot).
		SetOnReady(func(context.Context) { close(ready) })
	go func() { done <- s.ListenAndServe(ctx, path) }()
	select {
	case <-ready:
	case err := <-done:
		cancel()
		t.Fatal("native server failed to start", err)
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("native server did not start")
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("native server did not stop")
		}
	}
	t.Cleanup(stop)
	return stop
}

func TestWatchInstanceRecoversAcrossNativeDaemonReplacement(t *testing.T) {
	for _, direction := range []string{"lower", "equal", "higher"} {
		t.Run(direction, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
			t.Setenv("RADAR_STATE", filepath.Join(home, "state.db"))
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			old, err := state.NewStore(logger)
			if err != nil {
				t.Fatal(err)
			}
			publish := func(store *state.Store, title string) {
				store.SetTasks([]protocol.Task{{Title: title, Attention: "attention", SourceRefs: []protocol.SourceRef{{ID: "github:pr:org/repo:1", Source: "github", Kind: "pull_request", Role: protocol.SourceRefRoleAuthoritative, Title: title}}}})
			}
			publish(old, "Original task")
			old.BeginOperation("cleanup", 1, "workspace-one")
			for range 20 {
				old.NotifyChange()
			}
			// Use a short Unix socket path on macOS too; fixtures never contact
			// providers, user state, periodic collectors or a terminal emulator.
			dir, err := os.MkdirTemp("", "radar-watch-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			path := filepath.Join(dir, "s")
			stop := startWatchInstanceServer(t, path, old, logger)
			m := newModel(path)
			m.width, m.height = 100, 30
			updated, _ := m.Update(m.fetch("tasks")())
			m = updated.(model)
			if m.daemonID != old.DaemonID() || len(m.tasks) != 1 || len(m.managedOperations) != 1 {
				t.Fatal("initial native snapshot not applied")
			}
			m.startOperation(m.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", nil)
			localID := m.cleanupOperation.id
			priorFailure := errors.New("previous session failure")
			m.taskFailures = []taskFailure{{operation: taskOperation{id: 77, kind: "session", task: m.tasks[0]}, err: priorFailure}}
			oldSnapshot := old.DashboardSnapshot()
			oldID, oldRevision := m.daemonID, m.revision
			stop()

			fresh, err := state.NewStore(logger)
			if err != nil {
				t.Fatal(err)
			}
			publish(fresh, "Replacement task")
			if direction != "lower" {
				for fresh.Revision() < oldRevision {
					fresh.NotifyChange()
				}
			}
			if direction == "higher" {
				fresh.NotifyChange()
			}
			startWatchInstanceServer(t, path, fresh, logger)
			// A manually requested read may see the new daemon first, but only
			// the ordered watch is allowed to change the active namespace.
			m.loading = true
			updated, cmd := m.Update(m.fetch("tasks")())
			m = updated.(model)
			if cmd != nil || m.loading || m.daemonID != oldID || m.revision != oldRevision {
				t.Fatal("an unrelated fetch established the replacement namespace")
			}
			// No failed connection or injected disconnect occurs between the
			// successful old fetch and this watch of the replacement socket.
			finished := make(chan tea.Msg, 1)
			go func() { finished <- m.watch(m.revision)() }()
			var reply tea.Msg
			select {
			case reply = <-finished:
			case <-time.After(5 * time.Second):
				t.Fatal("replacement daemon waited on the retired revision cursor")
			}
			msg := reply.(watchMsg)
			if msg.err != nil || msg.response.DaemonID == oldID || msg.response.DaemonID != fresh.DaemonID() {
				t.Fatal("native replacement response not identified", msg.err)
			}
			updated, next := m.Update(reply)
			m = updated.(model)
			if next == nil || m.daemonID != fresh.DaemonID() || m.revision != fresh.Revision() || len(m.tasks) != 1 || m.tasks[0].Title != "Replacement task" || len(m.managedOperations) != 0 || !m.resourceRefreshPending {
				t.Fatal("replacement snapshot did not converge while preserving pending observations")
			}
			if !strings.Contains(ansi.Strip(m.View()), "Replacement task") || m.cleanupOperation.id != localID || len(m.taskFailures) != 1 || !errors.Is(m.taskFailures[0].err, priorFailure) {
				t.Fatal("restart lost visible state or falsely completed local work")
			}
			assertFresh := func() {
				t.Helper()
				if m.daemonID != fresh.DaemonID() || m.revision != fresh.Revision() || m.tasks[0].Title != "Replacement task" || len(m.managedOperations) != 0 || !m.resourceRefreshPending {
					t.Fatal("retired snapshot overwrote the new daemon")
				}
			}
			m.applyResponse(oldSnapshot, false)
			assertFresh()
			for _, late := range []tea.Msg{
				fetchMsg{daemonID: oldID, response: oldSnapshot},
				fetchMsg{daemonID: oldID, err: errors.New("retired fetch failed")},
				watchMsg{daemonID: oldID, response: oldSnapshot},
				watchMsg{daemonID: oldID, err: errors.New("retired watch failed")},
			} {
				updated, cmd := m.Update(late)
				m = updated.(model)
				if cmd != nil || m.err != nil || !m.watching {
					t.Fatal("retired request scheduled a duplicate watch or replaced current health")
				}
				assertFresh()
			}
			unknown := errors.New("cleanup transport outcome unknown; do not replay")
			updated, _ = m.Update(operationResultMsg{id: localID, result: taskActionMsg{action: actionMsg{err: unknown, response: &oldSnapshot}}})
			m = updated.(model)
			assertFresh()
			if m.cleanupOperation.kind != "" || len(m.taskFailures) != 2 || !errors.Is(m.taskFailures[1].err, unknown) {
				t.Fatal("correlated request outcome was lost or misreported as success")
			}
		})
	}
}

func TestWatchInstanceRejectsIncompleteReplacementSnapshot(t *testing.T) {
	for _, kind := range []string{"missing-identity", "missing-tasks", "missing-operations"} {
		t.Run(kind, func(t *testing.T) {
			m := model{daemonID: "old", revision: 100, watching: true}
			response := protocol.Response{DaemonID: "new", Tasks: []protocol.Task{}, Operations: []protocol.ManagedOperation{}}
			switch kind {
			case "missing-identity":
				response.DaemonID = ""
			case "missing-tasks":
				response.Tasks = nil
			case "missing-operations":
				response.Operations = nil
			}
			updated, cmd := m.Update(watchMsg{daemonID: m.daemonID, response: response})
			m = updated.(model)
			if m.daemonID != "old" || m.revision != 100 || m.err == nil || m.watching || cmd == nil {
				t.Fatal("incomplete replacement was accepted or not retried")
			}
		})
	}
}

func TestWatchInstanceRevisionZeroIsNotAStaleSnapshotEscape(t *testing.T) {
	m := model{daemonID: "current", revision: 10}
	m.applyResponse(protocol.Response{DaemonID: "current", Tasks: []protocol.Task{{Title: "Stale task"}}}, false)
	if m.revision != 10 || len(m.tasks) != 0 {
		t.Fatal("revision-zero reply bypassed a current-daemon fence")
	}
	// An empty replacement daemon legitimately starts at zero.
	updated, _ := m.Update(watchMsg{daemonID: "current", response: protocol.Response{DaemonID: "replacement", Tasks: []protocol.Task{}, Operations: []protocol.ManagedOperation{}}})
	m = updated.(model)
	if m.daemonID != "replacement" || m.revision != 0 || len(m.tasks) != 0 || m.rawTasks == nil {
		t.Fatal("empty replacement did not apply the full empty dashboard")
	}
}

// A real refused Unix connection takes the existing retry command, not a
// reconstructed model or a replay of the failed resource command. Same-daemon
// catch-up must retain its revision fence and local unknown-outcome evidence.
func TestWatchInstanceReconnectsWithoutReplayingUnknownOperation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("RADAR_STATE", filepath.Join(home, "state.db"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	publish := func(title string) {
		store.SetTasks([]protocol.Task{{Title: title, Attention: "attention", SourceRefs: []protocol.SourceRef{{ID: "github:pr:org/repo:1", Source: "github", Kind: "pull_request", Role: protocol.SourceRefRoleAuthoritative, Title: title}}}})
	}
	publish("Before disconnect")
	dir, err := os.MkdirTemp("", "radar-reconnect-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	stop := startWatchInstanceServer(t, path, store, logger)
	m := newModel(path)
	m.width, m.height = 120, 40
	m = updateOperation(m, m.fetch("tasks")())
	task, daemonID, revision := m.tasks[0], m.daemonID, m.revision
	var dispatches atomic.Int32
	unknown := errors.New("cleanup transport outcome unknown; inspect before any new consent")
	initial := m.startOperation(task, "cleanup", "Cleaning up…", "Cleanup failed", taskAction(func() tea.Msg {
		dispatches.Add(1)
		return actionMsg{err: unknown}
	}))
	cleanupID := m.cleanupOperation.id
	m = updateOperation(m, nativeCommandResult(initial))
	// The failure dialog deliberately pins its original task context. Return to
	// the dashboard before checking that its ordinary rows visibly catch up.
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEsc})
	m.startOperation(task, "session", "Opening session…", "Session open failed", nil)
	sessionID := m.operation.id
	stale := store.DashboardSnapshot()
	stop()
	failed := m.watch(m.revision)().(watchMsg)
	if failed.err == nil {
		t.Fatal("fixture did not disconnect its native socket")
	}
	updated, retry := m.Update(failed)
	m = updated.(model)
	if retry == nil || m.watching || m.err == nil || m.daemonID != daemonID || m.revision != revision || m.operation.id != sessionID || len(m.taskFailures) != 1 || m.taskFailures[0].operation.id != cleanupID {
		t.Fatal("disconnect lost the revision fence, active request or unknown outcome")
	}
	publish("Caught up after disconnect")
	startWatchInstanceServer(t, path, store, logger)
	// Invoke the actual existing two-second retry command; no periodic collector
	// or resource action is run by recovery.
	updated, catchup := m.Update(retry())
	m = updated.(model)
	if catchup == nil || !m.watching {
		t.Fatal("retry did not establish one sequential watch")
	}
	m = updateOperation(m, catchup())
	if m.daemonID != daemonID || m.revision <= revision || m.err != nil || len(m.tasks) != 1 || m.tasks[0].Title != "Caught up after disconnect" || !strings.Contains(ansi.Strip(m.View()), "Caught up after disconnect") {
		t.Fatalf("authoritative native catch-up did not replace disconnected view: daemon=%q want=%q revision=%d old=%d tasks=%+v err=%v view=%s", m.daemonID, daemonID, m.revision, revision, m.tasks, m.err, ansi.Strip(m.View()))
	}
	m.applyResponse(stale, false)
	if m.tasks[0].Title != "Caught up after disconnect" || dispatches.Load() != 1 || m.operation.id != sessionID || len(m.taskFailures) != 1 || !errors.Is(m.taskFailures[0].err, unknown) {
		t.Fatal("reconnect replayed work, accepted stale state, or certified an unknown request")
	}
}
