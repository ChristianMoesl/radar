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

func TestDiagnosticAgentStartClientRefusesMalformedRequestBeforeSocketIO(t *testing.T) {
	for _, kind := range []string{"missing_feedback", "relative_scope", "unclean_scope", "feedback_mismatch", "installation_selector", "mixed_envelope", "schema", "preview_plan", "apply_plan", "control_parent"} {
		t.Run(kind, func(t *testing.T) {
			q := protocol.DiagnosticMaintenanceRequest{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: "preview", Scope: "origin", ParentID: "record", AgentID: "worker", Workspace: "/registered/origin", FeedbackWorkspace: "/registered/feedback"}
			request := protocol.Request{Method: "diagnostics-maintenance", Maintenance: &q}
			switch kind {
			case "missing_feedback":
				q.FeedbackWorkspace = ""
			case "relative_scope":
				q.Workspace = "PRIVATE/relative"
			case "unclean_scope":
				q.Workspace = "/PRIVATE/../registered/origin"
			case "feedback_mismatch":
				q.Scope = "feedback"
			case "installation_selector":
				q.Scope = "installation"
			case "mixed_envelope":
				request.TaskID = 7
			case "schema":
				q.Schema--
			case "preview_plan":
				q.PlanID = strings.Repeat("a", 64)
			case "apply_plan":
				q.Mode, q.PlanID = "apply", "PRIVATE"
			case "control_parent":
				q.ParentID = "PRIVATE\nrecord"
			}
			dir, err := os.MkdirTemp("", "asq-")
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
						t.Error("no-I/O check did not reach its accept deadline", e)
					}
					done <- false
					return
				}
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(time.Second))
				var sent protocol.Request
				if json.NewDecoder(c).Decode(&sent) == nil {
					_, _ = c.Write(append(agentStartWireFixture(), '\n'))
				}
				done <- true
			}()
			got, err := CallRequest(path, request)
			contacted := <-done
			if err == nil || contacted || got.OK || got.DiagnosticAgentStart != nil || strings.Contains(err.Error(), "PRIVATE") || !strings.Contains(err.Error(), "no request sent") {
				t.Fatal("malformed startup request reached peer or became success", contacted, err)
			}
		})
	}
}
