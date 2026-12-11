package client

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDiagnosticAgentStartClientSandboxRuntimeExactShape(t *testing.T) {
	var frame map[string]any
	_ = json.Unmarshal(agentStartWireFixture(), &frame)
	v := frame["diagnostic_agent_start"].(map[string]any)
	v["mode"], v["outcome"], v["problem"], v["operation_id"], v["dispatch_evidence"], v["resource_refresh_pending"] = "apply", "unverified_may_be_partial", "native_error", "operation", "native_start_callback_entered_not_process_outcome", true
	effects := v["effects"].(map[string]any)
	effects["workspace_mode"], effects["sandbox"], effects["writable_mounts"] = "sbx", "retain", 1
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "original_preserved", "runner": "unknown", "runner_log": "unknown", "shared_directory": "unknown", "registry": "unknown", "listener_directory": "unknown", "note_link": "unknown", "worktree_directories": "unknown", "sandbox_runtime": "original_sandbox_lifetime_running", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(frame)
	got, err := decodeDiagnosticAgentStart(raw)
	if err != nil || got.DiagnosticAgentStart == nil || got.DiagnosticAgentStart.Observation.SandboxRuntime != "original_sandbox_lifetime_running" || got.DiagnosticAgentStart.Problem != "native_error" {
		t.Fatal("runtime fact confused with handler status", err)
	}
	for _, value := range []any{nil, true, 1, []any{"original_sandbox_lifetime_running"}, map[string]any{"id": "PRIVATE"}, "", "created", "absent"} {
		var changed map[string]any
		_ = json.Unmarshal(raw, &changed)
		changed["diagnostic_agent_start"].(map[string]any)["observation"].(map[string]any)["sandbox_runtime"] = value
		bad, _ := json.Marshal(changed)
		got, err := decodeDiagnosticAgentStart(bad)
		if err == nil || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("malformed/private runtime fact accepted or echoed")
		}
	}
	for _, bad := range []string{strings.Replace(string(raw), `"sandbox_runtime":`, `"sandbox_runtime":"unknown","sandbox\u005fruntime":`, 1), strings.Replace(string(raw), `"sandbox":"retain"`, `"sandbox":"create"`, 1)} {
		if _, err := decodeDiagnosticAgentStart([]byte(bad)); err == nil {
			t.Fatal("duplicate or policy-inconsistent runtime fact accepted")
		}
	}
}
