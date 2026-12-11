package integration

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// AgentStartSandboxRuntimeEvidence is transient private evidence of a running
// original lifetime, not creation attribution, ownership, mounts or readiness.
// Zero is unknown and JSON is {}. The provider must independently bind these
// observed values to its original retain/resume policy under the caller deadline.
type AgentStartSandboxRuntimeEvidence struct{ name, id string }

func NewAgentStartSandboxRuntimeEvidence(name, id, status string) AgentStartSandboxRuntimeEvidence {
	if !agentStartSandboxName.MatchString(name) || status != "running" || len(id) > 4096 || strings.TrimSpace(id) == "" || !utf8.ValidString(id) || strings.IndexFunc(id, unicode.IsControl) >= 0 {
		return AgentStartSandboxRuntimeEvidence{}
	}
	return AgentStartSandboxRuntimeEvidence{name: strings.Clone(name), id: strings.Clone(id)}
}

// SameFor compares two independently acquired reads for the original target.
// Unknown never matches; this is not a reservation or continuously fresh proof.
func (a AgentStartSandboxRuntimeEvidence) SameFor(name string, b AgentStartSandboxRuntimeEvidence) bool {
	return a.name != "" && a.id != "" && a.name == name && a == b
}
