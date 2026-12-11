package integration

import (
	"context"
	"fmt"
	"time"

	"radar/internal/protocol"
)

// AgentStartGuard is trusted in-process admission, never a client payload.
// Capture retains the original guard without invoking it. Apply must bind fresh
// exact scope/publication/consent and synchronously execute once while held over
// the entire native preparation/startup path. Do not re-enter the agent manager.
// Errors, cancellation and unknown outcomes never authorize replay or rollback.
type AgentStartGuard func(context.Context, func() error) error

// AgentStartPreview contains immutable original registration facts, not consent,
// a transport contract, readiness or resource/work outcomes. Capture only admits
// an existing stopped registration with its original full native workspace plan.
type AgentStartPreview struct {
	ID              string
	Desired         bool
	Runner          AgentStartRunnerPreview
	Setup           AgentStartSetupPreview
	Sandbox         AgentStartSandboxPreview
	Readiness       AgentStartReadinessPreview
	Note            AgentStartNotePreview
	Registry        AgentStartRegistryPreview
	SharedDirectory AgentStartSharedDirectoryPreview
	Worktrees       AgentStartWorktreePreview
	Mounts          AgentStartMountPreview
	DesiredPorts    AgentStartPortPreview
}

// AgentStartObservation is independently read post-attempt native evidence,
// not handler success, attribution, loaded-definition attestation or permission
// to retry. Empty enum values/zero time mean unknown/not observed. Desired binds
// the captured decoded definition with only Desired=true; unknown extensions are
// not definition fields. Original-preserved binds the original raw registration.
// Present means a matching native hello/snapshot, not completed startup/work or
// OS peer/PID-incarnation attestation. Absence requires no listener and no live
// recorded owner. Neither state proves resource/lease/workspace/sandbox outcomes.
// RunnerLog independently describes only the original/accepted regular target
// or preserved original absence, never contents, append success or byte ownership.
// Unsafe/unavailable/log-only drift leaves that field unknown independently.
// SharedDirectory independently describes a stable observed pair of private
// parent/child directories at the captured ensure-private target. It does not
// attribute creation or prove ownership, contents or mount access. Missing/none
// policy or unsafe metadata remains unknown, independently of other facts.
// Registry is independently observed equality to the original planned final normalized
// workspace registry record, not write attribution, completed checkpoints,
// setup execution or actual worktree/sandbox/note/port outcomes. Unsafe, missing,
// non-final or drifting registry evidence remains unknown independently. Its
// decoded native fields are compared; unknown extensions are not attested.
// ListenerDirectory describes stable no-follow metadata for the declared socket's
// immediate parent directory and its parent. It is not creation attribution,
// private permissions, listener readiness, ancestor identity or future stability.
// Unavailable or drifting directory evidence leaves only this fact unknown.
// NoteLink describes only the original declared link to a regular target, with
// stable immediate directories/link/file metadata. It does not read note contents
// or attest linking-key identity, title, authoring, ownership or sandbox access.
// WorktreeDirectories independently describes a real anchor and every original
// EnsureWorktree destination directory. It does not attest Git registration,
// branches, repository identity, copied files, setup, ownership or sandbox access.
// Known empty, unsafe or drifting metadata remains unknown, never absence.
// SandboxRuntime describes the same original retain/resume lifetime observed
// running through two independent complete native listings. It is not creation,
// resume attribution, ownership, mounts, ports, readiness or completed work.
// Create/recreate and unavailable/replaced lifetimes remain unknown.
// Original directories and observed leaves must remain stable across both reads
// and the live probe; this is not an atomic snapshot or a filesystem reservation.
type AgentStartObservation struct {
	ObservedAt          time.Time
	Registration        AgentStartRegistrationState
	Runner              AgentStartRunnerState
	RunnerLog           AgentStartRunnerLogState
	SharedDirectory     AgentStartSharedDirectoryState
	Registry            AgentStartRegistryState
	ListenerDirectory   AgentStartListenerDirectoryState
	NoteLink            AgentStartNoteLinkState
	WorktreeDirectories AgentStartWorktreeDirectoriesState
	SandboxRuntime      AgentStartSandboxRuntimeState
}

type AgentStartRegistrationState string
type AgentStartRunnerState string
type AgentStartRunnerLogState string
type AgentStartSharedDirectoryState string
type AgentStartRegistryState string
type AgentStartListenerDirectoryState string
type AgentStartNoteLinkState string
type AgentStartWorktreeDirectoriesState string
type AgentStartSandboxRuntimeState string

const (
	AgentStartSandboxRuntimeUnknown         AgentStartSandboxRuntimeState      = ""
	AgentStartSandboxRuntimeOriginalRunning AgentStartSandboxRuntimeState      = "original_sandbox_lifetime_running"
	AgentStartWorktreeDirectoriesUnknown    AgentStartWorktreeDirectoriesState = ""
	AgentStartWorktreeDirectoriesPresent    AgentStartWorktreeDirectoriesState = "planned_worktree_directories_present"

	AgentStartNoteLinkUnknown AgentStartNoteLinkState = ""
	AgentStartNoteLinkPresent AgentStartNoteLinkState = "planned_note_link_and_regular_target_present"

	AgentStartRegistrationUnknown      AgentStartRegistrationState      = ""
	AgentStartRegistrationDesired      AgentStartRegistrationState      = "matching_desired_definition"
	AgentStartRegistrationOriginal     AgentStartRegistrationState      = "original_preserved"
	AgentStartRunnerUnknown            AgentStartRunnerState            = ""
	AgentStartRunnerPresent            AgentStartRunnerState            = "matching_listener_present"
	AgentStartRunnerAbsent             AgentStartRunnerState            = "no_listener_and_no_live_observed_owner"
	AgentStartRunnerLogUnknown         AgentStartRunnerLogState         = ""
	AgentStartRunnerLogOriginal        AgentStartRunnerLogState         = "original_regular_log_retained"
	AgentStartRunnerLogCreated         AgentStartRunnerLogState         = "accepted_created_log_present"
	AgentStartRunnerLogAbsent          AgentStartRunnerLogState         = "original_log_absence_preserved"
	AgentStartSharedDirectoryUnknown   AgentStartSharedDirectoryState   = ""
	AgentStartSharedDirectoryPresent   AgentStartSharedDirectoryState   = "private_directory_pair_present"
	AgentStartRegistryUnknown          AgentStartRegistryState          = ""
	AgentStartRegistryFinalPresent     AgentStartRegistryState          = "planned_final_registry_record_present"
	AgentStartListenerDirectoryUnknown AgentStartListenerDirectoryState = ""
	AgentStartListenerDirectoryPresent AgentStartListenerDirectoryState = "listener_directory_present"
)

// AgentStartPlan retains one bounded native capture and its ORIGINAL guard.
// Copies share one-use admission. Never serialize or accept it from clients;
// typed callers must budget and retain it in their existing plan machinery.
type AgentStartPlan interface {
	Preview() AgentStartPreview
	ExpiresAt() time.Time // Original native monotonic deadline, never renewed.
	// Conservative native-only budget; callers also budget their guard graph.
	RetainedBytes() int
	Execute(context.Context) error
	// Immutable shared result after the first attempted execution finishes.
	// Inspection performs no I/O and never restores admission. Cancellation or
	// expiry withholds evidence; executor errors and observations are separate.
	Observation() AgentStartObservation
}

// AgentStartDiagnostics selects an explicit native adapter, not generic control.
// Capture is effect-free. Execute reuses original full workspace preparation and
// startup continuation. No initial add, explicit binding, restart or fallback.
// This private capability does not enable daemon/client/CLI/Pi start controls.
type AgentStartDiagnostics interface {
	Integration
	PrepareDiagnosticAgentStart(context.Context, string, protocol.AgentWorkspaceBinding, AgentStartGuard) (AgentStartPlan, error)
}

func (r Registry) AgentStartDiagnostics() (AgentStartDiagnostics, error) {
	var selected AgentStartDiagnostics
	count := 0
	for _, candidate := range r.integrations {
		if provider, ok := candidate.(AgentStartDiagnostics); ok {
			selected = provider
			count++
		}
	}
	if count != 1 {
		return nil, fmt.Errorf("exact native agent-start provider unavailable")
	}
	return selected, nil
}
