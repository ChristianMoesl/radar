package integration

import "testing"

func TestAgentStartSetupPreviewFiniteKnownCounts(t *testing.T) {
	for _, tc := range []struct {
		name    string
		preview AgentStartSetupPreview
		valid   bool
	}{
		{"unknown", AgentStartSetupPreview{}, false},
		{"none", AgentStartSetupPreview{Location: AgentStartSetupNone}, true},
		{"host", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 2, Commands: 3}, true},
		{"sandbox", AgentStartSetupPreview{Location: AgentStartSetupSandbox, Members: 1, Commands: 2}, true},
		{"bound", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 1, Commands: 1024 * 1024}, true},
		{"private", AgentStartSetupPreview{Location: "private-path-or-command", Members: 1, Commands: 1}, false},
		{"negative", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: -1, Commands: 1}, false},
		{"none_count", AgentStartSetupPreview{Location: AgentStartSetupNone, Members: 1, Commands: 1}, false},
		{"empty_host", AgentStartSetupPreview{Location: AgentStartSetupHost}, false},
		{"missing_member", AgentStartSetupPreview{Location: AgentStartSetupSandbox, Commands: 1}, false},
		{"too_few_commands", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 2, Commands: 1}, false},
		{"oversized", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 1, Commands: 1024*1024 + 1}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.preview.Valid() != tc.valid {
				t.Fatal("invalid finite setup projection", tc.preview)
			}
		})
	}
}
