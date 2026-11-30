package workspace

import "radar/internal/integration"

// Original native sandbox policy only, not public changes or a later read. The
// native executor uses sbx exec --workdir Path Sandbox followed by exact argv.
// Its timeout is further shortened by the original startup/caller deadline.
func workspaceStartReadinessPreview(plan ReconcileWorkspacePlan) integration.AgentStartReadinessPreview {
	sandbox, path := "", ""
	var argv []string
	timeout := sandboxReadyTimeout
	if plan.group.Sandbox != nil {
		argv = plan.group.Sandbox.ReadyCommand
	}
	if len(argv) > 0 {
		sandbox, path = plan.group.Sandbox.Name, plan.group.Path
	} else {
		timeout = 0
	}
	preview, err := integration.NewAgentStartReadinessPreview(sandbox, path, argv, timeout)
	if err != nil {
		return integration.AgentStartReadinessPreview{}
	}
	return preview
}
