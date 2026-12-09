package client

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/protocol"
)

func TestDiagnosticAgentStartClientRejectsPrivateUnvalidatedReply(t *testing.T) {
	for _, raw := range []string{`{"ok":true,"agent_result":{"token":"PRIVATE"}}`, `{"ok":true}`} {
		t.Run(raw, func(t *testing.T) {
			dir, err := os.MkdirTemp("", "ast-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "s")
			listener, err := net.Listen("unix", path)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan error, 1)
			q := protocol.DiagnosticMaintenanceRequest{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: "preview", Scope: "origin", ParentID: "record", AgentID: "worker", Workspace: "/registered/origin", FeedbackWorkspace: "/registered/feedback"}
			go func() {
				c, e := listener.Accept()
				if e != nil {
					done <- e
					return
				}
				defer c.Close()
				var req protocol.Request
				if e = json.NewDecoder(c).Decode(&req); e == nil {
					_, e = c.Write([]byte(raw + "\n"))
				}
				done <- e
			}()
			v, err := MaintainDiagnostics(path, q, time.Second)
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			if err == nil || v.OK || len(v.AgentResult) != 0 || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("unvalidated startup peer payload escaped strict client boundary", err)
			}
		})
	}
}

func agentStartWireFixture() []byte {
	v := protocol.DiagnosticAgentStart{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: "preview", Scope: "origin", RecordID: "record", TaskID: 7, AgentID: "worker", FeedbackWorkspaceID: "feedback", ScopeWorkspaceID: "origin", AgentWorkspaceID: "origin", Evidence: "native_exact_agent_start_plan_not_consent", PlanID: strings.Repeat("a", 64), ExpiresAt: time.Now().Add(30 * time.Second).UTC().Format(time.RFC3339Nano), Revision: 1, DesiredBefore: true, RunningBefore: false, DispatchEvidence: "not_dispatched", Problem: "none", Outcome: "not_attempted", Observation: protocol.UnknownDiagnosticAgentStartObservation(), Effects: protocol.DiagnosticAgentStartEffects{Evidence: "captured_native_effect_categories_not_consent", WorkspaceMode: "local", SetupLocation: "none", Sandbox: "none", Note: "none", SharedDirectory: "none", RegistryWrites: 2, RunnerRuntime: "supplied_materialize_or_reuse", RunnerLog: "exclusive_create", DesiredRegistration: "replace_with_desired_true", ListenerDirectory: "ensure_parent_recursive_0700_existing_retained"}, Limitations: protocol.DiagnosticAgentStartLimitations()}
	raw, _ := json.Marshal(protocol.Response{OK: true, DiagnosticAgentStart: &v})
	return raw
}
func TestDiagnosticAgentStartDecoderStrictCompleteShape(t *testing.T) {
	raw := string(agentStartWireFixture())
	response, err := decodeDiagnosticAgentStart([]byte(raw))
	if err != nil || !response.OK || response.DiagnosticAgentStart == nil {
		t.Fatal("valid disclosure refused", err)
	}
	changes := map[string]string{
		"envelope_private":      strings.TrimSuffix(raw, "}") + `,"private":"PRIVATE"}`,
		"view_private":          strings.Replace(raw, `"diagnostic_agent_start":{`, `"diagnostic_agent_start":{"pid":123,`, 1),
		"private_sibling":       strings.TrimSuffix(raw, "}") + `,"agent_result":{"token":"PRIVATE"}}`,
		"folded":                strings.Replace(raw, `"agent_id":`, `"AGENT_ID":`, 1),
		"duplicate":             strings.Replace(raw, `"agent_id":"worker"`, `"agent_id":"other","agent_id":"worker"`, 1),
		"escaped_duplicate":     strings.Replace(raw, `"agent_id":"worker"`, `"agent\u005fid":"other","agent_id":"worker"`, 1),
		"success_claim":         strings.Replace(raw, `"outcome":"not_attempted"`, `"outcome":"process_exited"`, 1),
		"error_payload":         strings.Replace(raw, `"ok":true`, `"ok":false,"error":"PRIVATE"`, 1),
		"null_view":             `{"ok":true,"diagnostic_agent_start":null}`,
		"error_private_sibling": `{"ok":false,"error":"PRIVATE","tasks":[]}`,
		"missing_ok":            strings.Replace(raw, `,"ok":true`, "", 1),
		"missing_error":         `{"ok":false}`,
		"trailing":              raw + ` {"ok":false}`,
		"deep":                  strings.Repeat("[", 18) + raw + strings.Repeat("]", 18),
		"oversized":             raw + strings.Repeat(" ", 36*1024),
	}
	var frame map[string]any
	_ = json.Unmarshal([]byte(raw), &frame)
	for field := range frame["diagnostic_agent_start"].(map[string]any) {
		for _, kind := range []string{"missing", "null"} {
			var copy map[string]any
			_ = json.Unmarshal([]byte(raw), &copy)
			v := copy["diagnostic_agent_start"].(map[string]any)
			if kind == "missing" {
				delete(v, field)
			} else {
				v[field] = nil
			}
			bad, _ := json.Marshal(copy)
			changes[kind+"_"+field] = string(bad)
		}
	}
	for name, bad := range changes {
		t.Run(name, func(t *testing.T) {
			if bad == raw {
				t.Fatal("unchanged mutation")
			}
			v, err := decodeDiagnosticAgentStart([]byte(bad))
			if err == nil || v.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("private/malformed disclosure accepted or echoed", err)
			}
		})
	}
	v, err := decodeDiagnosticAgentStart([]byte(`{"ok":false,"error":"PRIVATE"}`))
	if err != nil || v.OK || strings.Contains(v.Error, "PRIVATE") {
		t.Fatal("raw native error escaped", err)
	}
}
func TestDiagnosticAgentStartClientExactRequestAndLostReplyNoReplay(t *testing.T) {
	for _, kind := range []string{"valid", "apply_valid", "apply_plan", "parent", "agent", "scope", "mode", "lost_reply"} {
		t.Run(kind, func(t *testing.T) {
			q := protocol.DiagnosticMaintenanceRequest{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: "preview", Scope: "origin", ParentID: "record", AgentID: "worker", Workspace: "/registered/origin", FeedbackWorkspace: "/registered/feedback"}
			previewRaw := agentStartWireFixture()
			var preview protocol.Response
			if err := json.Unmarshal(previewRaw, &preview); err != nil {
				t.Fatal(err)
			}
			original := *preview.DiagnosticAgentStart
			switch kind {
			case "parent":
				q.ParentID = "other"
			case "agent":
				q.AgentID = "other"
			case "scope":
				q.Scope, q.Workspace = "feedback", q.FeedbackWorkspace
			case "mode", "lost_reply", "apply_valid", "apply_plan":
				q.Mode, q.PlanID = "apply", strings.Repeat("a", 64)
			}
			dir, err := os.MkdirTemp("", "asc-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "s")
			listener, err := net.Listen("unix", path)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan error, 1)
			calls := 0
			go func() {
				c, err := listener.Accept()
				if err != nil {
					done <- err
					return
				}
				defer c.Close()
				var req protocol.Request
				if err := json.NewDecoder(c).Decode(&req); err != nil {
					done <- err
					return
				}
				calls++
				if req.Method != "diagnostics-maintenance" || req.Agent != nil || req.Maintenance == nil || *req.Maintenance != q {
					done <- os.ErrInvalid
					return
				}
				if kind != "lost_reply" {
					raw := previewRaw
					if kind == "apply_valid" || kind == "apply_plan" {
						var reply protocol.Response
						if err = json.Unmarshal(raw, &reply); err != nil {
							done <- err
							return
						}
						v := reply.DiagnosticAgentStart
						v.Mode, v.OperationID, v.DispatchEvidence, v.ResourceRefreshPending, v.Outcome = "apply", "operation", "native_start_callback_entered_not_process_outcome", true, "native_handler_returned_unverified"
						if kind == "apply_plan" {
							v.PlanID = strings.Repeat("b", 64)
						}
						raw, err = json.Marshal(reply)
						if err != nil {
							done <- err
							return
						}
					}
					_, err = c.Write(append(raw, '\n'))
				}
				done <- err
			}()
			var v protocol.Response
			if q.Mode == "apply" {
				v, err = ApplyDiagnosticAgentStart(path, q, original, time.Second)
			} else {
				v, err = MaintainDiagnostics(path, q, time.Second)
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			valid := kind == "valid" || kind == "apply_valid"
			if valid != (err == nil) || calls != 1 || !valid && v.DiagnosticAgentStart != nil {
				t.Fatal("request mismatch or lost reply became success/replay", err, calls)
			}
			if kind == "lost_reply" {
				if err := listener.(*net.UnixListener).SetDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
					t.Fatal(err)
				}
				unexpected, err := listener.Accept()
				if err == nil {
					unexpected.Close()
					t.Fatal("lost reply automatically replayed")
				}
				if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
					t.Fatal(err)
				}
			}
		})
	}
}
