package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestDiagnosticAgentStartRegistryObservationRemainsNativeOnly(t *testing.T) {
	for _, fact := range []integration.AgentStartRegistryState{integration.AgentStartRegistryUnknown, integration.AgentStartRegistryFinalPresent, "/PRIVATE/registry.json"} {
		t.Run(string(fact), func(t *testing.T) {
			o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent, Registry: fact}
			want := o
			want.Registry = integration.AgentStartRegistryUnknown
			if projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second)) != want {
				t.Fatal("native-only registry fact survived or erased independent evidence")
			}
			for _, scope := range []string{"origin", "feedback", "installation"} {
				t.Run(scope, func(t *testing.T) {
					target := scope
					if scope == "installation" {
						target = "other"
					}
					s, _, provider, _, q, _, _ := startAdapterFixture(t, target)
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
					if err != nil || !v.dispatched || v.observation.Registry != integration.AgentStartRegistryUnknown || v.observation.Registration != integration.AgentStartRegistrationOriginal {
						t.Fatal("native-only registry observation leaked or erased staged independent facts", err)
					}
					got, err := projectDiagnosticAgentStart(v, request)
					if err != nil || !protocol.ValidDiagnosticAgentStart(got, request) || got.Problem != "native_error" || got.Outcome != "unverified_may_be_partial" {
						t.Fatal("native-only fact altered handler status or staged contract", err)
					}
					raw, _ := json.Marshal(got)
					if strings.Contains(string(raw), "planned_final_registry_record_present") || strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), `"registry":`) || len(s.cleanupPlans) != 0 {
						t.Fatal("native-only registry data escaped or admission was restored")
					}
				})
			}
		})
	}
}
