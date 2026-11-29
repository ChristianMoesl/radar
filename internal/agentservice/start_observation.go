package agentservice

import (
	"context"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func (p StartPlan) Observation() integration.AgentStartObservation {
	if p.capture == nil {
		return integration.AgentStartObservation{}
	}
	p.capture.mu.Lock()
	defer p.capture.mu.Unlock()
	return p.capture.observation
}

// Called under manager serialization after entering the original native effect
// sequence, independently of its returned error. Reuse bounded no-follow native
// registration/owner/listener reads and the live native hello/snapshot, never
// cached snapshots, private checkpoints or a second executor. Original directory
// identities bind BOTH reads and observed leaves must stay stable across the
// probe. Parameters enable deterministic read-boundary tests, not plan hooks.
func (c *startCapture) observeStart(ctx context.Context,
	capture func(string) (stopFiles, Registration, error),
	probe func(context.Context, Registration) (protocol.AgentStatus, error),
) integration.AgentStartObservation {
	var observed integration.AgentStartObservation
	deadline := time.Now().Add(5 * time.Second)
	if c.expires.Before(deadline) {
		deadline = c.expires
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	live := func() bool { return removalContextError(ctx) == nil && time.Now().Before(c.expires) }
	if !live() {
		return observed
	}
	before, reg, err := capture(c.reg.ID)
	sameDirectories := func(files stopFiles) bool {
		return files.rootPath == c.files.rootPath && files.socketPath == c.files.socketPath &&
			sameStopFile(c.files.root, files.root) && sameStopFile(c.files.instance, files.instance)
	}
	if err != nil || !sameDirectories(before) || !live() {
		return observed
	}
	desired := c.reg
	desired.Desired = true
	if reg == desired {
		observed.Registration = integration.AgentStartRegistrationDesired
	} else if reg == c.reg && sameStopLeaf(c.files.registration, before.registration) {
		observed.Registration = integration.AgentStartRegistrationOriginal
	} else {
		// Never contact a peer on behalf of a changed/replacement definition.
		return observed
	}
	status, probeErr := probe(ctx, reg)
	if !live() {
		return integration.AgentStartObservation{}
	}
	alive, ownerErr := ownerAlive(reg)
	if probeErr == nil && status.Running {
		observed.Runner = integration.AgentStartRunnerPresent
	} else if probeErr == nil && !status.Running && ownerErr == nil && !alive {
		observed.Runner = integration.AgentStartRunnerAbsent
	}
	if !live() {
		return integration.AgentStartObservation{}
	}
	after, _, err := capture(c.reg.ID)
	if err != nil || !sameDirectories(after) || !before.same(after) || !live() {
		return integration.AgentStartObservation{}
	}
	observed.ObservedAt = time.Now().UTC()
	return observed
}
