package protocol

import (
	"reflect"
	"testing"
)

func startEffectsContractFixture() DiagnosticAgentStartEffects {
	return DiagnosticAgentStartEffects{Evidence: "captured_native_effect_categories_not_consent", WorkspaceMode: "local", SetupLocation: "none", Sandbox: "none", Note: "none", SharedDirectory: "none", RegistryWrites: 2, RunnerRuntime: "supplied_materialize_or_reuse", RunnerLog: "exclusive_create", DesiredRegistration: "replace_with_desired_true", ListenerDirectory: "ensure_parent_recursive_0700_existing_retained"}
}

func TestDiagnosticAgentStartEffectSummaryContract(t *testing.T) {
	local := startEffectsContractFixture()
	if !validDiagnosticAgentStartEffects(local) || validDiagnosticAgentStartEffects(DiagnosticAgentStartEffects{}) {
		t.Fatal("known empty policy and unavailable evidence conflated")
	}
	for _, sandbox := range []string{"retain", "resume", "create", "recreate"} {
		for _, setup := range []string{"none", "sandbox"} {
			v := local
			v.WorkspaceMode, v.Sandbox, v.WritableMounts = "sbx", sandbox, 1
			v.SetupLocation = setup
			if setup != "none" {
				v.SetupMembers, v.SetupCommands = 2, 3
			}
			v.ReadinessArguments, v.PortUnpublications = 2, 1
			v.Note, v.SharedDirectory, v.RunnerRuntime, v.RunnerLog = "create_attach", "ensure_private", "explicit_override", "append_original"
			if !validDiagnosticAgentStartEffects(v) {
				t.Fatal("valid prospective effect categories refused", sandbox, setup)
			}
		}
	}
	for i := 0; i < reflect.TypeFor[DiagnosticAgentStartEffects]().NumField(); i++ {
		field := reflect.TypeFor[DiagnosticAgentStartEffects]().Field(i)
		for _, kind := range []string{"unknown_or_negative", "overbudget"} {
			t.Run(field.Name+"/"+kind, func(t *testing.T) {
				v := local
				value := reflect.ValueOf(&v).Elem().FieldByName(field.Name)
				if value.Kind() == reflect.String {
					value.SetString("PRIVATE")
				} else if kind == "overbudget" {
					value.SetInt(4097)
				} else {
					value.SetInt(-1)
				}
				if validDiagnosticAgentStartEffects(v) {
					t.Fatal("unknown or unbounded effect field accepted")
				}
			})
		}
	}
	for name, mutate := range map[string]func(*DiagnosticAgentStartEffects){
		"missing_registry":         func(v *DiagnosticAgentStartEffects) { v.RegistryWrites = 0 },
		"none_commands":            func(v *DiagnosticAgentStartEffects) { v.SetupCommands = 1 },
		"members_without_commands": func(v *DiagnosticAgentStartEffects) { v.SetupLocation, v.SetupMembers = "host", 1 },
		"commands_without_members": func(v *DiagnosticAgentStartEffects) { v.SetupLocation, v.SetupCommands = "host", 1 },
		"host_in_sandbox": func(v *DiagnosticAgentStartEffects) {
			v.WorkspaceMode, v.Sandbox, v.WritableMounts, v.SetupLocation, v.SetupMembers, v.SetupCommands = "sbx", "retain", 1, "host", 1, 1
		},
		"sandbox_without_primary_mount": func(v *DiagnosticAgentStartEffects) { v.WorkspaceMode, v.Sandbox = "sbx", "create" },
		"local_readiness":               func(v *DiagnosticAgentStartEffects) { v.ReadinessArguments = 1 },
		"local_ports":                   func(v *DiagnosticAgentStartEffects) { v.DesiredPorts = 1 },
		"local_mount":                   func(v *DiagnosticAgentStartEffects) { v.ReadOnlyMounts = 1 },
		"local_shared":                  func(v *DiagnosticAgentStartEffects) { v.SharedDirectory = "ensure_private" },
		"publish_without_desired": func(v *DiagnosticAgentStartEffects) {
			v.WorkspaceMode, v.Sandbox, v.WritableMounts, v.PortPublications = "sbx", "retain", 1, 1
		},
		"mount_total": func(v *DiagnosticAgentStartEffects) {
			v.WorkspaceMode, v.Sandbox, v.WritableMounts, v.ReadOnlyMounts = "sbx", "retain", 4096, 1
		},
		"change_total": func(v *DiagnosticAgentStartEffects) {
			v.WorkspaceMode, v.Sandbox, v.WritableMounts, v.DesiredPorts, v.PortPublications, v.PortUnpublications = "sbx", "retain", 1, 4096, 4096, 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := local
			mutate(&v)
			if validDiagnosticAgentStartEffects(v) {
				t.Fatal("inconsistent prospective effect summary accepted")
			}
		})
	}
}
