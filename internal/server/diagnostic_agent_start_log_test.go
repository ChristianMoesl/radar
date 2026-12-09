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

func TestDiagnosticAgentStartLogObservationPrivateProjectionAndScopes(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		for _, log := range []integration.AgentStartRunnerLogState{integration.AgentStartRunnerLogUnknown, integration.AgentStartRunnerLogOriginal, integration.AgentStartRunnerLogCreated, integration.AgentStartRunnerLogAbsent, "PRIVATE"} {
			t.Run(scope+"/"+string(log), func(t *testing.T) {
				target := scope
				if scope == "installation" {
					target = "other"
				}
				s, _, provider, w, q, _, pending := startAdapterFixture(t, target)
				q.Scope = scope
				if scope == "feedback" {
					q.Workspace = q.FeedbackWorkspace
				}
				if scope == "installation" {
					q.Workspace = ""
				}
				v := mustStartPreview(t, s, q)
				request := startApply(q, v)
				v, err := s.applyDiagnosticAgentStart(context.Background(), request, "worker", allowDiagnosticStart)
				if err != nil || !v.dispatched || v.problem != "native_error" || !*pending {
					t.Fatal("native failure fixture failed", err)
				}
				o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerUnknown, RunnerLog: log}
				if log == "PRIVATE" {
					if projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second)) != (integration.AgentStartObservation{}) {
						t.Fatal("private log enum escaped provider sanitization")
					}
				}
				v.observation = o
				if log == integration.AgentStartRunnerLogOriginal {
					declaration, _ := v.runner.Declaration()
					declaration.LogExists = true
					v.runner, err = integration.NewAgentStartRunnerPreview(declaration)
					if err != nil {
						t.Fatal(err)
					}
				}
				captures, effects, prepares := w.captures, w.effects, provider.prepares
				view, err := projectDiagnosticAgentStart(v, request)
				if log == "PRIVATE" {
					if err == nil || !reflect.DeepEqual(view, protocol.DiagnosticAgentStart{}) || strings.Contains(err.Error(), "PRIVATE") {
						t.Fatal("private log projection accepted or echoed", err)
					}
				} else {
					want := string(log)
					if want == "" {
						want = "unknown"
					}
					if err != nil || !protocol.ValidDiagnosticAgentStart(view, request) || view.Observation.RunnerLog != want || view.Observation.Registration != "original_preserved" || view.Problem != "native_error" || view.Outcome != "unverified_may_be_partial" {
						t.Fatal("log fact rewrote handler status or erased independent evidence", view, err)
					}
					raw, _ := json.Marshal(view)
					if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), w.binding.Path) {
						t.Fatal("private log payload escaped")
					}
				}
				if w.captures != captures || w.effects != effects || provider.prepares != prepares || len(s.cleanupPlans) != 0 {
					t.Fatal("log projection performed I/O or restored consumed authority")
				}
			})
		}
	}
}
