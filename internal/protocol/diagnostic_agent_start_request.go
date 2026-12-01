package protocol

import (
	"encoding/hex"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidDiagnosticAgentStartRequest validates only the complete typed request,
// without filesystem reads, registration lookup, admission or consent. Both the
// private daemon adapter and outgoing client use it before provider/socket I/O.
// A canonical path is still only a selector: the daemon must independently bind
// its exact current registration and task/agent reference. Public start stays off.
func ValidDiagnosticAgentStartRequest(q DiagnosticMaintenanceRequest) bool {
	text := func(s string, max int) bool {
		return s != "" && len(s) <= max && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
	}
	path := func(s string) bool { return text(s, 4096) && filepath.IsAbs(s) && filepath.Clean(s) == s }
	if q.Schema != DiagnosticsVersion || q.Operation != "agent_start" || !diagnosticAgentStartID.MatchString(q.AgentID) || !text(q.ParentID, 512) || strings.TrimSpace(q.ParentID) == "" || !path(q.FeedbackWorkspace) {
		return false
	}
	switch q.Scope {
	case "installation":
		if q.Workspace != "" {
			return false
		}
	case "feedback":
		if !path(q.Workspace) || q.Workspace != q.FeedbackWorkspace {
			return false
		}
	case "origin":
		if !path(q.Workspace) {
			return false
		}
	default:
		return false
	}
	switch q.Mode {
	case "preview":
		return q.PlanID == ""
	case "apply":
		if len(q.PlanID) != 64 || q.PlanID != strings.ToLower(q.PlanID) {
			return false
		}
		_, err := hex.DecodeString(q.PlanID)
		return err == nil
	default:
		return false
	}
}
