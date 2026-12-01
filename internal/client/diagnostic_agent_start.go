package client

import (
	"errors"

	"radar/internal/protocol"
)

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
