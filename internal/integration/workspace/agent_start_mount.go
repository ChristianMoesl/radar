package workspace

import (
	"strings"

	"radar/internal/integration"
)

func workspaceStartMountPreview(plan ReconcileWorkspacePlan) (integration.AgentStartMountPreview, error) {
	if plan.group.Sandbox == nil {
		return integration.AgentStartMountPreview{}, nil
	}
	// Reuse the executor's primary-first ordering over the ORIGINAL full native
	// effective mount set. This includes normalized implicit/ancestor mounts, not
	// only explicit mount changes or newly read repository/global configuration.
	if len(plan.group.Sandbox.Mounts) > 4096 {
		return integration.AgentStartMountPreview{}, agentWorkspaceStartUnavailable()
	}
	ordered, err := sandboxPrimaryMounts(plan.group.Path, plan.group.Sandbox.Mounts)
	if err != nil {
		return integration.AgentStartMountPreview{}, agentWorkspaceStartUnavailable()
	}
	mounts := make([]integration.AgentStartMount, 0, len(ordered))
	for _, arg := range ordered {
		mounts = append(mounts, integration.AgentStartMount{Path: strings.TrimSuffix(arg, ":ro"), ReadOnly: strings.HasSuffix(arg, ":ro")})
	}
	return integration.NewAgentStartMountPreview(mounts)
}
