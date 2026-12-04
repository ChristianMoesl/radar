package tui

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/integration/workspace"
	"radar/internal/protocol"
	"radar/internal/server"
	"radar/internal/state"
	"radar/internal/taskservice"
)

// Measure the integrated admission path, not a synthetic activation reply. The
// cleanup service and workspace manager reach real native boundaries; only tmux
// transport is offline. Each successful switch quits the real program, so every
// sample uses a fresh program/registry/database rather than swallowing QuitMsg.
func TestResponsivenessNativeActivationDuringCleanup(t *testing.T) {
	for _, live := range []bool{true, false} {
		t.Run(fmt.Sprintf("live=%t", live), func(t *testing.T) {
			for sample := 0; sample < 20; sample++ {
				t.Run(fmt.Sprintf("sample=%02d", sample), func(t *testing.T) {
					qualifyResponsivenessActivation(t, live, sample)
				})
			}
		})
	}
}

func qualifyResponsivenessActivation(t *testing.T, live bool, sample int) {
	f := newNativeActivationFixture(t, live)
	cleanupOp := f.cleanupOperation
	// Keep the two real registered anchors and add 198 representative synthetic
	// rows. Seed from native projection before choosing B: IDs are not indexes.
	tasks := append(slices.Clone(f.tasks[:2]), reactivityBaselineModel().tasks[2:]...)
	for i := 0; i < 2; i++ {
		tasks[i].Title = fmt.Sprintf("ABC-%03d Workspace", i)
		tasks[i].Attention = "in_progress"
		tasks[i].SourceRefs = slices.Clone(tasks[i].SourceRefs)
		tasks[i].SourceRefs[0].Role = protocol.SourceRefRoleAuthoritative
		tasks[i].SourceRefs[0].Lifecycle = protocol.SourceRefLifecycleWorkspace
		tasks[i].SourceRefs[0].Authority = protocol.SourceRefAuthorityNone
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := state.NewStore(logger)
	if err != nil {
		t.Fatal(err)
	}
	store.SetTasks(tasks)
	source := &baselineWorkspaceSource{Source: workspace.NewSource(nil)}
	registry := integration.NewRegistry(source)
	service := taskservice.New(store, logger, registry)
	f.applyResponse(service.ResourceSnapshot(), false)
	if len(f.tasks) != 200 {
		t.Fatalf("integrated fixture has %d tasks, want 200", len(f.tasks))
	}
	for i, task := range f.tasks {
		if sameTask(task, tasks[1]) {
			f.cursor = i
			break
		}
	}
	selectedID := f.tasks[f.cursor].ID
	if !sameTask(f.tasks[f.cursor], tasks[1]) {
		t.Fatal("native projection lost the unrelated activation target")
	}
	f.syncTaskScroll()
	originalScroll := f.scroll

	// Independently stall an actual provider collection. Keep it stalled until
	// after the program exits: publication and input must not release it.
	providerStarted, providerRelease, providerDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	source.afterCollect = func(ctx context.Context) {
		close(providerStarted)
		select {
		case <-providerRelease:
		case <-ctx.Done():
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { defer close(providerDone); service.Refresh(ctx, true) }()
	responsivenessAwait(t, providerStarted)
	defer func() { close(providerRelease); responsivenessAwait(t, providerDone) }()

	// A short native socket path also works with long macOS test names.
	socketDir, err := os.MkdirTemp("", "radar-responsive-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(socketDir)
	f.socketPath = filepath.Join(socketDir, "s")
	ready, serverDone := make(chan struct{}), make(chan error, 1)
	s := server.New(store, logger, nil, nil, nil, registry, cleanup.New(nil)).
		SetResourcePublication(service.MarkResourceRefreshPending, service.ResourceSnapshot).
		SetOnReady(func(context.Context) { close(ready) })
	serverCtx, cancelServer := context.WithCancel(ctx)
	go func() { serverDone <- s.ListenAndServe(serverCtx, f.socketPath) }()
	defer func() {
		cancelServer()
		if err := responsivenessAwait(t, serverDone); err != nil {
			t.Error(err)
		}
	}()
	responsivenessAwait(t, ready)

	observer := &responsivenessObserver{keys: make(chan responsivenessState, 8), terminal: make(chan responsivenessState, 1), notify: make(chan struct{}, 1)}
	output := &responsivenessOutput{}
	firstFrame := output.arm(responsivenessSelected(tasks[1].Title))
	input, keyboard := io.Pipe()
	programCtx, cancelProgram := context.WithCancel(ctx)
	program := tea.NewProgram(responsivenessModel{model: f.model, observer: observer, initial: f.watch(f.revision)}, tea.WithInput(input), tea.WithOutput(output), tea.WithContext(programCtx), tea.WithAltScreen(), tea.WithoutSignalHandler())
	type result struct {
		model tea.Model
		err   error
	}
	stopped := make(chan result, 1)
	go func() { m, err := program.Run(); stopped <- result{m, err} }()
	collected := false
	defer func() {
		cancelProgram()
		nativeFixtureFile(t, filepath.Join(f.bin, "resume-activation"))
		_ = keyboard.Close()
		_ = input.Close()
		if !collected {
			responsivenessAwait(t, stopped)
		}
	}()
	program.Send(tea.WindowSizeMsg{Width: 120, Height: 40})
	responsivenessAwait(t, firstFrame)

	// Continue actual native revision publications throughout input, admission,
	// provider stall and Inspect; not a preconstructed watch message or poll.
	burstStarted, burstStop, burstDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var stopBurst sync.Once
	go func() {
		defer close(burstDone)
		for n := 0; n < 1024; n++ {
			service.MarkResourceRefreshPending()
			if n == 0 {
				close(burstStarted)
			}
			select {
			case <-burstStop:
				return
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	defer func() { stopBurst.Do(func() { close(burstStop) }); responsivenessAwait(t, burstDone) }()
	responsivenessAwait(t, burstStarted)

	var activationID uint64
	send := func(name, bytes string, match func(string) bool) responsivenessState {
		t.Helper()
		var frame <-chan time.Time
		if match != nil {
			frame = output.arm(match)
		}
		start := time.Now()
		written := make(chan error, 1)
		go func() { _, err := io.WriteString(keyboard, bytes); written <- err }()
		if err := responsivenessAwait(t, written); err != nil {
			t.Fatal(err)
		}
		ack := responsivenessAwait(t, observer.keys)
		if ack.key != name || ack.operationID != cleanupOp.id || ack.failureTaskID != 0 {
			t.Fatalf("integrated input lost cleanup/error identity: %+v", ack)
		}
		if activationID == 0 {
			activationID = ack.activationID
		}
		if activationID == 0 || ack.activationID != activationID {
			t.Fatalf("integrated input finished/replaced parked activation: %+v", ack)
		}
		if match != nil {
			painted := responsivenessAwait(t, frame)
			t.Logf("RESP_INTEGRATED_INPUT live=%t sample=%d key=%s queue=%s update=%s output=%s", live, sample, name, ack.entered.Sub(start), ack.applied.Sub(ack.entered), painted.Sub(start))
		} else {
			if ack.mode != "" || ack.query != "" {
				t.Fatalf("Escape did not leave its read-only mode: %+v", ack)
			}
			t.Logf("RESP_INTEGRATED_ACK live=%t sample=%d key=%s queue=%s update=%s", live, sample, name, ack.entered.Sub(start), ack.applied.Sub(ack.entered))
		}
		select {
		case <-burstDone:
			t.Fatal("revision burst ended before integrated input completed")
		case <-providerDone:
			t.Fatal("provider was not stalled during input")
		case <-f.cleanup:
			t.Fatal("native cleanup was not stalled during input")
		default:
		}
		return ack
	}
	send("enter", "\r", responsivenessContains("Starting session…"))
	f.awaitBoundary(t, "activation-entered", nil)
	// Both real native commands are now parked. Navigation, search and Inspect
	// must still work without transferring operation ownership to the selection.
	send("j", "j", responsivenessSelected("ABC-002"))
	up := send("k", "k", responsivenessSelected(tasks[1].Title))
	if up.selectedID != selectedID || up.scroll != originalScroll {
		t.Fatalf("integrated updates changed focus/scroll: %+v", up)
	}
	send("/", "/", responsivenessContains("/ ▏"))
	search := send("W", "W", responsivenessContains("/ W▏"))
	if search.mode != "search" || search.query != "W" {
		t.Fatalf("integrated search lost its query: %+v", search)
	}
	send("esc", "\x1b", nil)
	detail := send("i", "i", responsivenessContains("Inspect · "+tasks[1].Title))
	if detail.mode != "detail" || detail.selectedID != selectedID {
		t.Fatalf("integrated Inspect lost its pinned task: %+v", detail)
	}
	start := time.Now()
	id := store.BeginOperation("cleanup", selectedID, "")
	returned := time.Now()
	painted := responsivenessAwait(t, output.published("Operation: "+id, start))
	observer.mu.Lock()
	var publication responsivenessState
	for _, v := range observer.watches {
		if v.marker == id {
			publication = v
			break
		}
	}
	var view time.Duration
	for _, v := range observer.views {
		if v.revision == publication.revision && !v.start.Before(publication.applied) {
			view = v.end.Sub(v.start)
			break
		}
	}
	observer.mu.Unlock()
	if publication.operationID != cleanupOp.id || publication.activationID != activationID || view <= 0 {
		t.Fatalf("integrated publication lost live requests/render: %+v", publication)
	}
	t.Logf("RESP_INTEGRATED_PUBLICATION live=%t sample=%d publication-call=%s entry-to-watch=%s update=%s view=%s entry-to-output=%s", live, sample, returned.Sub(start), publication.entered.Sub(start), publication.applied.Sub(publication.entered), view, painted.Sub(start))
	store.FinishOperation(id, protocol.ManagedOperation{Status: "failed"})
	send("esc", "\x1b", nil)
	stopBurst.Do(func() { close(burstStop) })

	// Release only B. The production successful switch must quit Bubble Tea
	// while A is still in cleanup; do not intercept or fabricate its reply.
	nativeFixtureFile(t, filepath.Join(f.bin, "resume-activation"))
	end := responsivenessAwait(t, stopped)
	collected = true
	if end.err != nil {
		t.Fatal(end.err)
	}
	select {
	case <-providerDone:
		t.Fatal("provider did not remain stalled through successful activation")
	case <-f.cleanup:
		t.Fatal("cleanup did not remain stalled through successful activation")
	default:
	}
	final := end.model.(responsivenessModel).model
	if final.operation.id != 0 || final.cleanupOperation.id != cleanupOp.id || len(final.taskFailures) != 0 || final.tasks[final.cursor].ID != selectedID {
		t.Fatal("successful activation changed cleanup/error/focus identity")
	}
	calls, err := os.ReadFile(filepath.Join(f.bin, "calls"))
	if err != nil || strings.Contains(string(calls), "new-session") == live || !strings.Contains(string(calls), "switch-client -t $9") {
		t.Fatal("integrated activation missed live/recreated native path", string(calls), err)
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	var revision int64
	for _, v := range observer.watches {
		if v.revision < revision {
			t.Fatal("integrated revision stream moved backwards")
		}
		revision = v.revision
	}
	t.Logf("RESP_INTEGRATED_FIXTURE live=%t sample=%d tasks=200 viewport=120x40 revisions=%d boundary=pipe-to-default-renderer-output native-cleanup=parked native-activation=successful", live, sample, len(observer.watches))
}
