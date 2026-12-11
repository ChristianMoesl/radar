package client

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDiagnosticAgentStartClientNestedObservationsFailClosed(t *testing.T) {
	var base map[string]any
	_ = json.Unmarshal(agentStartWireFixture(), &base)
	v := base["diagnostic_agent_start"].(map[string]any)
	v["mode"], v["outcome"], v["operation_id"], v["dispatch_evidence"], v["resource_refresh_pending"] = "apply", "native_handler_returned_unverified", "operation", "native_start_callback_entered_not_process_outcome", true
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "matching_desired_definition", "runner": "no_listener_and_no_live_observed_owner", "runner_log": "original_log_absence_preserved", "shared_directory": "unknown", "registry": "unknown", "listener_directory": "unknown", "note_link": "unknown", "worktree_directories": "unknown", "sandbox_runtime": "unknown", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(base)
	if _, err := decodeDiagnosticAgentStart(raw); err != nil {
		t.Fatal("finite independently observed result rejected", err)
	}
	for _, key := range []string{"evidence", "registration", "runner", "runner_log", "shared_directory", "registry", "listener_directory", "note_link", "worktree_directories", "sandbox_runtime", "observed_at"} {
		for _, mutation := range []string{"missing", "null", "private", "duplicate", "folded"} {
			t.Run(key+"/"+mutation, func(t *testing.T) {
				var changed map[string]any
				_ = json.Unmarshal(raw, &changed)
				o := changed["diagnostic_agent_start"].(map[string]any)["observation"].(map[string]any)
				switch mutation {
				case "missing":
					delete(o, key)
				case "null":
					o[key] = nil
				case "private":
					o[key] = "PRIVATE"
				case "folded":
					o[strings.ToUpper(key)] = o[key]
					delete(o, key)
				}
				bad, _ := json.Marshal(changed)
				if mutation == "duplicate" {
					bad = []byte(strings.Replace(string(bad), `"observation":{`, `"observation":{"`+key+`":"PRIVATE",`, 1))
				}
				got, err := decodeDiagnosticAgentStart(bad)
				if err == nil || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
					t.Fatal("nested private/malformed observation accepted or echoed", err)
				}
			})
		}
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"observation":{`, `"observation":{"hash":"PRIVATE",`, 1),
		strings.Replace(string(raw), `"observation":{`, `"observation":{"checkpoint":{"payload":"PRIVATE"},`, 1),
		strings.Replace(string(raw), `"registration":"matching_desired_definition"`, `"registration":"matching_desired_definition","regist\u0072ation":"original_preserved"`, 1),
		strings.Replace(string(raw), `"runner_log":"original_log_absence_preserved"`, `"runner_log":"original_log_absence_preserved","runner\u005flog":"unknown"`, 1),
		strings.Replace(string(raw), `"runner_log":"original_log_absence_preserved"`, `"runner_log":"original_regular_log_retained"`, 1),
		strings.Replace(string(raw), `"shared_directory":"unknown"`, `"shared_directory":"unknown","shared\u005fdirectory":"unknown"`, 1),
		strings.Replace(string(raw), `"shared_directory":"unknown"`, `"shared_directory":"private_directory_pair_present"`, 1),
		strings.Replace(string(raw), `"registry":"unknown"`, `"registry":"unknown","regist\u0072y":"unknown"`, 1),
		strings.Replace(string(raw), `"listener_directory":"unknown"`, `"listener_directory":"unknown","listener\u005fdirectory":"unknown"`, 1),
		strings.Replace(string(raw), `"note_link":"unknown"`, `"note_link":"unknown","note\u005flink":"unknown"`, 1),
		strings.Replace(string(raw), `"worktree_directories":"unknown"`, `"worktree_directories":"unknown","worktree\u005fdirectories":"unknown"`, 1),
		strings.Replace(string(raw), `"worktree_directories":"unknown"`, `"worktree_directories":"planned_worktree_directories_present"`, 1),
		strings.Replace(string(raw), `"problem":"none"`, `"problem":"cancelled_or_timed_out"`, 1),
	} {
		if _, err := decodeDiagnosticAgentStart([]byte(bad)); err == nil {
			t.Fatal("private or inconsistent native observation accepted")
		}
	}
}

func TestDiagnosticAgentStartClientSharedDirectoryFactRequiresExactFiniteShape(t *testing.T) {
	var frame map[string]any
	_ = json.Unmarshal(agentStartWireFixture(), &frame)
	v := frame["diagnostic_agent_start"].(map[string]any)
	v["mode"], v["outcome"], v["problem"], v["operation_id"], v["dispatch_evidence"], v["resource_refresh_pending"] = "apply", "unverified_may_be_partial", "native_error", "operation", "native_start_callback_entered_not_process_outcome", true
	effects := v["effects"].(map[string]any)
	effects["workspace_mode"], effects["sandbox"], effects["writable_mounts"], effects["shared_directory"] = "sbx", "retain", 1, "ensure_private"
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "original_preserved", "runner": "unknown", "runner_log": "unknown", "shared_directory": "private_directory_pair_present", "registry": "unknown", "listener_directory": "unknown", "note_link": "unknown", "worktree_directories": "unknown", "sandbox_runtime": "unknown", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(frame)
	got, err := decodeDiagnosticAgentStart(raw)
	if err != nil || got.DiagnosticAgentStart == nil || got.DiagnosticAgentStart.Observation.SharedDirectory != "private_directory_pair_present" || got.DiagnosticAgentStart.Problem != "native_error" {
		t.Fatal("finite resource fact confused with handler status", err)
	}
	for _, value := range []any{nil, true, 1, []any{"private_directory_pair_present"}, map[string]any{"path": "PRIVATE"}, "", "created", "absent"} {
		var changed map[string]any
		_ = json.Unmarshal(raw, &changed)
		changed["diagnostic_agent_start"].(map[string]any)["observation"].(map[string]any)["shared_directory"] = value
		bad, _ := json.Marshal(changed)
		got, err := decodeDiagnosticAgentStart(bad)
		if err == nil || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("malformed/private shared-directory fact accepted or echoed", err)
		}
	}
}

func TestDiagnosticAgentStartClientRegistryFactRequiresExactFiniteShape(t *testing.T) {
	var frame map[string]any
	_ = json.Unmarshal(agentStartWireFixture(), &frame)
	v := frame["diagnostic_agent_start"].(map[string]any)
	v["mode"], v["outcome"], v["problem"], v["operation_id"], v["dispatch_evidence"], v["resource_refresh_pending"] = "apply", "unverified_may_be_partial", "native_error", "operation", "native_start_callback_entered_not_process_outcome", true
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "original_preserved", "runner": "unknown", "runner_log": "unknown", "shared_directory": "unknown", "registry": "planned_final_registry_record_present", "listener_directory": "unknown", "note_link": "unknown", "worktree_directories": "unknown", "sandbox_runtime": "unknown", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(frame)
	got, err := decodeDiagnosticAgentStart(raw)
	if err != nil || got.DiagnosticAgentStart == nil || got.DiagnosticAgentStart.Observation.Registry != "planned_final_registry_record_present" || got.DiagnosticAgentStart.Problem != "native_error" {
		t.Fatal("finite resource fact confused with handler status", err)
	}
	for _, value := range []any{nil, true, 1, []any{"planned_final_registry_record_present"}, map[string]any{"path": "PRIVATE"}, "", "created", "absent"} {
		var changed map[string]any
		_ = json.Unmarshal(raw, &changed)
		changed["diagnostic_agent_start"].(map[string]any)["observation"].(map[string]any)["registry"] = value
		bad, _ := json.Marshal(changed)
		got, err := decodeDiagnosticAgentStart(bad)
		if err == nil || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("malformed/private registry fact accepted or echoed", err)
		}
	}
}

func TestDiagnosticAgentStartClientListenerDirectoryFactRequiresExactFiniteShape(t *testing.T) {
	var frame map[string]any
	_ = json.Unmarshal(agentStartWireFixture(), &frame)
	v := frame["diagnostic_agent_start"].(map[string]any)
	v["mode"], v["outcome"], v["problem"], v["operation_id"], v["dispatch_evidence"], v["resource_refresh_pending"] = "apply", "unverified_may_be_partial", "native_error", "operation", "native_start_callback_entered_not_process_outcome", true
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "original_preserved", "runner": "unknown", "runner_log": "unknown", "shared_directory": "unknown", "registry": "unknown", "listener_directory": "listener_directory_present", "note_link": "unknown", "worktree_directories": "unknown", "sandbox_runtime": "unknown", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(frame)
	got, err := decodeDiagnosticAgentStart(raw)
	if err != nil || got.DiagnosticAgentStart == nil || got.DiagnosticAgentStart.Observation.ListenerDirectory != "listener_directory_present" || got.DiagnosticAgentStart.Problem != "native_error" {
		t.Fatal("finite resource fact confused with handler status", err)
	}
	for _, value := range []any{nil, true, 1, []any{"listener_directory_present"}, map[string]any{"path": "PRIVATE"}, "", "created", "absent"} {
		var changed map[string]any
		_ = json.Unmarshal(raw, &changed)
		changed["diagnostic_agent_start"].(map[string]any)["observation"].(map[string]any)["listener_directory"] = value
		bad, _ := json.Marshal(changed)
		got, err := decodeDiagnosticAgentStart(bad)
		if err == nil || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("malformed/private listener-directory fact accepted or echoed", err)
		}
	}
}

func TestDiagnosticAgentStartClientNoteLinkFactRequiresExactFiniteShape(t *testing.T) {
	var frame map[string]any
	_ = json.Unmarshal(agentStartWireFixture(), &frame)
	v := frame["diagnostic_agent_start"].(map[string]any)
	v["mode"], v["outcome"], v["problem"], v["operation_id"], v["dispatch_evidence"], v["resource_refresh_pending"] = "apply", "unverified_may_be_partial", "native_error", "operation", "native_start_callback_entered_not_process_outcome", true
	v["effects"].(map[string]any)["note"] = "retain"
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "original_preserved", "runner": "unknown", "runner_log": "unknown", "shared_directory": "unknown", "registry": "unknown", "listener_directory": "unknown", "note_link": "planned_note_link_and_regular_target_present", "worktree_directories": "unknown", "sandbox_runtime": "unknown", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(frame)
	got, err := decodeDiagnosticAgentStart(raw)
	if err != nil || got.DiagnosticAgentStart == nil || got.DiagnosticAgentStart.Observation.NoteLink != "planned_note_link_and_regular_target_present" || got.DiagnosticAgentStart.Problem != "native_error" {
		t.Fatal("finite resource fact confused with handler status", err)
	}
	for _, value := range []any{nil, true, 1, []any{"planned_note_link_and_regular_target_present"}, map[string]any{"path": "PRIVATE"}, "", "created", "absent"} {
		var changed map[string]any
		_ = json.Unmarshal(raw, &changed)
		changed["diagnostic_agent_start"].(map[string]any)["observation"].(map[string]any)["note_link"] = value
		bad, _ := json.Marshal(changed)
		got, err := decodeDiagnosticAgentStart(bad)
		if err == nil || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("malformed/private note-link fact accepted or echoed", err)
		}
	}
}

func TestDiagnosticAgentStartClientWorktreeDirectoriesFactRequiresExactFiniteShape(t *testing.T) {
	var frame map[string]any
	_ = json.Unmarshal(agentStartWireFixture(), &frame)
	v := frame["diagnostic_agent_start"].(map[string]any)
	v["mode"], v["outcome"], v["problem"], v["operation_id"], v["dispatch_evidence"], v["resource_refresh_pending"] = "apply", "unverified_may_be_partial", "native_error", "operation", "native_start_callback_entered_not_process_outcome", true
	v["effects"].(map[string]any)["worktrees"] = 2
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "original_preserved", "runner": "unknown", "runner_log": "unknown", "shared_directory": "unknown", "registry": "unknown", "listener_directory": "unknown", "note_link": "unknown", "worktree_directories": "planned_worktree_directories_present", "sandbox_runtime": "unknown", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(frame)
	got, err := decodeDiagnosticAgentStart(raw)
	if err != nil || got.DiagnosticAgentStart == nil || got.DiagnosticAgentStart.Observation.WorktreeDirectories != "planned_worktree_directories_present" || got.DiagnosticAgentStart.Problem != "native_error" {
		t.Fatal("finite resource fact confused with handler status", err)
	}
	for _, value := range []any{nil, true, 1, []any{"planned_worktree_directories_present"}, map[string]any{"path": "PRIVATE"}, "", "created", "absent"} {
		var changed map[string]any
		_ = json.Unmarshal(raw, &changed)
		changed["diagnostic_agent_start"].(map[string]any)["observation"].(map[string]any)["worktree_directories"] = value
		bad, _ := json.Marshal(changed)
		got, err := decodeDiagnosticAgentStart(bad)
		if err == nil || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("malformed/private worktree-directory fact accepted or echoed", err)
		}
	}
}
