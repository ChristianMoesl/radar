package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"radar/internal/protocol"
	"time"
)

type WorkspaceExecutor interface {
	AgentWorkspace(context.Context, string) (protocol.AgentWorkspaceBinding, error)
	ExecuteWorkspace(context.Context, string, string, []string, *protocol.AgentWorkspaceBinding) (string, error)
}

func (r Registry) WorkspaceExecutor() (WorkspaceExecutor, error) {
	for _, candidate := range r.integrations {
		if provider, ok := candidate.(WorkspaceExecutor); ok {
			return provider, nil
		}
	}
	return nil, fmt.Errorf("workspace execution is unavailable")
}

// Agent workspace provisioning uses the ordinary workspace planner without an
// interactive session. Expected pins recovery to its original registration.
type AgentWorkspaceRequest struct {
	ID       string
	DataDir  string
	Path     string
	Preview  bool
	PlanID   string
	Note     json.RawMessage
	Expected *protocol.AgentWorkspaceBinding
	// Complete runs synchronously once after successful preparation of the
	// expected binding, never on preview or initial add. Managed workspaces keep
	// native admission through this trusted in-process continuation. Explicit
	// bindings remain validation-only. This is not a transport field or consent.
	Complete func(context.Context, protocol.AgentWorkspaceBinding) error `json:"-"`
}

type AgentWorkspaceManager interface {
	AgentWorkspace(context.Context, string) (protocol.AgentWorkspaceBinding, error)
	PrepareAgentWorkspace(context.Context, AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, WorkspaceReconcilePlan, error)
}

// AgentWorkspaceStartPlan is a private native workspace prerequisite, NOT agent
// startup authority, transport, consent or a verified resource outcome. It only
// supports an existing owned workspace and retains its full original native
// preparation plan/request. Copies share one-use admission and monotonic expiry.
// Consumers must retain this in their bounded plan state, budget their own
// closures, bind original agent/owner evidence and authorization, and wrap the
// entire Execute in fresh trusted caller admission. No client selector is added.
// The trusted completion must run synchronously inside native bundle admission.
type AgentWorkspaceStartPlan interface {
	Binding() protocol.AgentWorkspaceBinding
	SetupPreview() AgentStartSetupPreview         // Immutable original facts; no I/O.
	SandboxPreview() AgentStartSandboxPreview     // Original target/effect; no I/O.
	ReadinessPreview() AgentStartReadinessPreview // Original optional sandbox argv/directory/timeout; no I/O.
	NotePreview() AgentStartNotePreview           // Original canonical-note target/identity and retain/attach/create policy; no I/O.
	RegistryPreview() AgentStartRegistryPreview   // Original complete native target records and ordered persistence checkpoints; no I/O.
	// ObserveRegistry performs a bounded post-attempt read of the provider's
	// original planned final normalized target. Unattempted/busy/expired native
	// plans return unknown, never absence or retry authority. Consumed admission
	// alone is insufficient: the native effect sequence must have returned;
	// pre-effect refusals, in-flight execution, panic and cancelled attempts
	// cannot gain evidence by supplying a fresh observation context.
	// Callers compare two opaque snapshots across their existing listener probe;
	// no concrete registry schema/reader belongs in core lifecycle code.
	ObserveRegistry(context.Context) AgentStartRegistryEvidence
	// ObserveSandboxRuntime independently reads only an original retain/resume
	// lifetime after the same native-return acquisition gate. Creation/recreation,
	// pre-effect, in-flight, cancelled and expired attempts remain unknown.
	ObserveSandboxRuntime(context.Context) AgentStartSandboxRuntimeEvidence
	SharedDirectoryPreview() AgentStartSharedDirectoryPreview // Original recorded parent/child and native ensure-private permission policy; no I/O.
	WorktreePreview() AgentStartWorktreePreview               // Original ordered addition requests and branch/copy policy; no I/O.
	MountPreview() AgentStartMountPreview                     // Immutable original ordered targets/access; no I/O.
	PortPreview() AgentStartPortPreview                       // Original desired IPv4 localhost policy; no I/O.
	ExpiresAt() time.Time
	RetainedBytes() int
	Execute(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error)
}

// Separate from generic workspace dispatch; no fallback or public control.
type AgentWorkspaceStartPlanner interface {
	PrepareAgentWorkspaceStart(context.Context, AgentWorkspaceRequest) (AgentWorkspaceStartPlan, error)
}
