package workspace

import "radar/internal/integration"

// Original desired policy and ordered native port command selectors, not public
// display changes, PlanID or a later provider/configuration read. Both use the
// existing executor's shared pure planning rules. Empty policy is explicit.
func workspaceStartPortPreview(plan ReconcileWorkspacePlan) (integration.AgentStartPortPreview, error) {
	if plan.group.Sandbox == nil {
		return integration.AgentStartPortPreview{}, nil
	}
	if len(plan.group.Sandbox.Ports) > 4096 {
		return integration.AgentStartPortPreview{}, agentWorkspaceStartUnavailable()
	}
	ports := make([]integration.AgentStartPort, len(plan.group.Sandbox.Ports))
	for i, p := range plan.group.Sandbox.Ports {
		ports[i] = integration.AgentStartPort{HostPort: p.HostPort, SandboxPort: p.SandboxPort}
	}
	if !plan.startupPorts.Known {
		return integration.AgentStartPortPreview{}, agentWorkspaceStartUnavailable()
	}
	var original []sandboxPortBinding
	switch plan.startupSandboxEffect {
	case integration.AgentStartSandboxRetain, integration.AgentStartSandboxResume:
		original = plan.startupPorts.Bindings
	case integration.AgentStartSandboxCreate, integration.AgentStartSandboxRecreate:
		// Runtime creation/recreation drops old bindings; its interruption is
		// disclosed separately by the original SandboxPreview effect.
	default:
		return integration.AgentStartPortPreview{}, agentWorkspaceStartUnavailable()
	}
	updates, err := plannedSandboxPortUpdates(original, plan.group.Sandbox.Ports)
	if err != nil {
		return integration.AgentStartPortPreview{}, agentWorkspaceStartUnavailable()
	}
	changes := make([]integration.AgentStartPortChange, len(updates))
	for i, u := range updates {
		changes[i] = integration.AgentStartPortChange{Publish: u.publish, HostPort: u.port.HostPort, SandboxPort: u.port.SandboxPort, Protocol: u.protocol}
	}
	return integration.NewAgentStartPortPreview(ports, changes)
}
