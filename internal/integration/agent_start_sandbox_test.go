package integration

import (
	"radar/internal/protocol"
	"strings"
	"testing"
)

func TestAgentStartSandboxPreviewFiniteExactTarget(t *testing.T) {
	local := protocol.AgentWorkspaceBinding{Mode: "local"}
	sbx := protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture-sandbox"}
	for _, tc := range []struct {
		name  string
		p     AgentStartSandboxPreview
		b     protocol.AgentWorkspaceBinding
		valid bool
	}{
		{"local", AgentStartSandboxPreview{Effect: AgentStartSandboxNone}, local, true},
		{"retain", AgentStartSandboxPreview{Name: sbx.Sandbox, Effect: AgentStartSandboxRetain}, sbx, true},
		{"resume", AgentStartSandboxPreview{Name: sbx.Sandbox, Effect: AgentStartSandboxResume}, sbx, true},
		{"create", AgentStartSandboxPreview{Name: sbx.Sandbox, Effect: AgentStartSandboxCreate}, sbx, true},
		{"recreate", AgentStartSandboxPreview{Name: sbx.Sandbox, Effect: AgentStartSandboxRecreate}, sbx, true},
		{"unknown", AgentStartSandboxPreview{}, local, false},
		{"unknown_sbx", AgentStartSandboxPreview{Name: sbx.Sandbox}, sbx, false},
		{"private_effect", AgentStartSandboxPreview{Name: sbx.Sandbox, Effect: "private-command"}, sbx, false},
		{"none_sbx", AgentStartSandboxPreview{Name: sbx.Sandbox, Effect: AgentStartSandboxNone}, sbx, false},
		{"wrong_target", AgentStartSandboxPreview{Name: "other", Effect: AgentStartSandboxRetain}, sbx, false},
		{"missing_target", AgentStartSandboxPreview{Effect: AgentStartSandboxRetain}, sbx, false},
		{"unexpected_local_target", AgentStartSandboxPreview{Name: sbx.Sandbox, Effect: AgentStartSandboxNone}, local, false},
		{"unexpected_local_effect", AgentStartSandboxPreview{Effect: AgentStartSandboxCreate}, local, false},
		{"invalid_local_binding", AgentStartSandboxPreview{Effect: AgentStartSandboxNone}, protocol.AgentWorkspaceBinding{Mode: "local", Sandbox: "other"}, false},
		{"unknown_mode", AgentStartSandboxPreview{Effect: AgentStartSandboxNone}, protocol.AgentWorkspaceBinding{Mode: "private"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.p.ValidFor(tc.b) != tc.valid {
				t.Fatal("unsafe or missing sandbox target/effect admitted", tc.name)
			}
		})
	}
	for _, name := range []string{"", " private", "private ", "/private/path", "--private", "private\ncommand", "private\x00value", strings.Repeat("x", 257)} {
		b := protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: name}
		if (AgentStartSandboxPreview{Name: name, Effect: AgentStartSandboxResume}).ValidFor(b) {
			t.Fatal("unsafe target accepted")
		}
	}
}
