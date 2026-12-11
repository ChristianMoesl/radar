package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"radar/internal/diagnostics"
	"radar/internal/integration"
	"radar/internal/protocol"
)

// Private exact startup admission; not an enabled daemon/CLI/Pi control.
// Trusted callers must obtain fresh exact-target user approval in the apply
// callback. Plan identity is freshness, never consent. No transport is added.
type diagnosticAgentStartView struct {
	agent, record, feedback, workspace, planID, expiresAt, operationID, scope string
	taskID                                                                    int
	revision                                                                  int64
	desired, dispatched                                                       bool
	mode, problem, outcome                                                    string
	observation                                                               integration.AgentStartObservation
	runner                                                                    integration.AgentStartRunnerPreview
	setup                                                                     integration.AgentStartSetupPreview
	sandbox                                                                   integration.AgentStartSandboxPreview
	readiness                                                                 integration.AgentStartReadinessPreview
	note                                                                      integration.AgentStartNotePreview
	registry                                                                  integration.AgentStartRegistryPreview
	sharedDirectory                                                           integration.AgentStartSharedDirectoryPreview
	worktrees                                                                 integration.AgentStartWorktreePreview
	mounts                                                                    integration.AgentStartMountPreview
	desiredPorts                                                              integration.AgentStartPortPreview
}
type diagnosticAgentStartPlan struct {
	request                     protocol.DiagnosticMaintenanceRequest
	scope                       diagnosticAgentScope
	operation                   string
	native                      integration.AgentStartPlan
	view                        diagnosticAgentStartView
	expires                     time.Time
	active, entered, dispatched atomic.Bool
}

func diagnosticAgentStartUnavailable() error {
	return errors.New("exact native agent startup unavailable or changed; outcome may be partial or unknown, do not replay or automatically retry")
}
func validDiagnosticAgentStartRequest(q protocol.DiagnosticMaintenanceRequest, id string) bool {
	return q.AgentID == id && protocol.ValidDiagnosticAgentStartRequest(q)
}

// Preparation retains one native capture with its original final guard in the
// existing per-task cleanupPlans map. It does not execute admission or persist
// anything. Startup, stop, removal and cleanup supersede each other; there is no second cache.
func (s *Server) prepareDiagnosticAgentStart(ctx context.Context, q protocol.DiagnosticMaintenanceRequest, id string) (diagnosticAgentStartView, error) {
	fail := func() (diagnosticAgentStartView, error) {
		return diagnosticAgentStartView{}, diagnosticAgentStartUnavailable()
	}
	if !validDiagnosticAgentStartRequest(q, id) || q.Mode != "preview" || ctx.Err() != nil || s.resourceSnapshot == nil || s.markResourcesPending == nil || !s.maintenanceMu.TryLock() {
		return fail()
	}
	defer s.maintenanceMu.Unlock()
	if s.refreshPlan != nil && s.refreshPlan.view.Status == "running" {
		return fail()
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	provider, err := s.integrations.AgentStartDiagnostics()
	if err != nil {
		return fail()
	}
	before, err := s.captureDiagnosticAgentScope(ctx, q, id)
	if err != nil || !s.diagnosticAgentStartInputsLive(ctx, before.cleanup.Revision, time.Time{}) {
		return fail()
	}
	p := &diagnosticAgentStartPlan{request: cleanupBindingRequest(q), scope: before}
	// No replaceable apply-time execution callback. This guard checks exact daemon scope
	// and publication AFTER approval and native revalidation, before effects. It
	// may run only synchronously inside this adapter's serialized consumed apply.
	guard := func(c context.Context, execute func() error) error {
		if !p.active.Load() || !p.entered.CompareAndSwap(false, true) {
			return diagnosticAgentStartUnavailable()
		}
		current, err := s.captureDiagnosticAgentScope(c, q, id)
		if err != nil || current != before || !s.diagnosticAgentStartInputsLive(c, before.cleanup.Revision, p.expires) || !p.active.Load() {
			return diagnosticAgentStartUnavailable()
		}
		p.operation = s.store.BeginOperation("agent-start", before.cleanup.TaskID, before.workspace.ID)
		p.dispatched.Store(true)
		return execute()
	}
	native, err := provider.PrepareDiagnosticAgentStart(ctx, id, before.workspace, guard)
	if err != nil || native == nil {
		return fail()
	}
	p.native = native
	preview, expires, nativeBytes := native.Preview(), native.ExpiresAt(), native.RetainedBytes()
	p.expires = expires
	if preview.ID != id || !preview.Runner.ValidFor(id, before.workspace) || !preview.Setup.ValidFor(before.workspace) || !preview.Sandbox.ValidFor(before.workspace) || !preview.Readiness.ValidFor(before.workspace) || !preview.Note.ValidFor(before.workspace) || !preview.SharedDirectory.ValidFor(before.workspace) || !preview.Registry.ValidFor(before.workspace) || !preview.Worktrees.ValidFor(before.workspace) || !preview.Mounts.ValidFor(before.workspace) || !preview.DesiredPorts.ValidFor(before.workspace) || nativeBytes < 1 || nativeBytes < preview.Runner.RetainedBytes()+preview.Setup.RetainedBytes()+preview.Readiness.RetainedBytes()+preview.Note.RetainedBytes()+preview.SharedDirectory.RetainedBytes()+preview.Registry.RetainedBytes()+preview.Worktrees.RetainedBytes()+preview.Mounts.RetainedBytes()+preview.DesiredPorts.RetainedBytes() || nativeBytes > maxCleanupPlanBytes || expires.IsZero() || expires.After(time.Now().Add(30*time.Second)) {
		return fail()
	}
	after, err := s.captureDiagnosticAgentScope(ctx, q, id)
	if err != nil || after != before || !s.diagnosticAgentStartInputsLive(ctx, before.cleanup.Revision, expires) {
		return fail()
	}
	// Scope/request strings also live in the retained closure. Count their full
	// serialized values with ample allocation/closure overhead, not just the
	// tiny public facts or the private plan's deliberately empty JSON object.
	private, err := json.Marshal(struct {
		Request   protocol.DiagnosticMaintenanceRequest
		Scope     diagnostics.ManualCleanupScope
		Workspace protocol.AgentWorkspaceBinding
	}{p.request, before.cleanup, before.workspace})
	if err != nil || len(private) > (maxCleanupPlanBytes-64*1024-nativeBytes)/4 {
		return fail()
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return fail()
	}
	p.view = diagnosticAgentStartView{scope: q.Scope, agent: id, record: before.cleanup.RecordID, taskID: before.cleanup.TaskID, feedback: before.cleanup.FeedbackID, workspace: before.workspace.ID, revision: before.cleanup.Revision, desired: preview.Desired, planID: hex.EncodeToString(token[:]), expiresAt: expires.UTC().Format(time.RFC3339Nano), mode: "preview", problem: "none", outcome: "native_exact_start_plan_not_consent"}
	p.view.setup, p.view.sandbox, p.view.readiness, p.view.note, p.view.worktrees, p.view.mounts, p.view.desiredPorts = preview.Setup, preview.Sandbox, preview.Readiness, preview.Note, preview.Worktrees, preview.Mounts, preview.DesiredPorts
	p.view.sharedDirectory = preview.SharedDirectory
	p.view.registry = preview.Registry
	p.view.runner = preview.Runner
	err = s.retainCleanupPlan(ctx, p.view.taskID, p.view.revision, func(now time.Time) (nativeCleanupPlan, error) {
		if !now.Before(expires) {
			return nativeCleanupPlan{}, diagnosticAgentStartUnavailable()
		}
		return nativeCleanupPlan{id: p.view.planID, revision: p.view.revision, expires: expires, agentStart: p}, nil
	})
	if err != nil {
		return fail()
	}
	return p.view, nil
}

// Apply consumes before validation and fresh approval. Approval is a synchronous
// trusted in-process hook, not client input or a retained execution callback. The
// caller must actually obtain fresh exact-target consent; returning a plan ID or
// reusing preview is never consent. It sees a by-value immutable disclosure only.
// Approval cannot replace the original native guard, extend expiry or authorize
// retries. The guard rechecks scope/publication AFTER approval and native reads.
func (s *Server) applyDiagnosticAgentStart(ctx context.Context, q protocol.DiagnosticMaintenanceRequest, id string, approve func(context.Context, diagnosticAgentStartView) error) (view diagnosticAgentStartView, result error) {
	fail := func() (diagnosticAgentStartView, error) {
		return diagnosticAgentStartView{}, diagnosticAgentStartUnavailable()
	}
	if !hexPlanID(q.PlanID) || !s.maintenanceMu.TryLock() {
		return fail()
	}
	defer s.maintenanceMu.Unlock()
	var retained nativeCleanupPlan
	s.cleanupPlanMu.Lock()
	for taskID, p := range s.cleanupPlans {
		if p.id == q.PlanID {
			delete(s.cleanupPlans, taskID)
			retained = p
			break
		}
	}
	s.cleanupPlanMu.Unlock()
	p := retained.agentStart
	if p == nil || !validDiagnosticAgentStartRequest(q, id) || q.Mode != "apply" || p.request != cleanupBindingRequest(q) || p.view.agent != id || approve == nil || s.markResourcesPending == nil || !s.diagnosticAgentStartInputsLive(ctx, retained.revision, retained.expires) || (s.refreshPlan != nil && s.refreshPlan.view.Status == "running") {
		return fail()
	}
	// Bound approval and execution together by the original expiry and caller,
	// never a new 30-second authorization window. Native execution can only shorten.
	deadline := time.Now().Add(15 * time.Second)
	if p.expires.Before(deadline) {
		deadline = p.expires
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	current, err := s.captureDiagnosticAgentScope(ctx, q, id)
	if err != nil || current != p.scope || !s.diagnosticAgentStartInputsLive(ctx, retained.revision, p.expires) {
		return fail()
	}
	if approve(ctx, p.view) != nil || !s.diagnosticAgentStartInputsLive(ctx, retained.revision, p.expires) {
		return fail()
	}
	p.active.Store(true)
	started, returned := time.Now(), false
	result = diagnosticAgentStartUnavailable()
	// Even a native panic may follow accepted intent/resource/runner effects.
	// Close admission, invalidate publication and finish failure evidence on unwind;
	// do not suppress the panic or pretend it was a normal handler return.
	defer func() {
		p.active.Store(false)
		if !p.dispatched.Load() {
			view, result = fail()
			return
		}
		view = p.view
		view.mode, view.dispatched, view.operationID = "apply", true, p.operation
		view.problem, view.outcome = "native_error", "unverified_may_be_partial"
		status := "failed"
		// Finish failed evidence even if publication/observation itself panics.
		defer func() {
			s.store.FinishOperation(view.operationID, protocol.ManagedOperation{Status: status, TaskID: view.taskID, WorkspaceID: view.workspace})
		}()
		s.markResourcesPending()
		if returned {
			if result == nil {
				view.problem, view.outcome = "none", "native_handler_returned_unverified"
			}
			if agentObservationInputsLive(ctx, p.expires) {
				view.observation = projectAgentStartObservation(p.native.Observation(), started, p.expires)
			}
		}
		if !agentObservationInputsLive(ctx, p.expires) {
			view.problem = "cancelled_or_timed_out"
			view.outcome = "unverified_may_be_partial"
			view.observation = integration.AgentStartObservation{}
		}
		if view.problem == "none" {
			status = "succeeded"
		}
		result = nil // Dispatch evidence and finite observation, not resource success.
	}()
	result = p.native.Execute(ctx)
	returned = true
	return view, result
}

// Recheck absolute deadlines even when timer cancellation notification lags.
// The publication callback itself may cancel or advance the task revision.
func (s *Server) diagnosticAgentStartInputsLive(ctx context.Context, revision int64, expires time.Time) bool {
	if !s.diagnosticRecreationInputsLive(ctx, revision, expires) {
		return false
	}
	deadline, ok := ctx.Deadline()
	return !ok || time.Now().Before(deadline)
}

// Only finite native facts observed in THIS execution survive projection. Unknown
// enum/private strings or stale/future time invalidate all evidence, never trigger
// another read or rewrite handler status. No loaded-definition/startup/work,
// attribution, OS peer/PID-incarnation, resource absence or safe retry is claimed.
func projectAgentStartObservation(o integration.AgentStartObservation, started, expires time.Time) integration.AgentStartObservation {
	if o.ObservedAt.IsZero() || o.ObservedAt.Before(started) || o.ObservedAt.After(expires) || o.ObservedAt.After(time.Now()) || o.ObservedAt.Year() < 1 || o.ObservedAt.Year() > 9999 {
		return integration.AgentStartObservation{}
	}
	switch o.Registration {
	case integration.AgentStartRegistrationUnknown, integration.AgentStartRegistrationDesired, integration.AgentStartRegistrationOriginal:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.Runner {
	case integration.AgentStartRunnerUnknown, integration.AgentStartRunnerPresent, integration.AgentStartRunnerAbsent:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.RunnerLog {
	case integration.AgentStartRunnerLogUnknown, integration.AgentStartRunnerLogOriginal, integration.AgentStartRunnerLogCreated, integration.AgentStartRunnerLogAbsent:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.SharedDirectory {
	case integration.AgentStartSharedDirectoryUnknown, integration.AgentStartSharedDirectoryPresent:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.Registry {
	case integration.AgentStartRegistryUnknown, integration.AgentStartRegistryFinalPresent:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.ListenerDirectory {
	case integration.AgentStartListenerDirectoryUnknown, integration.AgentStartListenerDirectoryPresent:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.NoteLink {
	case integration.AgentStartNoteLinkUnknown, integration.AgentStartNoteLinkPresent:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.SandboxRuntime {
	case integration.AgentStartSandboxRuntimeUnknown, integration.AgentStartSandboxRuntimeOriginalRunning:
	default:
		return integration.AgentStartObservation{}
	}
	switch o.WorktreeDirectories {
	case integration.AgentStartWorktreeDirectoriesUnknown, integration.AgentStartWorktreeDirectoriesPresent:
	default:
		return integration.AgentStartObservation{}
	}
	return o
}
