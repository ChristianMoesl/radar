package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// This native workspace prerequisite is not agent-start authority or consent.
// Only its trusted in-process consumer may supply the startup continuation. A
// future typed start adapter must also retain exact agent/owner evidence, scope,
// caller admission and its original deadline. No public control is enabled here.
type agentWorkspaceStartPlan struct{ capture *agentWorkspaceStartCapture }
type agentWorkspaceStartCapture struct {
	mu                sync.Mutex
	consumed          bool
	expires           time.Time
	bytes             int
	req               integration.AgentWorkspaceRequest
	options           CreateOptions
	native            creationPlanCapture
	binding           protocol.AgentWorkspaceBinding
	setup             integration.AgentStartSetupPreview
	sandbox           integration.AgentStartSandboxPreview
	readiness         integration.AgentStartReadinessPreview
	note              integration.AgentStartNotePreview
	registry          integration.AgentStartRegistryPreview
	sharedDirectory   integration.AgentStartSharedDirectoryPreview
	worktrees         integration.AgentStartWorktreePreview
	mounts            integration.AgentStartMountPreview
	ports             integration.AgentStartPortPreview
	rootPath, dirPath string
	root, dir, leaf   os.FileInfo
	intent            [32]byte
	runner            Runner
	loadOptions       func() (CreateOptions, error)

	registryObservationReady bool // Shared post-attempt registry/runtime read gate; protected by mu, not admission.
}

const agentWorkspaceStartLimit = 1024 * 1024

func agentWorkspaceStartUnavailable() error {
	return errors.New("exact native agent workspace preparation unavailable or changed; outcome may be partial or unknown, do not replay or automatically retry")
}

func (p agentWorkspaceStartPlan) Binding() protocol.AgentWorkspaceBinding {
	if p.capture == nil {
		return protocol.AgentWorkspaceBinding{}
	}
	return p.capture.binding
}
func (p agentWorkspaceStartPlan) ExpiresAt() time.Time {
	if p.capture == nil {
		return time.Time{}
	}
	return p.capture.expires
}
func (p agentWorkspaceStartPlan) SetupPreview() integration.AgentStartSetupPreview {
	if p.capture == nil {
		return integration.AgentStartSetupPreview{}
	}
	return p.capture.setup
}
func (p agentWorkspaceStartPlan) SandboxPreview() integration.AgentStartSandboxPreview {
	if p.capture == nil {
		return integration.AgentStartSandboxPreview{}
	}
	return p.capture.sandbox
}
func (p agentWorkspaceStartPlan) ReadinessPreview() integration.AgentStartReadinessPreview {
	if p.capture == nil {
		return integration.AgentStartReadinessPreview{}
	}
	return p.capture.readiness
}
func (p agentWorkspaceStartPlan) NotePreview() integration.AgentStartNotePreview {
	if p.capture == nil {
		return integration.AgentStartNotePreview{}
	}
	return p.capture.note
}
func (p agentWorkspaceStartPlan) RegistryPreview() integration.AgentStartRegistryPreview {
	if p.capture == nil {
		return integration.AgentStartRegistryPreview{}
	}
	return p.capture.registry
}
func (p agentWorkspaceStartPlan) SharedDirectoryPreview() integration.AgentStartSharedDirectoryPreview {
	if p.capture == nil {
		return integration.AgentStartSharedDirectoryPreview{}
	}
	return p.capture.sharedDirectory
}
func (p agentWorkspaceStartPlan) WorktreePreview() integration.AgentStartWorktreePreview {
	if p.capture == nil {
		return integration.AgentStartWorktreePreview{}
	}
	return p.capture.worktrees
}
func (p agentWorkspaceStartPlan) MountPreview() integration.AgentStartMountPreview {
	if p.capture == nil {
		return integration.AgentStartMountPreview{}
	}
	return p.capture.mounts
}
func (p agentWorkspaceStartPlan) PortPreview() integration.AgentStartPortPreview {
	if p.capture == nil {
		return integration.AgentStartPortPreview{}
	}
	return p.capture.ports
}
func (p agentWorkspaceStartPlan) RetainedBytes() int {
	if p.capture == nil {
		return 0
	}
	return p.capture.bytes
}

// PrepareAgentWorkspaceStart captures an existing managed workspace, never an
// initial add, explicit binding, client plan ID/note or executable selector. The
// full native plan/request stay private. Capture does not apply or acquire bundle
// leases. The native planner may take its ordinary metadata locks.
func (s Source) PrepareAgentWorkspaceStart(ctx context.Context, req integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error) {
	// Retain only the needed immutable ID in the options-loader closure, never
	// a caller's request graph or a zero-length note's backing allocation.
	id := strings.Clone(req.ID)
	load := func() (CreateOptions, error) {
		return s.createOptions(integration.ManagedWorkspaceRequest{PrepareOnly: true, Name: "agent-" + id, TaskLinkingKey: "radar.agent:" + id})
	}
	return captureAgentWorkspaceStart(ctx, ExecRunner{}, load, req)
}

func workspaceStartExpired(ctx context.Context) bool {
	if ctx.Err() != nil {
		return true
	}
	d, ok := ctx.Deadline()
	return ok && !time.Now().Before(d)
}

// Snapshot options through their data-only projection; the trusted note service
// is shared, not serialized, cloned or accepted from a client.
func workspaceStartOptions(options CreateOptions) ([]byte, error) {
	options.NoteAuthor = nil
	return json.Marshal(struct {
		Options          CreateOptions
		CreationRecovery bool
	}{options, options.agentCreationRecovery})
}
func cloneWorkspaceStartOptions(options CreateOptions) (CreateOptions, error) {
	raw, err := workspaceStartOptions(options)
	if err != nil || len(raw) > agentWorkspaceStartLimit {
		return CreateOptions{}, agentWorkspaceStartUnavailable()
	}
	var copy struct {
		Options          CreateOptions
		CreationRecovery bool
	}
	if json.Unmarshal(raw, &copy) != nil {
		return CreateOptions{}, agentWorkspaceStartUnavailable()
	}
	copy.Options.NoteAuthor = options.NoteAuthor
	copy.Options.agentCreationRecovery = copy.CreationRecovery
	return copy.Options, nil
}

func captureAgentWorkspaceStart(ctx context.Context, runner Runner, load func() (CreateOptions, error), req integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error) {
	fail := func() (integration.AgentWorkspaceStartPlan, error) { return nil, agentWorkspaceStartUnavailable() }
	if workspaceStartExpired(ctx) || load == nil || runner == nil || req.Expected == nil || req.Expected.ID == "" || req.ID == "" || len(req.ID) > 64 || req.Preview || req.PlanID != "" || len(req.Note) != 0 || req.Complete != nil || !filepath.IsAbs(req.DataDir) || filepath.Clean(req.DataDir) != req.DataDir || req.Path != req.Expected.Path || !filepath.IsAbs(req.Path) || filepath.Clean(req.Path) != req.Path {
		return fail()
	}
	expected := *req.Expected
	// The accepted capture has no caller-owned payload slices or completion.
	// Expected is copied, so later request mutations cannot rebind the capture.
	req = integration.AgentWorkspaceRequest{ID: strings.Clone(req.ID), DataDir: strings.Clone(req.DataDir), Path: strings.Clone(req.Path), Expected: &expected}
	// Capturing the workspace is a bounded prerequisite, not permission to renew
	// the future caller's deadline. The returned expiry retains monotonic time.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c := &agentWorkspaceStartCapture{req: req, runner: runner, loadOptions: load, dirPath: req.DataDir, rootPath: filepath.Dir(req.DataDir)}
	var err error
	c.root, err = os.Lstat(c.rootPath)
	if err != nil || !c.root.IsDir() {
		return fail()
	}
	c.dir, err = os.Lstat(c.dirPath)
	if err != nil || !c.dir.IsDir() {
		return fail()
	}
	path := filepath.Join(req.DataDir, "workspace.json")
	c.leaf, err = os.Lstat(path)
	if err != nil || !c.leaf.Mode().IsRegular() || c.leaf.Size() < 0 || c.leaf.Size() > agentWorkspaceStartLimit {
		return fail()
	}
	data, err := readAgentWorkspaceIntentBounded(path, agentWorkspaceStartLimit)
	if err != nil {
		return fail()
	}
	c.intent = sha256.Sum256(data)
	options, err := load()
	if err != nil {
		return fail()
	}
	options, err = cloneWorkspaceStartOptions(options)
	if err != nil {
		return fail()
	}
	preview := req
	preview.Preview = true
	binding, _, err := prepareAgentWorkspaceRetained(ctx, runner, options, preview, false, c)
	if err != nil || binding != expected || !c.current(ctx) || c.native.plan.create || !c.native.plan.registered || !c.native.plan.prepareOnly || c.native.plan.openExisting || workspaceStartExpired(ctx) {
		return fail()
	}
	c.binding = binding
	c.options = options
	// The native planner's exact effective setup is retained even when its
	// public changes/digest only say "run repository setup". Admit only policies
	// independently available through the existing bounded/no-follow reader.
	setupPlan := c.native.plan
	setupPlan.retainedAgentStartup = true
	for _, policy := range setupPlan.setup {
		if _, err := retainedWorkspaceStartSetup(ctx, setupPlan, policy.Repository, policy.Path); err != nil {
			return fail()
		}
	}
	c.setup = workspaceStartSetupPreview(c.native.plan)
	c.sandbox = workspaceStartSandboxPreview(c.native.plan)
	c.readiness = workspaceStartReadinessPreview(c.native.plan)
	c.note = workspaceStartNotePreview(c.native.plan)
	c.sharedDirectory = workspaceStartSharedDirectoryPreview(c.native.plan)
	c.registry = workspaceStartRegistryPreview(c.native.plan)
	c.worktrees = workspaceStartWorktreePreview(c.native.plan)
	c.mounts, err = workspaceStartMountPreview(c.native.plan)
	if err != nil {
		return fail()
	}
	c.ports, err = workspaceStartPortPreview(c.native.plan)
	if err != nil || !c.setup.ValidFor(binding) || !c.sandbox.ValidFor(binding) || !c.readiness.ValidFor(binding) || !c.note.ValidFor(binding) || !c.sharedDirectory.ValidFor(binding) || !c.registry.ValidFor(binding) || !c.worktrees.ValidFor(binding) || !c.mounts.ValidFor(binding) || !c.ports.ValidFor(binding) {
		return fail()
	}
	// Full data-only private plan/request accounting includes fields deliberately
	// omitted by public JSON, such as registry recipes and worktree setup plans.
	evidence, err := json.Marshal(struct {
		Options                CreateOptions
		Request                ReconcileWorkspaceRequest
		Plan                   ReconcileWorkspacePlan
		Current, Desired       workspacegroup.Workspace
		Additions              []WorktreePlan
		Removals               []reconcileRemovalEvidence
		Setup                  []workspaceStartSetupPolicy
		Sandbox                workspaceStartSandboxEvidence
		SandboxEffect          integration.AgentStartSandboxEffect
		Ports                  workspaceStartPortEvidence
		Root, DataDir, AgentID string
	}{Options: withoutWorkspaceStartAuthor(options), Request: withoutWorkspaceStartRequestAuthor(c.native.request), Plan: c.native.plan, Current: c.native.plan.current, Desired: c.native.plan.group, Additions: workspaceStartAdditions(c.native.plan), Removals: workspaceStartRemovals(c.native.plan), Setup: c.native.plan.setup, Sandbox: c.native.plan.startupSandbox, SandboxEffect: c.native.plan.startupSandboxEffect, Ports: c.native.plan.startupPorts, Root: c.native.plan.root, DataDir: req.DataDir, AgentID: req.ID})
	if err != nil || len(evidence) > agentWorkspaceStartLimit {
		return fail()
	}
	c.bytes = 64*1024 + 4*(len(evidence)+len(data)) + c.setup.RetainedBytes() + c.readiness.RetainedBytes() + c.note.RetainedBytes() + c.sharedDirectory.RetainedBytes() + c.registry.RetainedBytes() + c.worktrees.RetainedBytes() + c.mounts.RetainedBytes() + c.ports.RetainedBytes()
	// Bind the original planner observation, never adopt a newer lifetime at
	// the reusable sandbox name after metadata/configuration reads.
	if !workspaceStartPortsCurrent(ctx, runner, c.native.plan) || !c.current(ctx) {
		return fail()
	}
	c.expires = time.Now().Add(30 * time.Second)
	return agentWorkspaceStartPlan{capture: c}, nil
}

func withoutWorkspaceStartAuthor(o CreateOptions) CreateOptions { o.NoteAuthor = nil; return o }
func withoutWorkspaceStartRequestAuthor(r ReconcileWorkspaceRequest) ReconcileWorkspaceRequest {
	r.NoteAuthor = nil
	return r
}
func workspaceStartAdditions(p ReconcileWorkspacePlan) []WorktreePlan {
	result := make([]WorktreePlan, 0, len(p.additions))
	for _, a := range p.additions {
		result = append(result, a.plan)
	}
	return result
}

type reconcileRemovalEvidence struct {
	Member       workspacegroup.Member
	DeleteBranch bool
}

func workspaceStartRemovals(p ReconcileWorkspacePlan) []reconcileRemovalEvidence {
	result := make([]reconcileRemovalEvidence, 0, len(p.removals))
	for _, a := range p.removals {
		result = append(result, reconcileRemovalEvidence{a.member, a.deleteBranch})
	}
	return result
}

func (c *agentWorkspaceStartCapture) current(ctx context.Context) bool {
	if workspaceStartExpired(ctx) {
		return false
	}
	root, e1 := os.Lstat(c.rootPath)
	dir, e2 := os.Lstat(c.dirPath)
	leaf, e3 := os.Lstat(filepath.Join(c.dirPath, "workspace.json"))
	same := func(a, b os.FileInfo) bool { return a != nil && b != nil && os.SameFile(a, b) && a.Mode() == b.Mode() }
	if e1 != nil || e2 != nil || e3 != nil || !same(c.root, root) || !same(c.dir, dir) || !same(c.leaf, leaf) || leaf.Size() != c.leaf.Size() || !leaf.ModTime().Equal(c.leaf.ModTime()) {
		return false
	}
	data, err := readAgentWorkspaceIntentBounded(filepath.Join(c.dirPath, "workspace.json"), agentWorkspaceStartLimit)
	after, statErr := os.Lstat(filepath.Join(c.dirPath, "workspace.json"))
	afterRoot, rootErr := os.Lstat(c.rootPath)
	afterDir, dirErr := os.Lstat(c.dirPath)
	return err == nil && statErr == nil && rootErr == nil && dirErr == nil && same(c.root, afterRoot) && same(c.dir, afterDir) && same(c.leaf, after) && after.Size() == c.leaf.Size() && after.ModTime().Equal(c.leaf.ModTime()) && sha256.Sum256(data) == c.intent && !workspaceStartExpired(ctx)
}

// Execute consumes before cancellation, expiry, drift or busy checks. The
// continuation is trusted in-process code, never a transport value; it runs only
// synchronously under the original native bundle admission after preparation.
// Its return is not an independent runner/resource postcondition. Accepted
// partial effects are not rolled back and never restore retry authority.
func (p agentWorkspaceStartPlan) Execute(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (binding protocol.AgentWorkspaceBinding, result error) {
	if p.capture == nil {
		return binding, agentWorkspaceStartUnavailable()
	}
	c := p.capture
	c.mu.Lock()
	if c.consumed {
		c.mu.Unlock()
		return binding, agentWorkspaceStartUnavailable()
	}
	c.consumed = true
	c.mu.Unlock()
	if complete == nil || workspaceStartExpired(ctx) || !time.Now().Before(c.expires) {
		return binding, agentWorkspaceStartUnavailable()
	}
	deadline := time.Now().Add(15 * time.Second)
	if c.expires.Before(deadline) {
		deadline = c.expires
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	nativeReturned := false
	defer func() {
		live := !workspaceStartExpired(ctx) && time.Now().Before(c.expires)
		if result != nil || !live {
			binding = protocol.AgentWorkspaceBinding{}
			result = agentWorkspaceStartUnavailable()
		}
		// Consumption alone is not an attempt. In-flight, pre-effect refusal,
		// panic, cancellation and expiry stay unknown; errors can retain effects.
		c.mu.Lock()
		c.registryObservationReady = nativeReturned && c.native.effectsEntered && live
		c.mu.Unlock()
	}()
	if !c.current(ctx) {
		return binding, agentWorkspaceStartUnavailable()
	}
	options, err := c.loadOptions()
	if err != nil {
		return binding, agentWorkspaceStartUnavailable()
	}
	// Policy changes must not disappear merely because public PlanID omits them.
	before, e1 := workspaceStartOptions(c.options)
	after, e2 := workspaceStartOptions(options)
	if e1 != nil || e2 != nil || string(before) != string(after) || reflect.TypeOf(options.NoteAuthor) != reflect.TypeOf(c.options.NoteAuthor) {
		return binding, agentWorkspaceStartUnavailable()
	}
	req := c.req
	req.Complete = complete
	// Retain the original service and immutable options, not fresh caller slices.
	binding, _, result = prepareAgentWorkspaceRetained(ctx, c.runner, c.options, req, true, c)
	if result == nil && binding != c.binding {
		result = agentWorkspaceStartUnavailable()
	}
	nativeReturned = true
	return binding, result
}

var _ integration.AgentWorkspaceStartPlanner = Source{}
var _ integration.AgentWorkspaceStartPlan = agentWorkspaceStartPlan{}
