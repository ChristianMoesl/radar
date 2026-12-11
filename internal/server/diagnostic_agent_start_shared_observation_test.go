package server

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestDiagnosticAgentStartRetainsSharedDirectoryFact(t *testing.T) {
	o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent, SharedDirectory: integration.AgentStartSharedDirectoryPresent}
	if projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second)) != o {
		t.Fatal("finite independently observed shared-directory fact was discarded")
	}
}

func TestDiagnosticAgentStartUnknownSharedDirectoryKeepsIndependentFacts(t *testing.T) {
	o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent}
	if projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second)) != o {
		t.Fatal("unknown shared-directory fact erased independent evidence")
	}
}

func TestDiagnosticAgentStartSharedDirectoryFiniteProjectionAndScopes(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		for _, fact := range []integration.AgentStartSharedDirectoryState{integration.AgentStartSharedDirectoryUnknown, integration.AgentStartSharedDirectoryPresent, "/PRIVATE/shared/path"} {
			t.Run(scope+"/"+string(fact), func(t *testing.T) {
				target := scope
				if scope == "installation" {
					target = "other"
				}
				s, groups, provider, w, q, file, _ := startAdapterFixture(t, target)
				q.Scope = scope
				if scope == "feedback" {
					q.Workspace = q.FeedbackWorkspace
				} else if scope == "installation" {
					q.Workspace = ""
				}
				configureStartAdapterSandbox(t, s, groups, w, file)
				w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
				path := filepath.Join("/private/exchange", workspacegroup.SharedDirectoryParent, workspacegroup.ID(w.binding.Path))
				var err error
				w.sharedDirectory, err = integration.NewAgentStartSharedDirectoryPreview(w.binding.Path, path)
				if err != nil {
					t.Fatal(err)
				}
				provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
					return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes(), inspect: func(o integration.AgentStartObservation) integration.AgentStartObservation {
						o.SharedDirectory = fact
						return o
					}}
				}
				v := mustStartPreview(t, s, q)
				request := startApply(q, v)
				v, err = s.applyDiagnosticAgentStart(context.Background(), request, "worker", allowDiagnosticStart)
				if err != nil || !v.dispatched {
					t.Fatal("native partial failure fixture failed", err)
				}
				if fact == "/PRIVATE/shared/path" {
					if v.observation != (integration.AgentStartObservation{}) {
						t.Fatal("private provider observation survived actual adapter admission")
					}
				} else if v.observation.SharedDirectory != fact || v.observation.Registration != integration.AgentStartRegistrationOriginal {
					t.Fatal("actual adapter dropped finite independently observed evidence")
				}
				o := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent, SharedDirectory: fact}
				captured := projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second))
				if fact == "/PRIVATE/shared/path" {
					if captured != (integration.AgentStartObservation{}) {
						t.Fatal("private provider value survived retention")
					}
				} else if captured != o {
					t.Fatal("valid finite native fact was erased")
				}
				v.observation = o
				captures, effects, prepares := w.captures, w.effects, provider.prepares
				got, err := projectDiagnosticAgentStart(v, request)
				if fact == "/PRIVATE/shared/path" {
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
					if err != nil || !protocol.ValidDiagnosticAgentStart(got, request) || projected["shared_directory"] != want || got.Observation.Registration != "original_preserved" || got.Problem != "native_error" || got.Outcome != "unverified_may_be_partial" {
						t.Fatal("resource fact replaced handler outcome or independent evidence", got, err)
					}
					raw, _ := json.Marshal(got)
					if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), path) || strings.Contains(string(raw), w.binding.Path) {
						t.Fatal("private shared-directory payload escaped")
					}
				}
				if w.captures != captures || w.effects != effects || provider.prepares != prepares || len(s.cleanupPlans) != 0 {
					t.Fatal("projection performed I/O or restored authority")
				}
			})
		}
	}
}
