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
	ID           string
	Desired      bool
	Setup        AgentStartSetupPreview
	Sandbox      AgentStartSandboxPreview
	Mounts       AgentStartMountPreview
	DesiredPorts AgentStartPortPreview
}

// AgentStartSetupPreview is a finite prospective effect of the ORIGINAL retained
// workspace plan, not complete workspace disclosure, command content/attestation,
// consent or evidence that any command ran. Members counts only members with at
// least one effective unscheduled command. Inspection must perform no I/O.
// The explicit none state distinguishes known no setup from missing evidence.
type AgentStartSetupPreview struct {
	Members, Commands int
	Location          AgentStartSetupLocation
}

type AgentStartSetupLocation string

const (
	AgentStartSetupNone    AgentStartSetupLocation = "none"
	AgentStartSetupHost    AgentStartSetupLocation = "host"
	AgentStartSetupSandbox AgentStartSetupLocation = "sandbox"
)

// Valid refuses unknown/private strings, impossible counts and unbounded
// metadata. This is private admission, not a persisted or public schema limit.
func (p AgentStartSetupPreview) Valid() bool {
	if p.Location == AgentStartSetupNone {
		return p.Members == 0 && p.Commands == 0
	}
	return (p.Location == AgentStartSetupHost || p.Location == AgentStartSetupSandbox) &&
		p.Members > 0 && p.Commands >= p.Members && p.Commands <= 1024*1024
}

// AgentStartObservation is independently read post-attempt native evidence,
// not handler success, attribution, loaded-definition attestation or permission
// to retry. Empty enum values/zero time mean unknown/not observed. Desired binds
// the captured decoded definition with only Desired=true; unknown extensions are
// not definition fields. Original-preserved binds the original raw registration.
// Present means a matching native hello/snapshot, not completed startup/work or
// OS peer/PID-incarnation attestation. Absence requires no listener and no live
// recorded owner. Neither state proves resource/lease/workspace/sandbox outcomes.
// Original directories and observed leaves must remain stable across both reads
// and the live probe; this is not an atomic snapshot or a filesystem reservation.
type AgentStartObservation struct {
	ObservedAt   time.Time
	Registration AgentStartRegistrationState
	Runner       AgentStartRunnerState
}

type AgentStartRegistrationState string
type AgentStartRunnerState string

const (
	AgentStartRegistrationUnknown  AgentStartRegistrationState = ""
	AgentStartRegistrationDesired  AgentStartRegistrationState = "matching_desired_definition"
	AgentStartRegistrationOriginal AgentStartRegistrationState = "original_preserved"
	AgentStartRunnerUnknown        AgentStartRunnerState       = ""
	AgentStartRunnerPresent        AgentStartRunnerState       = "matching_listener_present"
	AgentStartRunnerAbsent         AgentStartRunnerState       = "no_listener_and_no_live_observed_owner"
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
