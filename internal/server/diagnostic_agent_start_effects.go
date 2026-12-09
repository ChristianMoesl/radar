package server

import "radar/internal/protocol"

// Project only validated original private policy, never newly read state or
// desired counts as a substitute for removal effects. No selector is copied to
// the finite summary. This is inspection, not complete disclosure or approval.
func projectDiagnosticAgentStartEffects(v diagnosticAgentStartView) (protocol.DiagnosticAgentStartEffects, error) {
	fail := func() (protocol.DiagnosticAgentStartEffects, error) {
		return protocol.DiagnosticAgentStartEffects{}, diagnosticAgentStartUnavailable()
	}
	runner, ok := v.runner.Declaration()
	if !ok || runner.ID != v.agent || runner.Workspace.ID != v.workspace {
		return fail()
	}
	binding := runner.Workspace
	if !v.runner.ValidFor(v.agent, binding) || !v.setup.ValidFor(binding) || !v.sandbox.ValidFor(binding) || !v.readiness.ValidFor(binding) || !v.note.ValidFor(binding) || !v.sharedDirectory.ValidFor(binding) || !v.registry.ValidFor(binding) || !v.worktrees.ValidFor(binding) || !v.mounts.ValidFor(binding) || !v.desiredPorts.ValidFor(binding) {
		return fail()
	}
	note, noteOK := v.note.Note()
	shared, sharedOK := v.sharedDirectory.Directory()
	if !noteOK || !sharedOK {
		return fail()
	}
	effects := protocol.DiagnosticAgentStartEffects{
		Evidence: "captured_native_effect_categories_not_consent", WorkspaceMode: binding.Mode,
		SetupLocation: string(v.setup.Location), SetupMembers: v.setup.Members, SetupCommands: v.setup.Commands,
		Sandbox: string(v.sandbox.Effect), ReadinessArguments: v.readiness.Count(), Note: string(note.Effect),
		SharedDirectory: string(shared.Effect), RegistryWrites: v.registry.Count(), Worktrees: v.worktrees.Count(),
		DesiredPorts: v.desiredPorts.Count(), RunnerRuntime: "supplied_materialize_or_reuse", RunnerLog: "exclusive_create",
		DesiredRegistration: "replace_with_desired_true", ListenerDirectory: "ensure_parent_recursive_0700_existing_retained",
	}
	if runner.HostOverride != "" {
		effects.RunnerRuntime = "explicit_override"
	}
	if runner.LogExists {
		effects.RunnerLog = "append_original"
	}
	for i := 0; i < v.mounts.Count(); i++ {
		mount, ok := v.mounts.Mount(i)
		if !ok {
			return fail()
		}
		if mount.ReadOnly {
			effects.ReadOnlyMounts++
		} else {
			effects.WritableMounts++
		}
	}
	for i := 0; i < v.desiredPorts.ChangeCount(); i++ {
		change, ok := v.desiredPorts.Change(i)
		if !ok {
			return fail()
		}
		if change.Publish {
			effects.PortPublications++
		} else {
			effects.PortUnpublications++
		}
	}
	return effects, nil
}
