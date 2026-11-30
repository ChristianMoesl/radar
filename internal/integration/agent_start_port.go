package integration

import (
	"errors"
	"strings"

	"radar/internal/protocol"
)

// AgentStartPort is an original desired IPv4 TCP localhost binding. It describes
// the native desired policy (127.0.0.1/tcp4), not observed exposure or all mutations.
type AgentStartPort struct{ HostPort, SandboxPort int }

// AgentStartPortPreview contains immutable data only, never a provider, callback
// or executor. Indexed desired bindings and original ordered changes cannot
// mutate copied slices/string backing. JSON remains {}.
// Equality identifies a snapshot, not authority or content equivalence. A zero
// value is valid only for known local no-sandbox; sandbox empty must be explicit.
type AgentStartPortPreview struct{ data *agentStartPortData }
type agentStartPortData struct {
	ports   []AgentStartPort
	changes []AgentStartPortChange
	bytes   int
}

// AgentStartPortChange is one original ordered native port command selector.
// Publish is IPv4 TCP localhost only. Unpublish targets ALL address bindings of
// this host/sandbox/protocol selector, not a single observed address. These are
// prospective commands, not completed effects or proof of consent.
type AgentStartPortChange struct {
	Publish               bool
	HostPort, SandboxPort int
	Protocol              string
}

// NewAgentStartPortPreview preserves the original native normalized order;
// invalid, conflicting or unsorted evidence is refused, not silently repaired.
// Limits belong to private admission, not ordinary native or persisted formats.
func NewAgentStartPortPreview(ports []AgentStartPort, changes []AgentStartPortChange) (AgentStartPortPreview, error) {
	fail := func() (AgentStartPortPreview, error) {
		return AgentStartPortPreview{}, errors.New("exact original startup port disclosure unavailable")
	}
	if len(ports) > 4096 || len(changes) > 4096 {
		return fail()
	}
	desired := map[AgentStartPort]bool{}
	for i, p := range ports {
		if p.HostPort < 1 || p.HostPort > 65535 || p.SandboxPort < 1 || p.SandboxPort > 65535 || i > 0 && ports[i-1].HostPort >= p.HostPort {
			return fail()
		}
		desired[p] = true
	}
	size := 64 * len(ports)
	seen := map[AgentStartPortChange]bool{}
	copied := make([]AgentStartPortChange, len(changes))
	publishing := false
	for i, c := range changes {
		if c.HostPort < 1 || c.HostPort > 65535 || c.SandboxPort < 1 || c.SandboxPort > 65535 || len(c.Protocol) > 4 || seen[c] {
			return fail()
		}
		switch c.Protocol {
		case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		default:
			return fail()
		}
		if c.Publish {
			if c.Protocol != "tcp4" || !desired[AgentStartPort{HostPort: c.HostPort, SandboxPort: c.SandboxPort}] {
				return fail()
			}
			publishing = true
		} else if publishing {
			return fail()
		}
		seen[c] = true
		size += 128 + len(c.Protocol)
		if size > 1024*1024 {
			return fail()
		}
		c.Protocol = strings.Clone(c.Protocol)
		copied[i] = c
	}
	return AgentStartPortPreview{data: &agentStartPortData{ports: append([]AgentStartPort(nil), ports...), changes: copied, bytes: 1024 + 4*size}}, nil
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
	return p.data.bytes
}
func (p AgentStartPortPreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	if binding.Mode == "local" {
		return binding.Sandbox == "" && p.Count() == 0 && p.ChangeCount() == 0
	}
	return binding.Mode == "sbx" && agentStartSandboxName.MatchString(binding.Sandbox) && p.data != nil
}

func (p AgentStartPortPreview) ChangeCount() int {
	if p.data == nil {
		return 0
	}
	return len(p.data.changes)
}
func (p AgentStartPortPreview) Change(index int) (AgentStartPortChange, bool) {
	if index < 0 || index >= p.ChangeCount() {
		return AgentStartPortChange{}, false
	}
	return p.data.changes[index], true
}
