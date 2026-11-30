package workspace

import "radar/internal/integration"

// Project the original private planning observation, not changes, display text,
// public PlanID or a later read at the reusable name. Full native retained-plan
// comparison and original lifetime admission remain authority.
func workspaceStartSandboxPreview(plan ReconcileWorkspacePlan) integration.AgentStartSandboxPreview {
	preview := integration.AgentStartSandboxPreview{Effect: plan.startupSandboxEffect}
	if plan.group.Sandbox != nil {
		preview.Name = plan.group.Sandbox.Name
	}
	return preview
}
