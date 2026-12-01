package client

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"time"

	"radar/internal/protocol"
)

func Call(socketPath string, method string) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: method})
}

func CreateTask(socketPath, title string) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-create", TaskMutation: &protocol.TaskMutation{Title: title}})
}

func CompleteTask(socketPath string, taskID int) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-done", TaskMutation: &protocol.TaskMutation{TaskID: taskID}})
}

func ReopenTask(socketPath string, taskID int) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-reopen", TaskMutation: &protocol.TaskMutation{TaskID: taskID}})
}

func MuteTask(socketPath string, taskID int) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-mute", TaskMutation: &protocol.TaskMutation{TaskID: taskID}})
}

func UnmuteTask(socketPath string, taskID int) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-unmute", TaskMutation: &protocol.TaskMutation{TaskID: taskID}})
}

func SetTaskPriority(socketPath string, taskID int, priority string) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-priority", TaskMutation: &protocol.TaskMutation{TaskID: taskID, Priority: priority}})
}

func PreviewTaskDeletion(socketPath string, taskID int) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-delete-preview", TaskID: taskID})
}

func DeleteTask(socketPath string, preview protocol.TaskDeletionPreview) (protocol.Response, error) {
	return CallRequest(socketPath, protocol.Request{Method: "task-delete", TaskDeletion: &preview})
}

// CallWithTimeout bounds the entire request, including waiting for the daemon.
func CallWithTimeout(socketPath, method string, timeout time.Duration) (protocol.Response, error) {
	return callRequest(socketPath, protocol.Request{Method: method}, timeout)
}

// ReportResourceMutation acknowledges completed or possibly partial local
// changes. It never asks the daemon to execute or replay the reported action.
func ReportResourceMutation(socketPath string, target protocol.ResourceMutation) (protocol.Response, error) {
	return callRequest(socketPath, protocol.Request{Method: "resources-mutated", ResourceMutation: &target}, time.Second)
}

// MaintainDiagnostics uses only the dedicated typed maintenance RPC. It never
// starts the daemon, retries an ambiguous apply, or invokes ordinary refresh/GC.
func MaintainDiagnostics(socketPath string, req protocol.DiagnosticMaintenanceRequest, timeout time.Duration) (protocol.Response, error) {
	return callRequest(socketPath, protocol.Request{Method: "diagnostics-maintenance", Maintenance: &req}, timeout)
}

func CallRequest(socketPath string, req protocol.Request) (protocol.Response, error) {
	return callRequest(socketPath, req, 0)
}

func callRequest(socketPath string, req protocol.Request, timeout time.Duration) (protocol.Response, error) {
	return callRequestWithAgentStartPreview(socketPath, req, timeout, nil)
}

func callRequestWithAgentStartPreview(socketPath string, req protocol.Request, timeout time.Duration, original *protocol.DiagnosticAgentStart) (protocol.Response, error) {
	agentStart := req.Method == "diagnostics-maintenance" && req.Maintenance != nil && req.Maintenance.Operation == "agent_start"
	if agentStart && (req != (protocol.Request{Method: "diagnostics-maintenance", Maintenance: req.Maintenance}) || !protocol.ValidDiagnosticAgentStartRequest(*req.Maintenance)) {
		return protocol.Response{}, errors.New("exact canonical startup request required; no request sent")
	}
	var startupExpiry time.Time
	if agentStart && req.Maintenance.Mode == "apply" {
		previewRequest := *req.Maintenance
		previewRequest.Mode, previewRequest.PlanID = "preview", ""
		if original == nil || original.PlanID != req.Maintenance.PlanID || !protocol.ValidDiagnosticAgentStart(*original, previewRequest) {
			return protocol.Response{}, errors.New("original valid unexpired startup preview required; no request sent")
		}
		retained := *original
		retained.Limitations = append([]string(nil), original.Limitations...)
		original = &retained
		startupExpiry, _ = time.Parse(time.RFC3339Nano, original.ExpiresAt)
		remaining := time.Until(startupExpiry)
		if remaining <= 0 {
			return protocol.Response{}, errors.New("original startup preview expired; no request sent")
		}
		if timeout <= 0 || timeout > remaining {
			timeout = remaining
		}
	}
	deadline := time.Now().Add(timeout)
	if !startupExpiry.IsZero() && startupExpiry.Before(deadline) {
		deadline = startupExpiry
	}
	dialTimeout := 500 * time.Millisecond
	if timeout > 0 {
		dialTimeout = min(dialTimeout, timeout)
	}
	conn, err := net.DialTimeout("unix", socketPath, dialTimeout)
	if err != nil {
		return protocol.Response{}, err
	}
	defer conn.Close()
	if timeout > 0 {
		if err := conn.SetDeadline(deadline); err != nil {
			return protocol.Response{}, err
		}
	}

	if !startupExpiry.IsZero() && !time.Now().Before(startupExpiry) {
		return protocol.Response{}, errors.New("original startup preview expired; no request sent")
	}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		if !startupExpiry.IsZero() {
			return protocol.Response{}, errors.New("native agent-start request write failed; outcome may be partial or unknown, do not replay")
		}
		return protocol.Response{}, err
	}

	agentRemove := req.Method == "diagnostics-maintenance" && req.Maintenance != nil && req.Maintenance.Operation == "agent_remove"
	agentStop := req.Method == "diagnostics-maintenance" && req.Maintenance != nil && req.Maintenance.Operation == "agent_stop"
	cleanup := req.Method == "diagnostics-maintenance" && req.Maintenance != nil && req.Maintenance.Operation == "cleanup"
	expiry := req.Method == "diagnostics-maintenance" && req.Maintenance != nil && req.Maintenance.Operation == "expire"
	retirement := req.Method == "diagnostics-maintenance" && req.Maintenance != nil && req.Maintenance.Operation == "retire"
	recreation := req.Method == "diagnostics-maintenance" && req.Maintenance != nil && req.Maintenance.Operation == "recreate"
	var reader io.Reader = conn
	if cleanup || recreation || retirement || expiry || agentStop || agentRemove || agentStart {
		reader = io.LimitReader(conn, 36*1024+1)
	}
	line, err := bufio.NewReader(reader).ReadBytes('\n')
	if err != nil {
		if !startupExpiry.IsZero() {
			return protocol.Response{}, errors.New("native agent-start reply unavailable; outcome may be partial or unknown, do not replay")
		}
		return protocol.Response{}, err
	}

	if agentStart {
		response, err := decodeDiagnosticAgentStart(line)
		if err == nil && response.OK && (response.DiagnosticAgentStart == nil || !protocol.ValidDiagnosticAgentStart(*response.DiagnosticAgentStart, *req.Maintenance)) {
			return protocol.Response{}, errors.New("native agent-start response does not match exact request; outcome may be partial or unknown, do not replay")
		}
		if err == nil && response.OK && original != nil && !sameDiagnosticAgentStartCapture(*response.DiagnosticAgentStart, *original) {
			return protocol.Response{}, errors.New("native agent-start response does not match original preview; outcome may be partial or unknown, do not replay")
		}
		return response, err
	}
	if agentRemove {
		response, err := decodeDiagnosticAgentRemove(line)
		if err == nil && response.OK && (response.DiagnosticAgentRemove == nil || !protocol.ValidDiagnosticAgentRemove(*response.DiagnosticAgentRemove, *req.Maintenance)) {
			return protocol.Response{}, errors.New("native agent-removal response does not match exact request; outcome may be partial or unknown, do not replay")
		}
		return response, err
	}
	if agentStop {
		response, err := decodeDiagnosticAgentStop(line)
		if err == nil && response.OK && (response.DiagnosticAgentStop == nil || !protocol.ValidDiagnosticAgentStop(*response.DiagnosticAgentStop, *req.Maintenance)) {
			return protocol.Response{}, errors.New("native agent-stop response does not match exact request; outcome may be unknown, do not replay")
		}
		return response, err
	}
	if expiry {
		response, err := decodeDiagnosticExpiry(line)
		if err == nil && response.OK && (response.DiagnosticExpiry == nil || !protocol.ValidDiagnosticExpiry(*response.DiagnosticExpiry, *req.Maintenance)) {
			return protocol.Response{}, errors.New("native expiry response does not match exact request; outcome may be unknown, do not replay")
		}
		return response, err
	}
	if retirement {
		response, err := decodeDiagnosticRetirement(line)
		if err == nil && response.OK && (response.DiagnosticRetirement == nil || !protocol.ValidDiagnosticRetirement(*response.DiagnosticRetirement, *req.Maintenance)) {
			return protocol.Response{}, errors.New("native retirement response does not match exact request; outcome may be unknown, do not replay")
		}
		return response, err
	}
	if recreation {
		response, err := decodeDiagnosticRecreation(line)
		if err == nil && response.OK && (response.DiagnosticRecreation == nil || !protocol.ValidDiagnosticRecreation(*response.DiagnosticRecreation, *req.Maintenance)) {
			return protocol.Response{}, errors.New("native recreation response does not match exact request; outcome may be unknown, do not replay")
		}
		return response, err
	}
	if cleanup {
		response, err := decodeDiagnosticCleanup(line)
		if err == nil && response.OK && (response.DiagnosticCleanup == nil || !protocol.ValidDiagnosticCleanup(*response.DiagnosticCleanup, *req.Maintenance)) {
			return protocol.Response{}, errors.New("native manual cleanup response does not match exact request; outcome may be unknown, do not replay")
		}
		return response, err
	}
	var res protocol.Response
	if err := json.Unmarshal(line, &res); err != nil {
		return protocol.Response{}, err
	}
	return res, nil
}

// ProbeDiagnostics explicitly requests a bounded registered runtime observation.
// It never starts the daemon or falls back to a general command endpoint.
func ProbeDiagnostics(socketPath string, request protocol.DiagnosticsRequest, timeout time.Duration) (protocol.Response, error) {
	return callRequest(socketPath, protocol.Request{Method: "diagnostics-probe", Diagnostics: &request}, timeout)
}

// InspectDiagnostics reads cached state/registration or the fixed daemon-process
// configuration allowlist for overview, without daemon startup or provider calls.
func InspectDiagnostics(socketPath string, request protocol.DiagnosticsRequest, timeout time.Duration) (protocol.Response, error) {
	return callRequest(socketPath, protocol.Request{Method: "diagnostics", Diagnostics: &request}, timeout)
}
