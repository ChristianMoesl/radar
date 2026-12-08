package agentservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"radar/internal/agentruntime"
	"radar/internal/integration"
	"radar/internal/protocol"
)

// StartPlan is private retained admission for one existing stopped registration,
// not transport, user consent, a restart transaction or an outcome observation.
// Copies share consumption; only immutable public metadata escapes. Typed callers
// must additionally bind scope/publication/approval and budget their own guard
// graph. No native cache, executable client selector or public control is added.
type StartPlan struct{ capture *startCapture }
type startCapture struct {
	mu              sync.Mutex
	consumed        bool
	manager         *Manager
	guard           integration.AgentStartGuard
	expires         time.Time
	files           stopFiles
	config          stopFile
	log             os.FileInfo
	launch          hostCommandSelection
	control         startControlEnvironment
	directory       string
	runner          integration.AgentStartRunnerPreview
	reg             Registration
	workspace       integration.AgentWorkspaceStartPlan
	setup           integration.AgentStartSetupPreview
	sandbox         integration.AgentStartSandboxPreview
	readiness       integration.AgentStartReadinessPreview
	note            integration.AgentStartNotePreview
	registry        integration.AgentStartRegistryPreview
	sharedDirectory integration.AgentStartSharedDirectoryPreview
	worktrees       integration.AgentStartWorktreePreview
	mounts          integration.AgentStartMountPreview
	ports           integration.AgentStartPortPreview
	bytes           int
	observation     integration.AgentStartObservation
}

const startPlanRetainedLimit = 16 * 1024 * 1024

func startPlanUnavailable() error {
	return errors.New("exact native agent startup unavailable or changed; outcome may be partial or unknown, do not replay or automatically retry")
}
func (p StartPlan) Preview() integration.AgentStartPreview {
	if p.capture == nil {
		return integration.AgentStartPreview{}
	}
	return integration.AgentStartPreview{ID: p.capture.reg.ID, Desired: p.capture.reg.Desired, Runner: p.capture.runner, Setup: p.capture.setup, Sandbox: p.capture.sandbox, Readiness: p.capture.readiness, Note: p.capture.note, SharedDirectory: p.capture.sharedDirectory, Registry: p.capture.registry, Worktrees: p.capture.worktrees, Mounts: p.capture.mounts, DesiredPorts: p.capture.ports}
}
func (p StartPlan) ExpiresAt() time.Time {
	if p.capture == nil {
		return time.Time{}
	}
	return p.capture.expires
}
func (p StartPlan) RetainedBytes() int {
	if p.capture == nil {
		return 0
	}
	return p.capture.bytes
}

// PrepareStart retains the ORIGINAL trusted guard, exact registration/owner and
// absent-listener evidence, and the shipped full native workspace prerequisite.
// It never prepares resources, persists intent, launches, stops or acquires a
// bundle lease. Busy/unsafe/unknown evidence and already-running registrations
// refuse; initial add, explicit bindings and restart are not supported here.
func (m *Manager) PrepareStart(ctx context.Context, id string, expected protocol.AgentWorkspaceBinding, guard integration.AgentStartGuard) (StartPlan, error) {
	fail := func() (StartPlan, error) { return StartPlan{}, startPlanUnavailable() }
	if guard == nil || removalContextError(ctx) != nil || !validID.MatchString(id) || expected.ID == "" || !filepath.IsAbs(expected.Path) || filepath.Clean(expected.Path) != expected.Path || m.workspace == nil || !m.mu.TryLock() {
		return fail()
	}
	defer m.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	planner, ok := m.workspace.(integration.AgentWorkspaceStartPlanner)
	if !ok {
		return fail()
	}
	files, reg, err := captureStopFiles(id)
	if err != nil || reg.Workspace != expected || files.socket != nil {
		return fail()
	}
	expires := time.Now().Add(30 * time.Second)
	config, err := captureStartConfig(ctx, id)
	if err != nil {
		return fail()
	}
	launch, err := captureStartLaunchPolicy(ctx)
	if err != nil {
		return fail()
	}
	directory, err := captureStartWorkingDirectory(ctx)
	if err != nil {
		return fail()
	}
	control, err := captureStartControlEnvironment(ctx)
	if err != nil {
		return fail()
	}
	dir, err := instanceDir(id)
	if err != nil {
		return fail()
	}
	log, err := captureStartLog(ctx, id)
	if err != nil {
		return fail()
	}
	supplied := ""
	if launch.override == "" {
		supplied, err = agentruntime.RunnerPath(files.rootPath)
		if err != nil {
			return fail()
		}
	}
	runner, err := integration.NewAgentStartRunnerPreview(integration.AgentStartRunnerDeclaration{ID: reg.ID, Workspace: reg.Workspace, Node: launch.node, HostOverride: launch.override, Entrypoint: reg.Entrypoint, WorkingDirectory: directory, LogPath: filepath.Join(dir, "runner.log"), LogExists: log != nil, DaemonSocket: control.socket, RadarBinary: control.binary, RadarBinaryOverride: control.binaryOverride, DataDirectory: dir, ConfigPath: filepath.Join(dir, "config.json"), ListenerSocket: files.socketPath, SuppliedRuntime: supplied})
	if err != nil {
		return fail()
	}
	c := &startCapture{manager: m, guard: guard, expires: expires, files: files, config: config, log: log, launch: launch, control: control, directory: directory, runner: runner, reg: reg}
	if !c.current(ctx) {
		return fail()
	}
	expectedCopy := reg.Workspace
	native, err := planner.PrepareAgentWorkspaceStart(ctx, integration.AgentWorkspaceRequest{ID: reg.ID, DataDir: dir, Path: reg.Workspace.Path, Expected: &expectedCopy})
	if err != nil || native == nil || native.Binding() != reg.Workspace || !c.current(ctx) {
		return fail()
	}
	// The workspace plan's ORIGINAL deadline can only shorten this admission.
	expiry, bytes := native.ExpiresAt(), native.RetainedBytes()
	setup := native.SetupPreview()
	sandbox := native.SandboxPreview()
	readiness := native.ReadinessPreview()
	note := native.NotePreview()
	sharedDirectory := native.SharedDirectoryPreview()
	registry := native.RegistryPreview()
	worktrees := native.WorktreePreview()
	mounts := native.MountPreview()
	ports := native.PortPreview()
	overhead := stopCaptureBytes(reg, files) + launch.retainedBytes() + control.retainedBytes() + 256 + 4*len(directory) + runner.RetainedBytes()
	if !setup.ValidFor(reg.Workspace) || !sandbox.ValidFor(reg.Workspace) || !readiness.ValidFor(reg.Workspace) || !note.ValidFor(reg.Workspace) || !sharedDirectory.ValidFor(reg.Workspace) || !registry.ValidFor(reg.Workspace) || !worktrees.ValidFor(reg.Workspace) || !mounts.ValidFor(reg.Workspace) || !ports.ValidFor(reg.Workspace) || !c.current(ctx) || removalContextError(ctx) != nil || !time.Now().Before(c.expires) || !time.Now().Before(expiry) || bytes <= 0 || bytes < setup.RetainedBytes()+readiness.RetainedBytes()+note.RetainedBytes()+sharedDirectory.RetainedBytes()+registry.RetainedBytes()+worktrees.RetainedBytes()+mounts.RetainedBytes()+ports.RetainedBytes() || bytes > startPlanRetainedLimit-overhead {
		return fail()
	}
	if expiry.Before(c.expires) {
		c.expires = expiry
	}
	c.workspace, c.bytes, c.setup, c.sandbox, c.readiness, c.note, c.worktrees, c.mounts, c.ports = native, overhead+bytes, setup, sandbox, readiness, note, worktrees, mounts, ports
	c.sharedDirectory = sharedDirectory
	c.registry = registry
	return StartPlan{capture: c}, nil
}

// Recheck original leaf bytes/identities and absent listener before accepting
// desired intent. After our own write only registration continuity advances in
// the existing startup executor; original owner/socket/directory evidence remains
// authoritative until child launch. These are point-in-time checks, not a
// filesystem reservation, restored-change detector or PID-incarnation attestation.
func (c *startCapture) current(ctx context.Context) bool      { return c.evidence(ctx, true) }
func (c *startCapture) ownerCurrent(ctx context.Context) bool { return c.evidence(ctx, false) }
func (c *startCapture) evidence(ctx context.Context, registration bool) bool {
	if removalContextError(ctx) != nil || !time.Now().Before(c.expires) || !c.launchCurrent(ctx) || !c.logCurrent(ctx) {
		return false
	}
	binding, err := c.manager.workspace.AgentWorkspace(ctx, c.reg.Workspace.Path)
	if err != nil || binding != c.reg.Workspace {
		return false
	}
	before, _, err := captureStopFiles(c.reg.ID)
	if err != nil || !c.sameOwners(before) || registration && !sameStopLeaf(c.files.registration, before.registration) || !c.configCurrent(ctx) {
		return false
	}
	alive, err := ownerAlive(c.reg)
	if err != nil || alive || !c.configCurrent(ctx) {
		return false
	}
	after, _, err := captureStopFiles(c.reg.ID)
	return err == nil && before.same(after) && c.launchCurrent(ctx) && c.logCurrent(ctx) && removalContextError(ctx) == nil && time.Now().Before(c.expires)
}
func (c *startCapture) sameOwners(f stopFiles) bool {
	return c.files.rootPath == f.rootPath && c.files.socketPath == f.socketPath && sameStopFile(c.files.root, f.root) && sameStopFile(c.files.instance, f.instance) && sameStopFile(c.files.socket, f.socket) && sameStopLeaf(c.files.owner, f.owner)
}

// Execute consumes BEFORE every cancellation/expiry/busy/drift/guard refusal.
// The original caller guard wraps the entire existing preparation/startup path.
// Native preparation uses the retained workspace plan, never generic Handle,
// replanning from a digest or a parallel launcher. Errors/panic/lost response do
// not restore authority or roll back accepted intent/resource/runner effects.
// A nil return is not independently grounded readiness or completed agent work.
func (p StartPlan) Execute(ctx context.Context) (result error) {
	if p.capture == nil {
		return startPlanUnavailable()
	}
	c := p.capture
	c.mu.Lock()
	if c.consumed {
		c.mu.Unlock()
		return startPlanUnavailable()
	}
	c.consumed = true
	c.mu.Unlock()
	m := c.manager
	if removalContextError(ctx) != nil || !time.Now().Before(c.expires) || !m.mu.TryLock() {
		return startPlanUnavailable()
	}
	defer m.mu.Unlock()
	deadline := time.Now().Add(15 * time.Second)
	if c.expires.Before(deadline) {
		deadline = c.expires
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	var observation integration.AgentStartObservation
	defer func() {
		if removalContextError(ctx) != nil || !time.Now().Before(c.expires) {
			observation = integration.AgentStartObservation{}
			result = startPlanUnavailable()
		}
		if result != nil {
			result = startPlanUnavailable()
		}
		c.mu.Lock()
		c.observation = observation
		c.mu.Unlock()
	}()
	if !c.current(ctx) {
		return startPlanUnavailable()
	}
	attempted := false
	err := runNativeGuard(ctx, c.guard, func() error {
		if !c.current(ctx) {
			return startPlanUnavailable()
		}
		attempted = true
		return m.startWithRetainedWorkspace(ctx, c.reg, protocol.AgentRequest{}, c)
	})
	if attempted {
		observation = c.observeStart(ctx, captureStopFiles, observeRunner)
	}
	return err
}
