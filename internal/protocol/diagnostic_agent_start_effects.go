package protocol

// DiagnosticAgentStartEffects is a finite prospective category/count summary,
// not complete effect disclosure, user consent, native authority or outcomes.
// Exact selectors, commands, arguments and records remain private. Known none
// requires validated native policy; a zero value is unavailable, not no effects.
// This staged response is not routed by public daemon/CLI/Pi startup controls.
type DiagnosticAgentStartEffects struct {
	Evidence            string `json:"evidence"`
	WorkspaceMode       string `json:"workspace_mode"`
	SetupLocation       string `json:"setup_location"`
	SetupMembers        int    `json:"setup_members"`
	SetupCommands       int    `json:"setup_commands"`
	Sandbox             string `json:"sandbox"`
	ReadinessArguments  int    `json:"readiness_arguments"`
	Note                string `json:"note"`
	SharedDirectory     string `json:"shared_directory"`
	RegistryWrites      int    `json:"registry_writes"`
	Worktrees           int    `json:"worktrees"`
	ReadOnlyMounts      int    `json:"read_only_mounts"`
	WritableMounts      int    `json:"writable_mounts"`
	DesiredPorts        int    `json:"desired_ports"`
	PortPublications    int    `json:"port_publications"`
	PortUnpublications  int    `json:"port_unpublications"`
	RunnerRuntime       string `json:"runner_runtime"`
	RunnerLog           string `json:"runner_log"`
	DesiredRegistration string `json:"desired_registration"`
	ListenerDirectory   string `json:"listener_directory"`
}

func validDiagnosticAgentStartEffects(v DiagnosticAgentStartEffects) bool {
	if v.Evidence != "captured_native_effect_categories_not_consent" ||
		v.DesiredRegistration != "replace_with_desired_true" ||
		v.ListenerDirectory != "ensure_parent_recursive_0700_existing_retained" {
		return false
	}
	for _, n := range []int{v.SetupMembers, v.SetupCommands, v.ReadinessArguments, v.RegistryWrites, v.Worktrees, v.ReadOnlyMounts, v.WritableMounts, v.DesiredPorts, v.PortPublications, v.PortUnpublications} {
		if n < 0 || n > 4096 {
			return false
		}
	}
	if v.RegistryWrites < 2 || v.ReadOnlyMounts+v.WritableMounts > 4096 || v.PortPublications+v.PortUnpublications > 4096 || v.PortPublications > v.DesiredPorts {
		return false
	}
	switch v.SetupLocation {
	case "none":
		if v.SetupMembers != 0 || v.SetupCommands != 0 {
			return false
		}
	case "host", "sandbox":
		if v.SetupMembers < 1 || v.SetupCommands < v.SetupMembers {
			return false
		}
	default:
		return false
	}
	switch v.Note {
	case "none", "retain", "attach", "create_attach":
	default:
		return false
	}
	if v.SharedDirectory != "none" && v.SharedDirectory != "ensure_private" ||
		v.RunnerRuntime != "explicit_override" && v.RunnerRuntime != "supplied_materialize_or_reuse" ||
		v.RunnerLog != "append_original" && v.RunnerLog != "exclusive_create" {
		return false
	}
	switch v.WorkspaceMode {
	case "local":
		return v.SetupLocation != "sandbox" && v.Sandbox == "none" && v.ReadinessArguments == 0 && v.SharedDirectory == "none" && v.ReadOnlyMounts == 0 && v.WritableMounts == 0 && v.DesiredPorts == 0 && v.PortPublications == 0 && v.PortUnpublications == 0
	case "sbx":
		if v.SetupLocation == "host" || v.WritableMounts < 1 {
			return false
		}
		switch v.Sandbox {
		case "retain", "resume", "create", "recreate":
			return true
		}
	}
	return false
}
