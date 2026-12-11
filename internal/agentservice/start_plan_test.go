package agentservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

type nativeStartWorkspaceFixture struct {
	binding  protocol.AgentWorkspaceBinding
	plan     *nativeStartWorkspacePlan
	capture  func(context.Context, integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error)
	lookup   func(context.Context, string) (protocol.AgentWorkspaceBinding, error)
	ordinary atomic.Int32
}

func (w *nativeStartWorkspaceFixture) AgentWorkspace(ctx context.Context, path string) (protocol.AgentWorkspaceBinding, error) {
	if w.lookup != nil {
		return w.lookup(ctx, path)
	}
	return w.binding, nil
}
func (w *nativeStartWorkspaceFixture) PrepareAgentWorkspace(context.Context, integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
	w.ordinary.Add(1)
	return protocol.AgentWorkspaceBinding{}, integration.WorkspaceReconcilePlan{}, errors.New("private generic fallback forbidden")
}
func (w *nativeStartWorkspaceFixture) PrepareAgentWorkspaceStart(ctx context.Context, req integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error) {
	if w.capture != nil {
		return w.capture(ctx, req)
	}
	return w.plan, nil
}

type nativeStartWorkspacePlan struct {
	binding               protocol.AgentWorkspaceBinding
	setup                 integration.AgentStartSetupPreview
	sandbox               integration.AgentStartSandboxPreview
	readiness             integration.AgentStartReadinessPreview
	registry              integration.AgentStartRegistryPreview
	observeRegistry       func(context.Context) integration.AgentStartRegistryEvidence
	observeSandboxRuntime func(context.Context) integration.AgentStartSandboxRuntimeEvidence
	registryReads         atomic.Int32
	onRegistry            func()
	sharedDirectory       integration.AgentStartSharedDirectoryPreview
	sharedReads           atomic.Int32
	onShared              func()
	note                  integration.AgentStartNotePreview
	noteReads             atomic.Int32
	onNote                func()
	worktrees             integration.AgentStartWorktreePreview
	worktreeReads         atomic.Int32
	onWorktree            func()
	readinessReads        atomic.Int32
	onReadiness           func()
	sandboxReads          atomic.Int32
	mounts                integration.AgentStartMountPreview
	mountReads            atomic.Int32
	ports                 integration.AgentStartPortPreview
	portReads             atomic.Int32
	onPort                func()
	onSetup               func()
	onMount               func()
	onSandbox             func()
	reads                 atomic.Int32
	expiry                time.Time
	size                  int
	calls                 atomic.Int32
	execute               func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error)
}

func (p *nativeStartWorkspacePlan) Binding() protocol.AgentWorkspaceBinding { return p.binding }
func (p *nativeStartWorkspacePlan) ExpiresAt() time.Time                    { return p.expiry }
func (p *nativeStartWorkspacePlan) RetainedBytes() int                      { return p.size }
func (p *nativeStartWorkspacePlan) SetupPreview() integration.AgentStartSetupPreview {
	p.reads.Add(1)
	if p.onSetup != nil {
		p.onSetup()
	}
	return p.setup
}
func (p *nativeStartWorkspacePlan) SandboxPreview() integration.AgentStartSandboxPreview {
	p.sandboxReads.Add(1)
	if p.onSandbox != nil {
		p.onSandbox()
	}
	return p.sandbox
}
func (p *nativeStartWorkspacePlan) ReadinessPreview() integration.AgentStartReadinessPreview {
	p.readinessReads.Add(1)
	if p.onReadiness != nil {
		p.onReadiness()
	}
	return p.readiness
}
func (p *nativeStartWorkspacePlan) NotePreview() integration.AgentStartNotePreview {
	p.noteReads.Add(1)
	if p.onNote != nil {
		p.onNote()
	}
	return p.note
}
func (p *nativeStartWorkspacePlan) ObserveRegistry(ctx context.Context) integration.AgentStartRegistryEvidence {
	if p.observeRegistry == nil {
		return integration.AgentStartRegistryEvidence{}
	}
	return p.observeRegistry(ctx)
}
func (p *nativeStartWorkspacePlan) ObserveSandboxRuntime(ctx context.Context) integration.AgentStartSandboxRuntimeEvidence {
	if p.observeSandboxRuntime != nil {
		return p.observeSandboxRuntime(ctx)
	}
	return integration.AgentStartSandboxRuntimeEvidence{}
}
func (p *nativeStartWorkspacePlan) RegistryPreview() integration.AgentStartRegistryPreview {
	p.registryReads.Add(1)
	if p.onRegistry != nil {
		p.onRegistry()
	}
	return p.registry
}
func (p *nativeStartWorkspacePlan) SharedDirectoryPreview() integration.AgentStartSharedDirectoryPreview {
	p.sharedReads.Add(1)
	if p.onShared != nil {
		p.onShared()
	}
	return p.sharedDirectory
}
func (p *nativeStartWorkspacePlan) WorktreePreview() integration.AgentStartWorktreePreview {
	p.worktreeReads.Add(1)
	if p.onWorktree != nil {
		p.onWorktree()
	}
	return p.worktrees
}
func (p *nativeStartWorkspacePlan) MountPreview() integration.AgentStartMountPreview {
	p.mountReads.Add(1)
	if p.onMount != nil {
		p.onMount()
	}
	return p.mounts
}
func (p *nativeStartWorkspacePlan) PortPreview() integration.AgentStartPortPreview {
	p.portReads.Add(1)
	if p.onPort != nil {
		p.onPort()
	}
	return p.ports
}
func (p *nativeStartWorkspacePlan) Execute(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
	p.calls.Add(1)
	if p.execute != nil {
		return p.execute(ctx, complete)
	}
	return p.binding, complete(ctx, p.binding)
}
func nativeStartPlanFixture(t *testing.T) (Registration, *Manager, *nativeStartWorkspaceFixture) {
	t.Helper()
	reg := probeFixture(t)
	dir, _ := instanceDir(reg.ID)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	p := &nativeStartWorkspacePlan{binding: reg.Workspace, expiry: time.Now().Add(30 * time.Second), size: 128 * 1024, setup: integration.AgentStartSetupPreview{Location: integration.AgentStartSetupNone}}
	p.sandbox = integration.AgentStartSandboxPreview{Effect: integration.AgentStartSandboxNone}
	p.readiness, _ = integration.NewAgentStartReadinessPreview("", "", nil, 0)
	p.sharedDirectory, _ = integration.NewAgentStartSharedDirectoryPreview(reg.Workspace.Path, "")
	p.registry = nativeStartRegistryFixture(t, reg.Workspace)
	p.note, _ = integration.NewAgentStartNotePreview(reg.Workspace.Path, integration.AgentStartNote{Effect: integration.AgentStartNoteNone})
	p.worktrees, _ = integration.NewAgentStartWorktreePreview(reg.Workspace.Path, nil)
	w := &nativeStartWorkspaceFixture{binding: reg.Workspace, plan: p}
	return reg, New(w), w
}
func allowStartGuard(_ context.Context, execute func() error) error { return execute() }
func prepareNativeStart(t *testing.T, m *Manager, reg Registration, guard integration.AgentStartGuard) StartPlan {
	t.Helper()
	p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, guard)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func assertNativeStartUnchanged(t *testing.T, reg Registration, before registrationAdmissionFile, m *Manager) {
	t.Helper()
	dir, _ := instanceDir(reg.ID)
	after := registrationAdmissionSnapshot(t, filepath.Join(dir, "registration.json"))
	if !sameStopFile(before.info, after.info) || !bytes.Equal(before.data, after.data) || before.link != after.link {
		t.Fatal("refused admission rewrote registration")
	}
	if m.retry[reg.ID].attempts != 3 {
		t.Fatal("refused admission cleared retry")
	}
}
func startFixtureRegistration(t *testing.T, reg Registration) registrationAdmissionFile {
	t.Helper()
	dir, _ := instanceDir(reg.ID)
	return registrationAdmissionSnapshot(t, filepath.Join(dir, "registration.json"))
}
func requireStartRefusal(t *testing.T, err error) {
	t.Helper()
	if err == nil || err.Error() != startPlanUnavailable().Error() {
		t.Fatal("missing or unsanitized startup refusal", err)
	}
}

func TestNativeStartPlanCapturePrivateBoundedEffectFree(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	m.retry[reg.ID] = retryState{attempts: 3}
	dir, _ := instanceDir(reg.ID)
	for _, name := range []string{"snapshot.json", "ingress.token", "collection.json", "schedules.json"} {
		if err := syscall.Mkfifo(filepath.Join(dir, name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := startFixtureRegistration(t, reg)
	guards := 0
	p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error { guards++; return nil })
	if p.Preview() != (integration.AgentStartPreview{ID: reg.ID, Desired: reg.Desired, Runner: p.capture.runner, Setup: w.plan.setup, Sandbox: w.plan.sandbox, Readiness: w.plan.readiness, Note: w.plan.note, SharedDirectory: w.plan.sharedDirectory, Registry: w.plan.registry, Worktrees: w.plan.worktrees}) || !p.Preview().Runner.ValidFor(reg.ID, reg.Workspace) || p.RetainedBytes() < w.plan.size+p.Preview().Runner.RetainedBytes() || p.RetainedBytes() > startPlanRetainedLimit || p.ExpiresAt().After(w.plan.expiry) || !time.Now().Before(p.ExpiresAt()) {
		t.Fatal("bad retained metadata")
	}
	preview := p.Preview()
	preview.ID = "other"
	if p.Preview().ID != reg.ID {
		t.Fatal("mutable metadata rebound native capture")
	}
	raw, err := json.Marshal(p)
	if err != nil || string(raw) != "{}" {
		t.Fatal("serialized private authority", string(raw), err)
	}
	raw, _ = json.Marshal(p.Preview())
	if strings.Contains(string(raw), reg.Workspace.Path) || strings.Contains(string(raw), reg.Entrypoint) {
		t.Fatal("private evidence exposed")
	}
	if guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
		t.Fatal("capture executed")
	}
	assertNativeStartUnchanged(t, reg, before, m)
	if _, err := os.Stat(filepath.Join(filepath.Dir(os.Getenv("RADAR_SOCKET")), "leases")); !os.IsNotExist(err) {
		t.Fatal("capture acquired leases", err)
	}
	var zero StartPlan
	if zero.Preview() != (integration.AgentStartPreview{}) || zero.RetainedBytes() != 0 || !zero.ExpiresAt().IsZero() {
		t.Fatal("nonzero empty plan")
	}
	requireStartRefusal(t, zero.Execute(context.Background()))
}

func TestNativeStartPlanCaptureRefusesUnavailableEvidence(t *testing.T) {
	for _, kind := range []string{"nil_guard", "id", "binding", "noncanonical", "busy", "cancelled", "absolute_expiry", "missing_registration", "fifo", "symlink", "root_symlink", "instance_symlink", "owner_invalid", "owner_live", "owner_fifo", "socket_file", "listener", "provider_missing", "provider_error", "nil_plan", "wrong_plan_binding", "expired_plan", "zero_budget", "oversize_budget", "drift_during_capture", "wrong_lookup", "lookup_error"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			m.retry[reg.ID] = retryState{attempts: 3}
			dir, _ := instanceDir(reg.ID)
			id, expected, guard := reg.ID, reg.Workspace, integration.AgentStartGuard(allowStartGuard)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch kind {
			case "nil_guard":
				guard = nil
			case "id":
				id = "../worker"
			case "binding":
				expected.ID = "other"
			case "noncanonical":
				expected.Path += "/../workspace"
			case "busy":
				m.mu.Lock()
				defer m.mu.Unlock()
			case "cancelled":
				cancel()
			case "absolute_expiry":
				ctx = startPlanDeadlineContext{Context: ctx, at: time.Now().Add(-time.Second)}
			case "missing_registration":
				if err := os.Remove(filepath.Join(dir, "registration.json")); err != nil {
					t.Fatal(err)
				}
			case "fifo", "symlink":
				registrationAdmissionDrift(t, reg, kind)
			case "root_symlink", "instance_symlink":
				path := dir
				if kind == "root_symlink" {
					path = filepath.Dir(dir)
				}
				if err := os.Rename(path, path+".saved"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(path+".saved", path); err != nil {
					t.Fatal(err)
				}
			case "owner_invalid", "owner_live":
				raw := "private-invalid-owner"
				if kind == "owner_live" {
					raw = strconv.Itoa(os.Getpid())
				}
				if err := os.WriteFile(filepath.Join(dir, "pid"), []byte(raw), 0600); err != nil {
					t.Fatal(err)
				}
			case "owner_fifo":
				if err := syscall.Mkfifo(filepath.Join(dir, "pid"), 0600); err != nil {
					t.Fatal(err)
				}
			case "socket_file":
				path, _ := socketPath(reg.ID)
				if err := os.WriteFile(path, []byte("private-listener"), 0600); err != nil {
					t.Fatal(err)
				}
			case "listener":
				nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"worker"}`, nativeStatusSnapshot(reg))
			case "provider_missing":
				m.workspace = workspaceFixture{lookup: func(context.Context, string) (protocol.AgentWorkspaceBinding, error) { return reg.Workspace, nil }}
			case "provider_error":
				w.capture = func(context.Context, integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error) {
					return nil, errors.New("private provider error")
				}
			case "nil_plan":
				w.capture = func(context.Context, integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error) {
					return nil, nil
				}
			case "wrong_plan_binding":
				w.plan.binding.ID = "other"
			case "expired_plan":
				w.plan.expiry = time.Now().Add(-time.Second)
			case "zero_budget":
				w.plan.size = 0
			case "oversize_budget":
				w.plan.size = startPlanRetainedLimit
			case "drift_during_capture":
				w.capture = func(context.Context, integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error) {
					registrationAdmissionDrift(t, reg, "extension")
					return w.plan, nil
				}
			case "wrong_lookup":
				w.binding.ID = "other"
			case "lookup_error":
				w.lookup = func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
					return reg.Workspace, errors.New("private lookup")
				}
			}
			_, err := m.PrepareStart(ctx, id, expected, guard)
			requireStartRefusal(t, err)
			if w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 || m.retry[reg.ID].attempts != 3 {
				t.Fatal("failed capture executed or cleared retries")
			}
		})
	}
}

type startPlanDeadlineContext struct {
	context.Context
	at time.Time
}

func (c startPlanDeadlineContext) Deadline() (time.Time, bool) { return c.at, true }

func TestNativeStartPlanConsumesBeforeEveryRefusal(t *testing.T) {
	for _, kind := range []string{"cancelled", "absolute_expiry", "expired", "busy", "entrypoint", "desired", "collection", "workspace", "extension", "same_bytes_replacement", "same_inode_rewrite", "missing", "symlink", "fifo", "instance_replacement", "root_replacement", "owner_added", "listener_added", "binding", "denied", "skipped", "guard_drift", "workspace_failure", "workspace_changed_before_completion"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			m.retry[reg.ID] = retryState{attempts: 3}
			dir, _ := instanceDir(reg.ID)
			guard := integration.AgentStartGuard(allowStartGuard)
			switch kind {
			case "denied":
				guard = func(context.Context, func() error) error { return errors.New("private denied") }
			case "skipped":
				guard = func(context.Context, func() error) error { return nil }
			case "guard_drift":
				guard = func(_ context.Context, execute func() error) error {
					registrationAdmissionDrift(t, reg, "extension")
					return execute()
				}
			}
			p := prepareNativeStart(t, m, reg, guard)
			copy := p
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			unlock := func() {}
			switch kind {
			case "cancelled":
				cancel()
			case "absolute_expiry":
				ctx = startPlanDeadlineContext{Context: ctx, at: time.Now().Add(-time.Second)}
			case "expired":
				p.capture.expires = time.Now().Add(-time.Second)
			case "busy":
				m.mu.Lock()
				unlock = m.mu.Unlock
			case "owner_added":
				if err := os.WriteFile(filepath.Join(dir, "pid"), []byte("987654"), 0600); err != nil {
					t.Fatal(err)
				}
			case "listener_added":
				nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"worker"}`, nativeStatusSnapshot(reg))
			case "binding":
				w.binding.ID = "other"
			case "workspace_failure":
				w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
					return reg.Workspace, errors.New("private failure")
				}
			case "workspace_changed_before_completion":
				w.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
					registrationAdmissionDrift(t, reg, "extension")
					_ = complete(ctx, reg.Workspace)
					return reg.Workspace, nil
				}
			case "denied", "skipped", "guard_drift":
			default:
				registrationAdmissionDrift(t, reg, kind)
			}
			before := startFixtureRegistration(t, reg)
			requireStartRefusal(t, p.Execute(ctx))
			unlock()
			requireStartRefusal(t, copy.Execute(context.Background()))
			if kind != "guard_drift" && kind != "workspace_changed_before_completion" {
				assertNativeStartUnchanged(t, reg, before, m)
			}
			if m.retry[reg.ID].attempts != 3 || w.ordinary.Load() != 0 || w.plan.calls.Load() > 1 {
				t.Fatal("refusal replayed or changed retry")
			}
		})
	}
}

func TestNativeStartPlanOriginalGuardAndCallbackLifetimes(t *testing.T) {
	for _, kind := range []string{"retained_guard", "repeated_guard", "swallowed_native_failure", "recovered_native_panic", "retained_completion", "repeated_completion", "missing_completion", "wrong_completion_binding", "cancelled_completion", "late_expiry"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			m.retry[reg.ID] = retryState{attempts: 3}
			before := startFixtureRegistration(t, reg)
			var saved func() error
			var savedComplete func(context.Context, protocol.AgentWorkspaceBinding) error
			guard := integration.AgentStartGuard(allowStartGuard)
			if kind == "retained_guard" {
				guard = func(_ context.Context, e func() error) error { saved = e; return nil }
			}
			if kind == "repeated_guard" {
				guard = func(_ context.Context, e func() error) error { _ = e(); _ = e(); return nil }
			}
			if kind == "swallowed_native_failure" {
				guard = func(_ context.Context, e func() error) error { _ = e(); return nil }
			}
			if kind == "recovered_native_panic" {
				guard = func(_ context.Context, e func() error) (err error) { defer func() { _ = recover() }(); return e() }
			}
			p := prepareNativeStart(t, m, reg, guard)
			w.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				switch kind {
				case "recovered_native_panic":
					panic("private native panic")
				case "retained_completion":
					savedComplete = complete
				case "repeated_completion":
					changed := reg.Workspace
					changed.ID = "other"
					_ = complete(ctx, changed)
					_ = complete(ctx, reg.Workspace)
				case "wrong_completion_binding":
					changed := reg.Workspace
					changed.ID = "other"
					_ = complete(ctx, changed)
				case "cancelled_completion":
					c, cancel := context.WithCancel(ctx)
					cancel()
					_ = complete(c, reg.Workspace)
				case "late_expiry":
					p.capture.expires = time.Now().Add(-time.Second)
				}
				if kind == "swallowed_native_failure" || kind == "repeated_guard" {
					return reg.Workspace, errors.New("private native failure")
				}
				return reg.Workspace, nil
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			if saved != nil {
				// This is the shared trusted guard's INTERNAL closed callback,
				// not the operation-specific public Execute error boundary.
				if err := saved(); err == nil {
					t.Fatal("retained guard callback executed after close")
				}
			}
			if savedComplete != nil {
				if err := savedComplete(context.Background(), reg.Workspace); err == nil {
					t.Fatal("late completion accepted")
				}
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			assertNativeStartUnchanged(t, reg, before, m)
			if w.plan.calls.Load() > 1 || w.ordinary.Load() != 0 {
				t.Fatal("guard replayed native plan")
			}
		})
	}
}

func TestNativeStartPlanConcurrentCopiesExecuteOnce(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	p := prepareNativeStart(t, m, reg, allowStartGuard)
	w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
		return reg.Workspace, errors.New("private native failure")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(copy StartPlan) {
			defer wg.Done()
			if copy.Execute(context.Background()) == nil {
				t.Error("failure became success")
			}
		}(p)
	}
	wg.Wait()
	if w.plan.calls.Load() != 1 || w.ordinary.Load() != 0 {
		t.Fatal("concurrent copies replayed", w.plan.calls.Load())
	}
}

func TestNativeStartPlanExecutesExistingRunnerAndRetainsPartialIntent(t *testing.T) {
	for _, kind := range []string{"healthy", "unrelated_write", "launch_failure", "owner_before_completion", "listener_before_completion", "native_error_after_start", "expiry_after_start", "guard_error_after_start", "definition_drift_after_start"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			_, file, _, _ := runtime.Caller(0)
			repo := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
			reg.Entrypoint = filepath.Join(repo, "agent-host/examples/counter.ts")
			if err := os.MkdirAll(reg.Workspace.Path, 0700); err != nil {
				t.Fatal(err)
			}
			if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{}`), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", filepath.Join(repo, "agent-host/src/runner.ts"))
			if kind == "launch_failure" {
				t.Setenv("RADAR_AGENT_HOST", filepath.Join(t.TempDir(), "missing-runner.js"))
			}
			UseWorkspaceBindingFixture(t, reg.Workspace)
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_ = stop(ctx, reg)
			})
			m.retry[reg.ID] = retryState{attempts: 3}
			guards := 0
			p := prepareNativeStart(t, m, reg, func(_ context.Context, e func() error) error {
				guards++
				err := e()
				if kind == "guard_error_after_start" {
					return errors.New("private-guard-after-start")
				}
				if kind == "definition_drift_after_start" {
					changed, err := load(reg.ID)
					if err != nil {
						t.Fatal(err)
					}
					changed.Entrypoint = "private-replacement"
					if err := atomicJSON(filepath.Join(dir, "registration.json"), changed); err != nil {
						t.Fatal(err)
					}
				}
				return err
			})
			before := startFixtureRegistration(t, reg)
			if kind == "unrelated_write" {
				if err := os.WriteFile(filepath.Join(dir, "unrelated"), []byte("unchanged admission"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			w.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				switch kind {
				case "owner_before_completion":
					if err := os.WriteFile(filepath.Join(dir, "pid"), []byte("987654"), 0600); err != nil {
						t.Fatal(err)
					}
				case "listener_before_completion":
					path, _ := socketPath(reg.ID)
					listener, err := net.Listen("unix", path)
					if err != nil {
						t.Fatal(err)
					}
					defer listener.Close()
				}
				err := complete(ctx, reg.Workspace)
				if kind == "native_error_after_start" {
					return reg.Workspace, errors.New("private native failure after effects")
				}
				if kind == "expiry_after_start" {
					p.capture.expires = time.Now().Add(-time.Second)
				}
				return reg.Workspace, err
			}
			started := time.Now()
			err := p.Execute(context.Background())
			observed := p.Observation()
			if kind == "expiry_after_start" || kind == "definition_drift_after_start" {
				if observed != (integration.AgentStartObservation{}) {
					t.Fatal("expired startup retained evidence", observed)
				}
			} else {
				registration, runner := integration.AgentStartRegistrationDesired, integration.AgentStartRunnerPresent
				if kind == "launch_failure" {
					runner = integration.AgentStartRunnerAbsent
				}
				if kind == "owner_before_completion" || kind == "listener_before_completion" {
					registration, runner = integration.AgentStartRegistrationOriginal, integration.AgentStartRunnerAbsent
				}
				if observed.Registration != registration || observed.Runner != runner || observed.ObservedAt.Before(started) || observed.ObservedAt.After(time.Now()) {
					t.Fatal("native startup return conflated with independent evidence", observed)
				}
			}
			copy, frozen := p, observed
			observed.Runner = integration.AgentStartRunnerUnknown
			if copy.Observation() != frozen {
				t.Fatal("mutable/copy observation")
			}
			success := kind == "healthy" || kind == "unrelated_write" || kind == "definition_drift_after_start"
			if success && err != nil {
				t.Fatal("healthy retained native start failed", err)
			}
			if !success {
				requireStartRefusal(t, err)
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			if guards != 1 || w.plan.calls.Load() != 1 || w.ordinary.Load() != 0 {
				t.Fatal("lost original guard/native path", guards, w.plan.calls.Load(), w.ordinary.Load())
			}
			if kind == "owner_before_completion" || kind == "listener_before_completion" {
				assertNativeStartUnchanged(t, reg, before, m)
				return
			}
			current, loadErr := load(reg.ID)
			if loadErr != nil || !current.Desired {
				t.Fatal("accepted effects rolled back intent", loadErr)
			}
			if _, exists := m.retry[reg.ID]; exists {
				t.Fatal("accepted intent restored retry")
			}
			if success || kind == "native_error_after_start" || kind == "expiry_after_start" || kind == "guard_error_after_start" {
				s, err := observeRunner(context.Background(), reg)
				if err != nil || !s.Running {
					t.Fatal("native runner was not started", err)
				}
			}
		})
	}
}

// Exercise the actual final launch boundary after native desired persistence.
// Lookup mutates at the existing log-preparation checkpoint, not a timed sleep.
func TestNativeStartPlanOwnerContinuityBeforeLaunch(t *testing.T) {
	for _, kind := range []string{"owner", "listener", "accepted_registration", "unrelated"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
			quoted, _ := json.Marshal(marker)
			if err := os.WriteFile(host, []byte("require('node:fs').writeFileSync("+string(quoted)+", 'launched');\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", host)
			m.retry[reg.ID] = retryState{attempts: 3}
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			injected := false
			w.lookup = func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
				if !injected {
					if _, err := os.Stat(filepath.Join(dir, "runner.log")); err == nil {
						injected = true
						switch kind {
						case "owner":
							if err := os.WriteFile(filepath.Join(dir, "pid"), []byte("987654"), 0600); err != nil {
								t.Fatal(err)
							}
						case "listener":
							path, _ := socketPath(reg.ID)
							listener, err := net.Listen("unix", path)
							if err != nil {
								t.Fatal(err)
							}
							t.Cleanup(func() { listener.Close() })
						case "accepted_registration":
							current, err := load(reg.ID)
							if err != nil || !current.Desired {
								t.Fatal("mutation preceded own desired write", err)
							}
							registrationAdmissionDrift(t, current, "extension")
						case "unrelated":
							if err := os.WriteFile(filepath.Join(dir, "unrelated"), []byte("safe"), 0600); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
				return reg.Workspace, nil
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			if !injected {
				t.Fatal("did not reach final retained owner check")
			}
			_, err := os.Stat(marker)
			if kind == "unrelated" && err != nil || kind != "unrelated" && !os.IsNotExist(err) {
				t.Fatal("stale child launched or healthy control withheld", kind, err)
			}
			if _, exists := m.retry[reg.ID]; exists {
				t.Fatal("late refusal restored retry after accepted intent")
			}
			requireStartRefusal(t, p.Execute(context.Background()))
		})
	}
}

func TestNativeStartPlanOriginalDeadlinesBoundExecution(t *testing.T) {
	for _, kind := range []string{"caller", "native"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			until := time.Now().Add(3 * time.Second)
			if kind == "native" {
				w.plan.expiry = until
			}
			p := prepareNativeStart(t, m, reg, func(ctx context.Context, e func() error) error {
				d, ok := ctx.Deadline()
				if !ok || d.After(until) || d.After(time.Now().Add(15*time.Second)) {
					t.Fatal("renewed original deadline", d, until)
				}
				return e()
			})
			original := p.ExpiresAt()
			w.plan.execute = func(ctx context.Context, _ func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				d, ok := ctx.Deadline()
				if !ok || d.After(until) || d.After(original) {
					t.Fatal("native execution renewed original expiry", d, original)
				}
				return reg.Workspace, errors.New("fixture failure")
			}
			ctx := context.Background()
			if kind == "caller" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, until)
				defer cancel()
			}
			requireStartRefusal(t, p.Execute(ctx))
			if p.ExpiresAt() != original || w.plan.calls.Load() != 1 {
				t.Fatal("deadline/authority changed")
			}
		})
	}
}
