package workspace

import (
	"context"
	"slices"

	"radar/internal/integration"
)

// Private effective commands, including the empty policy of every member whose
// setup is not already scheduled. They are captured by the original native
// planner, compared with the full retained plan and included in its byte budget.
// No command, path, hash or setup authority is added to a public projection.
type workspaceStartSetupPolicy struct {
	Repository, Path string
	Commands         []string
}

// Project only the original effective setup, not public change summaries or
// newly read configuration. Full private plan comparison remains authority.
func workspaceStartSetupPreview(plan ReconcileWorkspacePlan) integration.AgentStartSetupPreview {
	preview := integration.AgentStartSetupPreview{Location: integration.AgentStartSetupNone}
	for _, policy := range plan.setup {
		if len(policy.Commands) == 0 {
			continue
		}
		if preview.Commands > 1024*1024-len(policy.Commands) {
			return integration.AgentStartSetupPreview{}
		}
		preview.Members++
		preview.Commands += len(policy.Commands)
		preview.Location = integration.AgentStartSetupHost
		if plan.group.Sandbox != nil {
			preview.Location = integration.AgentStartSetupSandbox
		}
	}
	return preview
}

// Reuse the native bounded/no-follow repository read and decoder. Inspection
// never executes newly loaded commands: it only compares them with the original
// effective content/order. Formatting/unrelated declarations are not setup
// authority. This is a point-in-time guard, not a filesystem reservation or
// attestation of scripts/executables referenced by a captured shell command.
func retainedWorkspaceStartSetup(ctx context.Context, plan ReconcileWorkspacePlan, repository, path string) ([]string, error) {
	fail := func() ([]string, error) { return nil, agentWorkspaceStartUnavailable() }
	if !plan.retainedAgentStartup || workspaceStartExpired(ctx) {
		return fail()
	}
	var policy workspaceStartSetupPolicy
	matches := 0
	for _, candidate := range plan.setup {
		if candidate.Repository == repository && candidate.Path == path {
			policy = candidate
			matches++
		}
	}
	if matches != 1 {
		return fail()
	}
	captured, _ := captureRepositoryConfiguration(repository)
	if captured == nil {
		return fail()
	}
	defer captured.close()
	config := RepoConfig{}
	if !captured.absent {
		var err error
		config, _, err = decodeRepoConfig(captured.data)
		if err != nil {
			return fail()
		}
	}
	if !slices.Equal(config.Setup, policy.Commands) || !captured.unchanged() || workspaceStartExpired(ctx) {
		return fail()
	}
	return append([]string(nil), policy.Commands...), nil
}
