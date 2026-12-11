package client

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/protocol"
)

func TestDiagnosticAgentStartGenericApplyRequiresOriginalPreviewBeforeSocketIO(t *testing.T) {
	for _, entry := range []string{"maintenance", "request"} {
		t.Run(entry, func(t *testing.T) {
			q := protocol.DiagnosticMaintenanceRequest{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: "apply", Scope: "origin", ParentID: "record", AgentID: "worker", Workspace: "/registered/origin", FeedbackWorkspace: "/registered/feedback", PlanID: strings.Repeat("a", 64)}
			dir, err := os.MkdirTemp("", "asb-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "s")
			listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			if err = listener.SetDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			done := make(chan bool, 1)
			go func() {
				c, e := listener.Accept()
				if e != nil {
					if timeout, ok := e.(net.Error); !ok || !timeout.Timeout() {
						t.Error(e)
					}
					done <- false
					return
				}
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(time.Second))
				var sent protocol.Request
				if json.NewDecoder(c).Decode(&sent) == nil {
					var reply protocol.Response
					_ = json.Unmarshal(agentStartWireFixture(), &reply)
					v := reply.DiagnosticAgentStart
					v.Mode, v.OperationID, v.DispatchEvidence, v.ResourceRefreshPending, v.Outcome = "apply", "operation", "native_start_callback_entered_not_process_outcome", true, "native_handler_returned_unverified"
					_ = json.NewEncoder(c).Encode(reply)
				}
				done <- true
			}()
			var got protocol.Response
			if entry == "maintenance" {
				got, err = MaintainDiagnostics(path, q, time.Second)
			} else {
				got, err = CallRequest(path, protocol.Request{Method: "diagnostics-maintenance", Maintenance: &q})
			}
			contacted := <-done
			if err == nil || contacted || got.OK || got.DiagnosticAgentStart != nil || !strings.Contains(err.Error(), "no request sent") {
				t.Fatal("generic startup apply accepted plan-only authority or contacted peer", contacted, err)
			}
		})
	}
}

func agentStartBindingFixture(t *testing.T) (protocol.DiagnosticMaintenanceRequest, protocol.DiagnosticAgentStart) {
	t.Helper()
	var response protocol.Response
	if err := json.Unmarshal(agentStartWireFixture(), &response); err != nil {
		t.Fatal(err)
	}
	return protocol.DiagnosticMaintenanceRequest{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: "apply", Scope: "origin", ParentID: "record", AgentID: "worker", Workspace: "/registered/origin", FeedbackWorkspace: "/registered/feedback", PlanID: response.DiagnosticAgentStart.PlanID}, *response.DiagnosticAgentStart
}

func TestDiagnosticAgentStartApplyRejectsInvalidOriginalBeforeSocketIO(t *testing.T) {
	for _, kind := range []string{"zero", "expired", "extended", "apply_view", "plan", "parent", "agent", "scope", "schema", "limits", "observed", "running", "dispatched", "operation", "mode", "request_operation", "request_mode", "request_schema", "request_path", "effects"} {
		t.Run(kind, func(t *testing.T) {
			q, original := agentStartBindingFixture(t)
			switch kind {
			case "zero":
				original = protocol.DiagnosticAgentStart{}
			case "expired":
				original.ExpiresAt = time.Now().Add(-time.Second).UTC().Format(time.RFC3339Nano)
			case "extended":
				original.ExpiresAt = time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)
			case "apply_view":
				original.Mode = "apply"
			case "plan":
				original.PlanID = strings.Repeat("b", 64)
			case "parent":
				original.RecordID = "PRIVATE"
			case "agent":
				original.AgentID = "other"
			case "scope":
				original.Scope = "feedback"
			case "schema":
				original.Schema--
			case "limits":
				original.Limitations[0] = "PRIVATE"
			case "observed":
				original.Observation.Registration = "original_preserved"
			case "running":
				original.RunningBefore = true
			case "dispatched":
				original.DispatchEvidence = "native_start_callback_entered_not_process_outcome"
			case "operation":
				original.OperationID = "PRIVATE"
			case "mode":
				original.Mode = "unknown"
			case "request_operation":
				q.Operation = "agent_stop"
			case "request_mode":
				q.Mode = "preview"
			case "request_schema":
				q.Schema--
			case "effects":
				original.Effects = protocol.DiagnosticAgentStartEffects{}
			case "request_path":
				q.Workspace = "PRIVATE/relative"
			}
			dir, err := os.MkdirTemp("", "asi-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "s")
			listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			got, err := ApplyDiagnosticAgentStart(path, q, original, 50*time.Millisecond)
			if err == nil || got.OK || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") || !strings.Contains(err.Error(), "no request sent") {
				t.Fatal("invalid original not refused safely", err)
			}
			if err = listener.SetDeadline(time.Now().Add(10 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			c, err := listener.Accept()
			if err == nil {
				c.Close()
				t.Fatal("invalid original contacted peer")
			}
			if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
				t.Fatal(err)
			}
		})
	}
}

func TestDiagnosticAgentStartApplyBindsOriginalCaptureNotHandlerOutcome(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		for _, kind := range []string{"valid", "record", "task", "feedback", "workspace", "expiry_shortened", "expiry_extended", "revision", "desired", "handler_error", "cancelled", "observed_desired", "observed_original", "no_listener", "registry_observed", "registry_after_error", "listener_directory_observed", "listener_directory_after_error", "note_link_observed", "note_link_after_error", "worktree_directories_observed", "worktree_directories_after_error", "refusal", "effects"} {
			t.Run(scope+"/"+kind, func(t *testing.T) {
				q, original := agentStartBindingFixture(t)
				q.Scope, original.Scope = scope, scope
				if scope == "feedback" {
					q.Workspace, original.ScopeWorkspaceID, original.AgentWorkspaceID = q.FeedbackWorkspace, original.FeedbackWorkspaceID, original.FeedbackWorkspaceID
				}
				if scope == "installation" {
					q.Workspace, original.ScopeWorkspaceID = "", ""
				}
				if kind == "record" {
					q.ParentID = "7"
				}
				if kind == "note_link_observed" || kind == "note_link_after_error" {
					original.Effects.Note = "retain"
				}
				if kind == "worktree_directories_observed" || kind == "worktree_directories_after_error" {
					original.Effects.Worktrees = 2
				}
				applied := original
				applied.Mode, applied.OperationID, applied.DispatchEvidence, applied.ResourceRefreshPending, applied.Outcome = "apply", "operation", "native_start_callback_entered_not_process_outcome", true, "native_handler_returned_unverified"
				valid := true
				switch kind {
				case "record":
					applied.RecordID = "PRIVATE"
					valid = false
				case "task":
					applied.TaskID++
					valid = false
				case "feedback":
					applied.FeedbackWorkspaceID = "other"
					if scope == "feedback" {
						applied.ScopeWorkspaceID, applied.AgentWorkspaceID = "other", "other"
					}
					valid = false
				case "workspace":
					applied.AgentWorkspaceID = "other"
					if scope != "installation" {
						applied.ScopeWorkspaceID = "other"
					}
					if scope == "feedback" {
						applied.FeedbackWorkspaceID = "other"
					}
					valid = false
				case "expiry_shortened", "expiry_extended":
					at, _ := time.Parse(time.RFC3339Nano, applied.ExpiresAt)
					if kind == "expiry_shortened" {
						at = at.Add(-time.Second)
					} else {
						at = at.Add(time.Second)
					}
					applied.ExpiresAt = at.UTC().Format(time.RFC3339Nano)
					valid = false
				case "revision":
					applied.Revision++
					valid = false
				case "desired":
					applied.DesiredBefore = !applied.DesiredBefore
					valid = false
				case "effects":
					applied.Effects.Note = "retain"
					valid = false
				case "handler_error":
					applied.Problem, applied.Outcome = "native_error", "unverified_may_be_partial"
				case "cancelled":
					applied.Problem, applied.Outcome = "cancelled_or_timed_out", "unverified_may_be_partial"
				case "observed_desired", "observed_original", "no_listener", "registry_observed", "registry_after_error", "listener_directory_observed", "listener_directory_after_error", "note_link_observed", "note_link_after_error", "worktree_directories_observed", "worktree_directories_after_error":
					applied.Observation = protocol.DiagnosticAgentStartObservation{Evidence: "bounded_native_start_reads", Registration: "matching_desired_definition", Runner: "matching_listener_present", RunnerLog: "accepted_created_log_present", SharedDirectory: "unknown", Registry: "unknown", ListenerDirectory: "unknown", NoteLink: "unknown", WorktreeDirectories: "unknown", SandboxRuntime: "unknown", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano)}
					if kind == "observed_original" {
						applied.Problem, applied.Outcome, applied.Observation.Registration = "native_error", "unverified_may_be_partial", "original_preserved"
					}
					if kind == "registry_observed" || kind == "registry_after_error" {
						applied.Observation.Registry = "planned_final_registry_record_present"
						applied.Observation.Runner = "unknown"
						if kind == "registry_after_error" {
							applied.Problem, applied.Outcome = "native_error", "unverified_may_be_partial"
						}
					}
					if kind == "listener_directory_observed" || kind == "listener_directory_after_error" {
						applied.Observation.ListenerDirectory = "listener_directory_present"
						applied.Observation.Runner = "unknown"
						if kind == "listener_directory_after_error" {
							applied.Problem, applied.Outcome = "native_error", "unverified_may_be_partial"
						}
					}
					if kind == "note_link_observed" || kind == "note_link_after_error" {
						applied.Observation.NoteLink = "planned_note_link_and_regular_target_present"
						applied.Observation.Runner = "unknown"
						if kind == "note_link_after_error" {
							applied.Problem, applied.Outcome = "native_error", "unverified_may_be_partial"
						}
					}
					if kind == "worktree_directories_observed" || kind == "worktree_directories_after_error" {
						applied.Observation.WorktreeDirectories = "planned_worktree_directories_present"
						applied.Observation.Runner = "unknown"
						if kind == "worktree_directories_after_error" {
							applied.Problem, applied.Outcome = "native_error", "unverified_may_be_partial"
						}
					}
					if kind == "no_listener" {
						applied.Observation.Runner = "no_listener_and_no_live_observed_owner"
					}
				}
				if !protocol.ValidDiagnosticAgentStart(applied, q) {
					t.Fatal("fixture must pass exact-request validation independently of original binding")
				}
				dir, err := os.MkdirTemp("", "aso-")
				if err != nil {
					t.Fatal(err)
				}
				defer os.RemoveAll(dir)
				path := filepath.Join(dir, "s")
				listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
				if err != nil {
					t.Fatal(err)
				}
				defer listener.Close()
				done := make(chan error, 1)
				go func() {
					// Obtain the original through the same bounded preview client first.
					for _, mode := range []string{"preview", "apply"} {
						c, e := listener.Accept()
						if e != nil {
							done <- e
							return
						}
						_ = c.SetDeadline(time.Now().Add(time.Second))
						var request protocol.Request
						e = json.NewDecoder(c).Decode(&request)
						expected := q
						if mode == "preview" {
							expected.Mode, expected.PlanID = "preview", ""
						}
						if e == nil && (request.Method != "diagnostics-maintenance" || request.Maintenance == nil || *request.Maintenance != expected) {
							e = os.ErrInvalid
						}
						if e == nil {
							reply := protocol.Response{OK: true, DiagnosticAgentStart: &applied}
							if mode == "preview" {
								reply.DiagnosticAgentStart = &original
							} else if kind == "refusal" {
								reply = protocol.Response{Error: "PRIVATE"}
							}
							e = json.NewEncoder(c).Encode(reply)
						}
						c.Close()
						if e != nil {
							done <- e
							return
						}
					}
					done <- nil
				}()
				previewQ := q
				previewQ.Mode, previewQ.PlanID = "preview", ""
				preview, err := MaintainDiagnostics(path, previewQ, time.Second)
				if err != nil || preview.DiagnosticAgentStart == nil {
					t.Fatal("original preview refused", err)
				}
				got, err := ApplyDiagnosticAgentStart(path, q, *preview.DiagnosticAgentStart, time.Second)
				if e := <-done; e != nil {
					t.Fatal(e)
				}
				if valid != (err == nil) || !valid && (got.OK || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") || !strings.Contains(err.Error(), "do not replay")) {
					t.Fatal("capture drift accepted or handler outcome mistaken for capture", err)
				}
				if kind == "refusal" {
					if got.OK || got.DiagnosticAgentStart != nil || strings.Contains(got.Error, "PRIVATE") {
						t.Fatal("private refusal escaped")
					}
				} else if valid && (got.DiagnosticAgentStart == nil || got.DiagnosticAgentStart.Outcome != applied.Outcome || got.DiagnosticAgentStart.Observation != applied.Observation) {
					t.Fatal("handler/independent observations changed")
				}
			})
		}
	}
}

func TestDiagnosticAgentStartCaptureBindingDoesNotRevalidateExpiredPreviewAfterReply(t *testing.T) {
	q, original := agentStartBindingFixture(t)
	original.ExpiresAt = time.Now().Add(-time.Second).UTC().Format(time.RFC3339Nano)
	applied := original
	applied.Mode, applied.OperationID, applied.DispatchEvidence, applied.ResourceRefreshPending, applied.Outcome = "apply", "operation", "native_start_callback_entered_not_process_outcome", true, "native_handler_returned_unverified"
	if !protocol.ValidDiagnosticAgentStart(applied, q) || !sameDiagnosticAgentStartCapture(applied, original) {
		t.Fatal("late response discarded original binding")
	}
	// This cannot authorize sending: the preflight still rejects expired originals.
	previewQ := q
	previewQ.Mode, previewQ.PlanID = "preview", ""
	if protocol.ValidDiagnosticAgentStart(original, previewQ) {
		t.Fatal("expired preview admitted")
	}
}

func TestDiagnosticAgentStartApplySocketDeadlineCannotExtendOriginalExpiry(t *testing.T) {
	for _, timeout := range []time.Duration{0, -time.Second, time.Second, 20 * time.Millisecond} {
		t.Run(timeout.String(), func(t *testing.T) {
			q, original := agentStartBindingFixture(t)
			original.ExpiresAt = time.Now().Add(150 * time.Millisecond).UTC().Format(time.RFC3339Nano)
			dir, err := os.MkdirTemp("", "ast-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "s")
			listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan error, 1)
			go func() {
				c, e := listener.Accept()
				if e != nil {
					done <- e
					return
				}
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(time.Second))
				var request protocol.Request
				if e = json.NewDecoder(c).Decode(&request); e == nil {
					if request.Maintenance == nil || *request.Maintenance != q {
						e = os.ErrInvalid
					} else {
						var b [1]byte
						_, e = c.Read(b[:]) // No reply: client must close on its original budget.
						if e == io.EOF {
							e = nil
						}
					}
				}
				done <- e
			}()
			start := time.Now()
			got, err := ApplyDiagnosticAgentStart(path, q, original, timeout)
			if err == nil || got.OK || got.DiagnosticAgentStart != nil || !strings.Contains(err.Error(), "do not replay") || time.Since(start) > 700*time.Millisecond {
				t.Fatal("socket wait outlived original budget or became success", err)
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			if err = listener.SetDeadline(time.Now().Add(10 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			c, err := listener.Accept()
			if err == nil {
				c.Close()
				t.Fatal("timeout replayed")
			}
			if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
				t.Fatal(err)
			}
		})
	}
}
