package integration

import (
	"radar/internal/protocol"
	"regexp"
)

// AgentStartSandboxPreview discloses the original exact reusable target name and
// prospective runtime effect. It is immutable data for private trusted approval,
// not runtime lifetime identity, complete mount/port/workspace disclosure, consent,
// a reservation or proof of an effect. Unknown is distinct from known no sandbox.
// Recreate interrupts the originally present runtime; create observed absence.
// Retain/resume keep its original lifetime with matching planned mounts.
// Inspection must not re-read state, execute or renew admission.
type AgentStartSandboxPreview struct {
	Name   string
	Effect AgentStartSandboxEffect
}
type AgentStartSandboxEffect string

const (
	AgentStartSandboxNone     AgentStartSandboxEffect = "none"
	AgentStartSandboxRetain   AgentStartSandboxEffect = "retain"
	AgentStartSandboxResume   AgentStartSandboxEffect = "resume"
	AgentStartSandboxCreate   AgentStartSandboxEffect = "create"
	AgentStartSandboxRecreate AgentStartSandboxEffect = "recreate"
)

var agentStartSandboxName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,255}$`)

// ValidFor refuses unknown effects and unsafe/different target names, including
// sandbox evidence for a local workspace. This is private admission, not a new
// public/persisted name limit or a validation change for ordinary native startup.
func (p AgentStartSandboxPreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	if binding.Mode == "local" {
		return binding.Sandbox == "" && p.Name == "" && p.Effect == AgentStartSandboxNone
	}
	if binding.Mode != "sbx" || p.Name != binding.Sandbox || !agentStartSandboxName.MatchString(p.Name) {
		return false
	}
	switch p.Effect {
	case AgentStartSandboxRetain, AgentStartSandboxResume, AgentStartSandboxCreate, AgentStartSandboxRecreate:
		return true
	}
	return false
}
