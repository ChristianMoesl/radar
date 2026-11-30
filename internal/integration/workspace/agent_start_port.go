package workspace

import "radar/internal/integration"

// Original full desired native policy, not display changes, PlanID or a later
// provider/configuration read. Even empty sandbox policy is explicit evidence.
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
	return integration.NewAgentStartPortPreview(ports)
}
