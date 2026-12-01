package workspace

import (
	"context"
	"reflect"

	workspacegroup "radar/internal/integration/workspace/group"
)

// Used synchronously by the native reconciliation sequence, never retained or
// accepted from a client. Ordinary reconciliation keeps its existing writer.
type workspaceRegistryUpdate func(func(*workspacegroup.Registry) error) error

func workspacePlanRegistryUpdater(ctx context.Context, plan ReconcileWorkspacePlan) (workspaceRegistryUpdate, error) {
	root := plan.root
	if !plan.retainedAgentStartup {
		return func(update func(*workspacegroup.Registry) error) error {
			return workspacegroup.Update(root, update)
		}, nil
	}
	if plan.create || !plan.prepareOnly || !plan.registered || plan.current.ID != plan.WorkspaceID || plan.current.Path != plan.group.Path || workspaceStartExpired(ctx) {
		return nil, agentWorkspaceStartUnavailable()
	}
	// Detach in the native persisted representation. plan.group's member flags
	// advance during setup and must not mutate this expected pre-write baseline.
	expected, err := workspacegroup.RegistrationSnapshot(plan.current)
	if err != nil {
		return nil, agentWorkspaceStartUnavailable()
	}
	return func(update func(*workspacegroup.Registry) error) error {
		var next workspacegroup.Workspace
		err := workspacegroup.Update(root, func(registry *workspacegroup.Registry) error {
			// Compare and mutate under the SAME native registry lock. A read before
			// Update would leave another overwrite window. Other records are not
			// part of this target's expectation and remain independently editable.
			actual, found := workspacegroup.FindByID(*registry, expected.ID)
			if workspaceStartExpired(ctx) || !found || !reflect.DeepEqual(actual, expected) {
				return agentWorkspaceStartUnavailable()
			}
			if err := update(registry); err != nil {
				return err
			}
			actual, found = workspacegroup.FindByID(*registry, expected.ID)
			if !found {
				return agentWorkspaceStartUnavailable()
			}
			var err error
			next, err = workspacegroup.RegistrationSnapshot(actual)
			if err != nil || workspaceStartExpired(ctx) {
				return agentWorkspaceStartUnavailable()
			}
			return nil
		})
		if err != nil {
			return err
		}
		// Only a successfully persisted own write advances the expectation. A
		// failed save never adopts a concurrent target or grants retry authority.
		expected = next
		if workspaceStartExpired(ctx) {
			return agentWorkspaceStartUnavailable()
		}
		return nil
	}, nil
}
