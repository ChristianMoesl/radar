package server

import (
	"context"
	"reflect"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestDiagnosticAgentStartSharedDirectoryObservationRemainsNativeOnly(t *testing.T) {
	s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
	v := mustStartPreview(t, s, q)
	request := startApply(q, v)
	v, err := s.applyDiagnosticAgentStart(context.Background(), request, "worker", allowDiagnosticStart)
	if err != nil || !v.dispatched {
		t.Fatal("native partial failure fixture failed", err)
	}
	before := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationOriginal, Runner: integration.AgentStartRunnerAbsent}
	v.observation = before
	want, err := projectDiagnosticAgentStart(v, request)
	if err != nil || !protocol.ValidDiagnosticAgentStart(want, request) {
		t.Fatal("existing staged observation failed", err)
	}
	captures, effects, prepares := w.captures, w.effects, provider.prepares
	for _, fact := range []integration.AgentStartSharedDirectoryState{integration.AgentStartSharedDirectoryUnknown, integration.AgentStartSharedDirectoryPresent, "/PRIVATE/shared/path"} {
		t.Run(string(fact), func(t *testing.T) {
			o := before
			o.SharedDirectory = fact
			if projectAgentStartObservation(o, time.Now().Add(-time.Second), time.Now().Add(time.Second)) != before {
				t.Fatal("native-only fact entered staged retention or erased existing evidence")
			}
			v.observation = o
			got, err := projectDiagnosticAgentStart(v, request)
			if err != nil || !reflect.DeepEqual(got, want) || w.captures != captures || w.effects != effects || provider.prepares != prepares {
				t.Fatal("pure staged projection leaked native field or performed I/O", err)
			}
		})
	}
}
