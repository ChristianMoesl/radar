package workspace

import (
	"context"
	"encoding/json"
	"path/filepath"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
)

// Project only original full native plan facts. Reuse the native in-memory
// checkpoint mutators, never their filesystem writer or display change summary.
// This is intended ordered policy, not a second executor or observed outcome.
func workspaceStartRegistryPreview(plan ReconcileWorkspacePlan) integration.AgentStartRegistryPreview {
	fail := func() integration.AgentStartRegistryPreview { return integration.AgentStartRegistryPreview{} }
	if plan.create || !plan.prepareOnly || !plan.registered || plan.openExisting || len(plan.removals) != 0 || !filepath.IsAbs(plan.root) || filepath.Clean(plan.root) != plan.root || plan.current.ID != plan.WorkspaceID || plan.group.ID != plan.WorkspaceID || workspacegroup.ID(plan.group.Path) != plan.WorkspaceID || plan.current.Path != plan.group.Path {
		return fail()
	}
	original, err := workspacegroup.RegistrationSnapshot(plan.current)
	if err != nil {
		return fail()
	}
	desired, err := workspacegroup.RegistrationSnapshot(plan.group)
	if err != nil {
		return fail()
	}
	encode := func(w workspacegroup.Workspace) (string, error) {
		w, err := workspacegroup.RegistrationSnapshot(w)
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(w)
		return string(raw), err
	}
	raw, err := encode(original)
	if err != nil {
		return fail()
	}
	target := integration.AgentStartRegistryTarget{Path: workspacegroup.Path(plan.root), WorkspaceID: plan.WorkspaceID, Record: raw}
	reg := workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{original}}
	writes := []integration.AgentStartRegistryWrite{}
	size := len(raw)
	phase := integration.AgentStartRegistryNote
	update := func(mutate func(*workspacegroup.Registry) error) error {
		if err := mutate(&reg); err != nil {
			return err
		}
		w, found := workspacegroup.FindByID(reg, plan.WorkspaceID)
		if !found {
			return agentWorkspaceStartUnavailable()
		}
		raw, err := encode(w)
		size += len(raw) + 256
		if err != nil || size > 1024*1024 || len(writes) >= 4096 {
			return agentWorkspaceStartUnavailable()
		}
		writes = append(writes, integration.AgentStartRegistryWrite{Phase: phase, Record: raw})
		return nil
	}
	if plan.noteAdded {
		if err := persistAddedNote(update, plan.WorkspaceID, desired.NotePath, desired.NoteLinkingKey); err != nil {
			return fail()
		}
	}
	phase = integration.AgentStartRegistryMember
	for _, a := range plan.additions {
		i := memberIndexByPath(desired.Members, a.plan.Path)
		if i < 0 {
			return fail()
		}
		if err := persistAddedMember(update, plan.WorkspaceID, desired.Members[i]); err != nil {
			return fail()
		}
	}
	phase = integration.AgentStartRegistryBeforeRuntime
	if err := update(func(r *workspacegroup.Registry) error { workspacegroup.Put(r, desired); return nil }); err != nil {
		return fail()
	}
	// Prepare-only marks every member after its retained setup succeeds, even
	// when its command list is empty. A failure before this write leaves earlier
	// checkpoints, not this planned final record, and never authorizes replay.
	for i := range desired.Members {
		desired.Members[i].SetupScheduled = true
	}
	phase = integration.AgentStartRegistryAfterSetup
	if err := update(func(r *workspacegroup.Registry) error { workspacegroup.Put(r, desired); return nil }); err != nil {
		return fail()
	}
	preview, err := integration.NewAgentStartRegistryPreview(plan.group.Path, target, writes)
	if err != nil {
		return fail()
	}
	return preview
}

// ObserveAgentStartRegistryRecord performs one bounded, lock-free, no-follow
// read of the normalized target record using the native workspace schema.
func (Source) ObserveAgentStartRegistryRecord(ctx context.Context, registryPath, workspaceID, workspacePath string) (string, error) {
	if ctx.Err() != nil || registryPath != workspacegroup.Path(filepath.Dir(registryPath)) {
		return "", agentWorkspaceStartUnavailable()
	}
	registry, err := workspacegroup.DiagnosticLoad(filepath.Dir(registryPath))
	if err != nil || ctx.Err() != nil {
		return "", agentWorkspaceStartUnavailable()
	}
	actual, found := workspacegroup.FindByID(registry, workspaceID)
	if !found || actual.Path != workspacePath {
		return "", agentWorkspaceStartUnavailable()
	}
	raw, err := json.Marshal(actual)
	if err != nil {
		return "", agentWorkspaceStartUnavailable()
	}
	return string(raw), nil
}
