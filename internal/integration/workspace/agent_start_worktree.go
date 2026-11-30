package workspace

import "radar/internal/integration"

// Existing retained agent preparation preserves current members and can add
// requested missing members. It never removes members. Refuse an unexpected
// removal rather than silently presenting addition-only disclosure as authority.
// Project only original private plans, never public changes or fresh Git/config.
func workspaceStartWorktreePreview(plan ReconcileWorkspacePlan) integration.AgentStartWorktreePreview {
	if len(plan.removals) != 0 || len(plan.additions) > 4096 {
		return integration.AgentStartWorktreePreview{}
	}
	worktrees := make([]integration.AgentStartWorktree, 0, len(plan.additions))
	for _, addition := range plan.additions {
		w := addition.plan
		worktrees = append(worktrees, integration.AgentStartWorktree{Repository: w.Repo, Path: w.Path, BranchMode: w.BranchMode, Branch: w.Branch, Base: w.Base, Existing: w.Existing, CopyFiles: w.RepoConfig.CopyFiles})
	}
	preview, err := integration.NewAgentStartWorktreePreview(plan.group.Path, worktrees)
	if err != nil {
		return integration.AgentStartWorktreePreview{}
	}
	return preview
}
