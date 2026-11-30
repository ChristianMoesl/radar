package workspace

import "radar/internal/integration"

// Project only the original recorded native target. Sandbox preparation always
// runs the native ensure-private policy, including when reusing a runtime. Do
// not infer creation/retention from display changes or new filesystem reads.
func workspaceStartSharedDirectoryPreview(plan ReconcileWorkspacePlan) integration.AgentStartSharedDirectoryPreview {
	path := ""
	if plan.group.Sandbox != nil {
		path = plan.group.Sandbox.SharedDirectory
	}
	p, err := integration.NewAgentStartSharedDirectoryPreview(plan.group.Path, path)
	if err != nil {
		return integration.AgentStartSharedDirectoryPreview{}
	}
	return p
}
