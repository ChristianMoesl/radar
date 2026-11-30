package integration

import (
	"errors"

	"radar/internal/protocol"
)

// AgentStartPort is an original desired IPv4 TCP localhost binding. It describes
// the native desired policy (127.0.0.1/tcp4), not observed exposure or all mutations.
type AgentStartPort struct{ HostPort, SandboxPort int }

// AgentStartPortPreview contains immutable data only, never a provider, callback
// or executor. Indexed values cannot mutate its copied slice. JSON remains {}.
// Equality identifies a snapshot, not authority or content equivalence. A zero
// value is valid only for known local no-sandbox; sandbox empty must be explicit.
type AgentStartPortPreview struct{ data *agentStartPortData }
type agentStartPortData struct{ ports []AgentStartPort }

// NewAgentStartPortPreview preserves the original native normalized order;
// invalid, conflicting or unsorted evidence is refused, not silently repaired.
// Limits belong to private admission, not ordinary native or persisted formats.
func NewAgentStartPortPreview(ports []AgentStartPort) (AgentStartPortPreview, error) {
	fail := func() (AgentStartPortPreview, error) {
		return AgentStartPortPreview{}, errors.New("exact original desired startup port disclosure unavailable")
	}
	if len(ports) > 4096 {
		return fail()
	}
	for i, p := range ports {
		if p.HostPort < 1 || p.HostPort > 65535 || p.SandboxPort < 1 || p.SandboxPort > 65535 || i > 0 && ports[i-1].HostPort >= p.HostPort {
			return fail()
		}
	}
	return AgentStartPortPreview{data: &agentStartPortData{ports: append([]AgentStartPort(nil), ports...)}}, nil
}
func (p AgentStartPortPreview) Count() int {
	if p.data == nil {
		return 0
	}
	return len(p.data.ports)
}
func (p AgentStartPortPreview) Port(index int) (AgentStartPort, bool) {
	if index < 0 || index >= p.Count() {
		return AgentStartPort{}, false
	}
	return p.data.ports[index], true
}
func (p AgentStartPortPreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return 1024 + 64*p.Count()
}
func (p AgentStartPortPreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	if binding.Mode == "local" {
		return binding.Sandbox == "" && p.Count() == 0
	}
	return binding.Mode == "sbx" && agentStartSandboxName.MatchString(binding.Sandbox) && p.data != nil
}
