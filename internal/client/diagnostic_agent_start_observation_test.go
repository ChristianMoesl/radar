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
	v["observation"] = map[string]any{"evidence": "bounded_native_start_reads", "registration": "matching_desired_definition", "runner": "no_listener_and_no_live_observed_owner", "runner_log": "original_log_absence_preserved", "observed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(base)
	if _, err := decodeDiagnosticAgentStart(raw); err != nil {
		t.Fatal("finite independently observed result rejected", err)
	}
	for _, key := range []string{"evidence", "registration", "runner", "runner_log", "observed_at"} {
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
		strings.Replace(string(raw), `"problem":"none"`, `"problem":"cancelled_or_timed_out"`, 1),
	} {
		if _, err := decodeDiagnosticAgentStart([]byte(bad)); err == nil {
			t.Fatal("private or inconsistent native observation accepted")
		}
	}
}
