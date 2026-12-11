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

func TestDiagnosticAgentStartRetainsRegistryFact(t *testing.T) {
	o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent, Registry: integration.AgentStartRegistryFinalPresent}
	if projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second)) != o {
		t.Fatal("finite independently observed registry fact was discarded")
	}
}

func TestDiagnosticAgentStartUnknownRegistryKeepsIndependentFacts(t *testing.T) {
	o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent}
	if projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second)) != o {
		t.Fatal("unknown registry fact erased independent evidence")
	}
}

func TestDiagnosticAgentStartRegistryFiniteProjectionAndScopes(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		for _, fact := range []integration.AgentStartRegistryState{integration.AgentStartRegistryUnknown, integration.AgentStartRegistryFinalPresent, "/PRIVATE/registry.json"} {
			t.Run(scope+"/"+string(fact), func(t *testing.T) {
				target := scope
				if scope == "installation" {
					target = "other"
				}
				s, _, provider, w, q, _, _ := startAdapterFixture(t, target)
				q.Scope = scope
				if scope == "feedback" {
					q.Workspace = q.FeedbackWorkspace
				} else if scope == "installation" {
					q.Workspace = ""
				}
				provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
					return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes(), inspect: func(o integration.AgentStartObservation) integration.AgentStartObservation {
						o.Registry = fact
						return o
					}}
				}
				v := mustStartPreview(t, s, q)
				request := startApply(q, v)
				v, err := s.applyDiagnosticAgentStart(context.Background(), request, "worker", allowDiagnosticStart)
				if err != nil || !v.dispatched {
					t.Fatal("native partial failure fixture failed", err)
				}
				if fact == "/PRIVATE/registry.json" {
					if v.observation != (integration.AgentStartObservation{}) {
						t.Fatal("private provider observation survived actual adapter admission")
					}
				} else if v.observation.Registry != fact || v.observation.Registration != integration.AgentStartRegistrationOriginal {
					t.Fatal("actual adapter dropped finite independently observed evidence")
				}
				o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent, Registry: fact}
				captured := projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second))
				if fact == "/PRIVATE/registry.json" {
					if captured != (integration.AgentStartObservation{}) {
						t.Fatal("private provider value survived retention")
					}
				} else if captured != o {
					t.Fatal("valid finite native fact was erased")
				}
				v.observation = o
				captures, effects, prepares := w.captures, w.effects, provider.prepares
				got, err := projectDiagnosticAgentStart(v, request)
				if fact == "/PRIVATE/registry.json" {
					if err == nil || !reflect.DeepEqual(got, protocol.DiagnosticAgentStart{}) || strings.Contains(err.Error(), "PRIVATE") {
						t.Fatal("private projection accepted or echoed", err)
					}
				} else {
					want := string(fact)
					if want == "" {
						want = "unknown"
					}
					observationJSON, _ := json.Marshal(got.Observation)
					var projected map[string]any
					_ = json.Unmarshal(observationJSON, &projected)
					if err != nil || !protocol.ValidDiagnosticAgentStart(got, request) || projected["registry"] != want || got.Observation.Registration != "original_preserved" || got.Problem != "native_error" || got.Outcome != "unverified_may_be_partial" {
						t.Fatal("resource fact replaced handler outcome or independent evidence", got, err)
					}
					raw, _ := json.Marshal(got)
					if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), w.binding.Path) {
						t.Fatal("private registry payload escaped")
					}
				}
				if w.captures != captures || w.effects != effects || provider.prepares != prepares || len(s.cleanupPlans) != 0 {
					t.Fatal("projection performed I/O or restored authority")
				}
			})
		}
	}
}
