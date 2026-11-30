package workspace

import (
	"context"
	"net/netip"
	"reflect"
	"sort"
	"strings"
)

// Original observed binding rows, not logical pairs or generic add/remove/
// replace changes. These private facts are compared/budgeted with the full
// retained native plan; ordinary native reconciliation is unchanged.
type workspaceStartPortEvidence struct {
	Known    bool
	Bindings []sandboxPortBinding
}

func normalizedWorkspaceStartPorts(bindings []sandboxPortBinding) ([]sandboxPortBinding, bool) {
	if len(bindings) > 4096 {
		return nil, false
	}
	var result []sandboxPortBinding
	for _, b := range bindings {
		if b.Port.HostPort < 1 || b.Port.HostPort > 65535 || b.Port.SandboxPort < 1 || b.Port.SandboxPort > 65535 || len(b.HostIP) > 64 {
			return nil, false
		}
		ip, err := netip.ParseAddr(b.HostIP)
		if err != nil || ip.Zone() != "" {
			return nil, false
		}
		switch b.Protocol {
		case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		default:
			return nil, false
		}
		result = append(result, sandboxPortBinding{Port: b.Port, HostIP: strings.Clone(b.HostIP), Protocol: strings.Clone(b.Protocol)})
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Port.HostPort != b.Port.HostPort {
			return a.Port.HostPort < b.Port.HostPort
		}
		if a.Port.SandboxPort != b.Port.SandboxPort {
			return a.Port.SandboxPort < b.Port.SandboxPort
		}
		if a.HostIP != b.HostIP {
			return a.HostIP < b.HostIP
		}
		return a.Protocol < b.Protocol
	})
	for i := 1; i < len(result); i++ {
		if result[i-1] == result[i] {
			return nil, false
		}
	}
	// Reuse the native logical-pair validation too: dual-stack rows may share
	// one pair, but conflicting sandbox targets for a host port are unavailable.
	if _, err := logicalSandboxPorts(result); err != nil {
		return nil, false
	}
	return result, true
}
func captureWorkspaceStartPorts(o sandboxObservation) workspaceStartPortEvidence {
	if !o.portBindingsKnown {
		return workspaceStartPortEvidence{}
	}
	bindings, ok := normalizedWorkspaceStartPorts(o.portBindings)
	return workspaceStartPortEvidence{Known: ok, Bindings: bindings}
}

// Qualify the ORIGINAL full binding observation after metadata reads and under
// native bundle admission before effects. Reordering is irrelevant; changed
// addresses/protocols, multiplicity, missing or unsafe evidence refuse rather
// than adopting a fresh exposure. Lifetime checks bracket the name-based read.
// This is point-in-time admission, never an atomic reservation or outcome proof.
func workspaceStartPortsCurrent(ctx context.Context, runner Runner, plan ReconcileWorkspacePlan) bool {
	expected := plan.startupPorts
	if workspaceStartExpired(ctx) || !expected.Known {
		return false
	}
	original, ok := normalizedWorkspaceStartPorts(expected.Bindings)
	if !ok || !reflect.DeepEqual(original, expected.Bindings) {
		return false
	}
	if plan.group.Sandbox == nil {
		return len(original) == 0 && workspaceStartSandboxCurrent(ctx, runner, plan)
	}
	if !workspaceStartSandboxCurrent(ctx, runner, plan) {
		return false
	}
	if !plan.startupSandbox.Present {
		return len(original) == 0 && !workspaceStartExpired(ctx)
	}
	bindings, err := listSandboxPortBindings(ctx, runner, plan.group.Sandbox.Name)
	if err != nil || workspaceStartExpired(ctx) {
		return false
	}
	actual, ok := normalizedWorkspaceStartPorts(bindings)
	return ok && reflect.DeepEqual(original, actual) && workspaceStartSandboxCurrent(ctx, runner, plan) && !workspaceStartExpired(ctx)
}
