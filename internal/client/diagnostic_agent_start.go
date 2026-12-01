package client

import (
	"errors"
	"reflect"
	"time"

	"radar/internal/protocol"
)

// ApplyDiagnosticAgentStart is the only client apply path: it requires the
// original complete preview, not just its plan ID. This is response binding,
// never effect disclosure or fresh user consent. Public daemon startup remains
// unsupported. No retry, replan or fallback is performed, even after a lost reply.
func ApplyDiagnosticAgentStart(socketPath string, req protocol.DiagnosticMaintenanceRequest, original protocol.DiagnosticAgentStart, timeout time.Duration) (protocol.Response, error) {
	if req.Operation != "agent_start" || req.Mode != "apply" {
		return protocol.Response{}, errors.New("exact startup apply request required; no request sent")
	}
	return callRequestWithAgentStartPreview(socketPath, protocol.Request{Method: "diagnostics-maintenance", Maintenance: &req}, timeout, &original)
}

// Compare all captured fields, including future additions, while allowing only
// the finite dispatch/handler/independent-observation fields to change. Validate
// the live preview before sending, not again after a potentially late reply.
func sameDiagnosticAgentStartCapture(applied, original protocol.DiagnosticAgentStart) bool {
	applied.Mode = original.Mode
	applied.DispatchEvidence = original.DispatchEvidence
	applied.Problem = original.Problem
	applied.Outcome = original.Outcome
	applied.OperationID = original.OperationID
	applied.ResourceRefreshPending = original.ResourceRefreshPending
	applied.Observation = original.Observation
	return reflect.DeepEqual(applied, original)
}

func decodeDiagnosticAgentStart(raw []byte) (protocol.Response, error) {
	fail := func() (protocol.Response, error) {
		return protocol.Response{}, errors.New("invalid native agent-start response; outcome may be unknown, do not replay or automatically retry")
	}
	var wire struct {
		OK    bool                           `json:"ok"`
		Error string                         `json:"error,omitempty"`
		Start *protocol.DiagnosticAgentStart `json:"diagnostic_agent_start,omitempty"`
	}
	if !decodeDiagnosticProjection(raw, &wire) || wire.OK != (wire.Start != nil) || wire.OK && wire.Error != "" || !wire.OK && wire.Error == "" {
		return fail()
	}
	if wire.Start != nil {
		v := wire.Start
		q := protocol.DiagnosticMaintenanceRequest{Schema: protocol.DiagnosticsVersion, Operation: "agent_start", Mode: v.Mode, Scope: v.Scope, ParentID: v.RecordID, AgentID: v.AgentID}
		if q.Mode == "apply" {
			q.PlanID = v.PlanID
		}
		if !protocol.ValidDiagnosticAgentStart(*v, q) {
			return fail()
		}
	}
	if !wire.OK {
		wire.Error = "native agent startup unavailable or changed; outcome may be unknown, do not replay or automatically retry"
	}
	return protocol.Response{OK: wire.OK, Error: wire.Error, DiagnosticAgentStart: wire.Start}, nil
}
