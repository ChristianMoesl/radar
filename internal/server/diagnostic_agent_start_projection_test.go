package server

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestDiagnosticAgentStartFiniteProjectionKeepsPrivateEffectsAndDispatchSeparate(t *testing.T) {
	for _, kind := range []string{"preview", "partial", "observed_after_error", "handler_returned", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			s, _, provider, w, q, _, pending := startAdapterFixture(t, "origin")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "handler_returned" || kind == "cancelled" {
				provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
					wrapped := startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes(), suppress: kind == "handler_returned"}
					if kind == "cancelled" {
						wrapped.after = cancel
					}
					return wrapped
				}
			}
			v := mustStartPreview(t, s, q)
			request := q
			if kind != "preview" {
				request = startApply(q, v)
				var err error
				v, err = s.applyDiagnosticAgentStart(ctx, request, "worker", allowDiagnosticStart)
				if err != nil || !v.dispatched || !*pending || w.effects != 1 {
					t.Fatal("native partial fixture failed", err)
				}
				if kind == "observed_after_error" {
					v.observation = integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationDesired, Runner: integration.AgentStartRunnerPresent}
				}
			}
			captures, effects, prepares := w.captures, w.effects, provider.prepares
			view, err := projectDiagnosticAgentStart(v, request)
			if err != nil || !protocol.ValidDiagnosticAgentStart(view, request) || view.RunningBefore || view.DesiredBefore != v.desired {
				t.Fatal("valid finite projection lost", err)
			}
			if kind == "preview" {
				if view.DispatchEvidence != "not_dispatched" || view.Outcome != "not_attempted" || view.Observation != protocol.UnknownDiagnosticAgentStartObservation() {
					t.Fatal("capture inferred dispatch/outcome")
				}
			} else if kind == "handler_returned" {
				if view.Problem != "none" || view.Outcome != "native_handler_returned_unverified" || view.Observation.Registration != "original_preserved" {
					t.Fatal("handler status inferred resource success")
				}
			} else if kind == "cancelled" {
				if view.Problem != "cancelled_or_timed_out" || view.Outcome != "unverified_may_be_partial" || view.Observation != protocol.UnknownDiagnosticAgentStartObservation() {
					t.Fatal("cancelled dispatch certified observation")
				}
			} else if view.Problem != "native_error" || view.Outcome != "unverified_may_be_partial" {
				t.Fatal("observation replaced handler failure")
			}
			if kind == "observed_after_error" && view.Observation.Registration != "matching_desired_definition" {
				t.Fatal("independent observation lost")
			}
			again, err := projectDiagnosticAgentStart(v, request)
			if err != nil || !reflect.DeepEqual(view, again) || w.captures != captures || w.effects != effects || provider.prepares != prepares {
				t.Fatal("inspection renewed or executed admission", err)
			}
			raw, _ := json.Marshal(protocol.Response{OK: true, DiagnosticAgentStart: &view})
			for _, private := range []string{w.binding.Path, "/private/registry", "private-recipe", "PRIVATE", "after_setup", "SetupScheduled"} {
				if strings.Contains(string(raw), private) {
					t.Fatal("private effect payload escaped finite projection")
				}
			}
		})
	}
}
func TestDiagnosticAgentStartFiniteProjectionExactNativeScopes(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		t.Run(scope, func(t *testing.T) {
			target := scope
			if scope == "installation" {
				target = "other"
			}
			s, _, _, _, q, _, _ := startAdapterFixture(t, target)
			q.Scope = scope
			if scope == "feedback" {
				q.Workspace = q.FeedbackWorkspace
			}
			if scope == "installation" {
				q.Workspace = ""
			}
			v := mustStartPreview(t, s, q)
			view, err := projectDiagnosticAgentStart(v, q)
			if err != nil || view.Scope != scope || view.AgentWorkspaceID != target || (view.ScopeWorkspaceID == "") != (scope == "installation") {
				t.Fatal("native scope not preserved", err)
			}
			request := startApply(q, v)
			v, err = s.applyDiagnosticAgentStart(context.Background(), request, "worker", allowDiagnosticStart)
			if err != nil {
				t.Fatal(err)
			}
			view, err = projectDiagnosticAgentStart(v, request)
			if err != nil || view.Scope != scope || view.AgentWorkspaceID != target || !view.ResourceRefreshPending {
				t.Fatal("dispatch scope not preserved", err)
			}
		})
	}
}
func TestDiagnosticAgentStartFiniteProjectionRejectsUnboundOrOverclaimedFacts(t *testing.T) {
	s, _, _, _, q, _, _ := startAdapterFixture(t, "origin")
	original := mustStartPreview(t, s, q)
	for _, kind := range []string{"scope", "record", "agent", "task", "workspace", "expiry", "problem", "apply_without_dispatch", "private_observation", "preview_observation"} {
		t.Run(kind, func(t *testing.T) {
			v, request := original, q
			// Use the exact record selector here. A numeric task selector is also
			// valid, but cannot independently attest the returned record string.
			request.ParentID = original.record
			switch kind {
			case "scope":
				v.scope = "installation"
			case "record":
				v.record = "other"
			case "agent":
				v.agent = "other"
			case "task":
				v.taskID = 0
			case "workspace":
				v.workspace = ""
			case "expiry":
				v.expiresAt = time.Now().Add(-time.Second).UTC().Format(time.RFC3339Nano)
			case "problem":
				v.problem = "PRIVATE"
			case "apply_without_dispatch":
				v.mode, request.Mode, request.PlanID = "apply", "apply", v.planID
			case "private_observation":
				v.mode, request.Mode, request.PlanID, v.dispatched = "apply", "apply", v.planID, true
				v.operationID = "operation"
				v.outcome, v.problem = "unverified_may_be_partial", "native_error"
				v.observation = integration.AgentStartObservation{ObservedAt: time.Now(), Runner: "PRIVATE"}
			case "preview_observation":
				// The projection withholds non-dispatched observations, never turning
				// preview/native metadata into an independently observed outcome.
				v.observation = integration.AgentStartObservation{ObservedAt: time.Now(), Runner: integration.AgentStartRunnerPresent}
			}
			got, err := projectDiagnosticAgentStart(v, request)
			if kind == "preview_observation" {
				if err != nil || got.Observation != protocol.UnknownDiagnosticAgentStartObservation() {
					t.Fatal("preview observation leaked")
				}
				return
			}
			if err == nil || got.Schema != 0 || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("unbound/overclaimed projection accepted or leaked", err)
			}
		})
	}
}
