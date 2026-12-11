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
	SetupPreview() AgentStartSetupPreview                     // Immutable original facts; no I/O.
	SandboxPreview() AgentStartSandboxPreview                 // Original target/effect; no I/O.
	ReadinessPreview() AgentStartReadinessPreview             // Original optional sandbox argv/directory/timeout; no I/O.
	NotePreview() AgentStartNotePreview                       // Original canonical-note target/identity and retain/attach/create policy; no I/O.
	RegistryPreview() AgentStartRegistryPreview               // Original complete native target records and ordered persistence checkpoints; no I/O.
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

// AgentWorkspaceStartRegistryObserver performs one bounded, lock-free,
// no-follow read of the concrete workspace registry record for startup
// observation without exposing concrete workspace packages to core.
type AgentWorkspaceStartRegistryObserver interface {
	ObserveAgentStartRegistryRecord(ctx context.Context, registryPath, workspaceID, workspacePath string) (string, error)
}
