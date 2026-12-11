package workspace

import (
	"context"
	"time"

	"radar/internal/integration"
	sbxclient "radar/internal/integration/sbx/client"
)

// Reuse the native complete, identity-bound listing, not a name-only probe or
// native handler return. This observer never starts, resumes or repairs a VM.
func (p agentWorkspaceStartPlan) ObserveSandboxRuntime(ctx context.Context) integration.AgentStartSandboxRuntimeEvidence {
	unknown := integration.AgentStartSandboxRuntimeEvidence{}
	if p.capture == nil {
		return unknown
	}
	c := p.capture
	if !c.mu.TryLock() {
		return unknown
	}
	ready := c.consumed && c.registryObservationReady
	c.mu.Unlock()
	if !ready || c.runner == nil || c.binding.Mode != "sbx" || !c.sandbox.ValidFor(c.binding) || workspaceStartExpired(ctx) || !time.Now().Before(c.expires) {
		return unknown
	}
	original := c.native.plan.startupSandbox
	if !original.Present || c.native.plan.startupSandboxEffect != c.sandbox.Effect {
		return unknown
	}
	switch c.sandbox.Effect {
	case integration.AgentStartSandboxRetain:
		if original.Status != "running" {
			return unknown
		}
	case integration.AgentStartSandboxResume:
		if original.Status != "stopped" {
			return unknown
		}
	default:
		return unknown
	}
	// Validate the bounded original identity before provider I/O; no later name
	// holder or replacement lifetime may become the observation's baseline.
	expected := integration.NewAgentStartSandboxRuntimeEvidence(c.binding.Sandbox, original.ID, "running")
	if !expected.SameFor(c.binding.Sandbox, expected) {
		return unknown
	}
	deadline := time.Now().Add(2 * time.Second)
	if c.expires.Before(deadline) {
		deadline = c.expires
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	actual, err := sbxclient.New(c.runner).FindRuntimeIdentity(ctx, c.binding.Sandbox, original.ID)
	if err != nil || actual == nil || workspaceStartExpired(ctx) || !time.Now().Before(c.expires) {
		return unknown
	}
	observed := integration.NewAgentStartSandboxRuntimeEvidence(actual.Name, actual.ID, actual.Status)
	if !expected.SameFor(c.binding.Sandbox, observed) {
		return unknown
	}
	return observed
}
