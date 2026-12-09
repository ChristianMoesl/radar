package client

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDiagnosticAgentStartEffectSummaryStrictNestedShape(t *testing.T) {
	raw := agentStartWireFixture()
	var frame map[string]any
	if err := json.Unmarshal(raw, &frame); err != nil {
		t.Fatal(err)
	}
	effects := frame["diagnostic_agent_start"].(map[string]any)["effects"].(map[string]any)
	for field := range effects {
		for _, kind := range []string{"missing", "null"} {
			t.Run(field+"/"+kind, func(t *testing.T) {
				var copy map[string]any
				if err := json.Unmarshal(raw, &copy); err != nil {
					t.Fatal(err)
				}
				value := copy["diagnostic_agent_start"].(map[string]any)["effects"].(map[string]any)
				if kind == "missing" {
					delete(value, field)
				} else {
					value[field] = nil
				}
				encoded, _ := json.Marshal(copy)
				response, err := decodeDiagnosticAgentStart(encoded)
				if err == nil || response.OK || response.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
					t.Fatal("incomplete effect summary accepted", err)
				}
			})
		}
	}
	for _, encoded := range []string{
		strings.Replace(string(raw), `"effects":{`, `"effects":{"command":"PRIVATE",`, 1),
		strings.Replace(string(raw), `"setup_commands":0`, `"setup_commands":0,"setup_commands":0`, 1),
		strings.Replace(string(raw), `"setup_commands":0`, `"SETUP_COMMANDS":0`, 1),
		strings.Replace(string(raw), `"sandbox":"none"`, `"sandbox":"PRIVATE"`, 1),
	} {
		response, err := decodeDiagnosticAgentStart([]byte(encoded))
		if err == nil || response.OK || response.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("unknown, folded, duplicate or private effect payload accepted", err)
		}
	}
}
