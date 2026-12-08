package server

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"radar/internal/collector"
	"radar/internal/protocol"
)

// Model the interval between an absolute deadline and asynchronous timer
// notification. Err/Done remain live; no production timeout is shortened or slept.
// These callbacks are synchronous with the request, not concurrent clock writes.
type refreshAbsoluteDeadlineContext struct {
	context.Context
	deadline func() time.Time
}

func (c refreshAbsoluteDeadlineContext) Deadline() (time.Time, bool) { return c.deadline(), true }

func TestDiagnosticRefreshAbsoluteDeadlineRefusesAdmission(t *testing.T) {
	for _, phase := range []string{"entry", "targets", "publication"} {
		for _, mode := range []string{"preview_empty", "preview_prior", "apply"} {
			if phase == "publication" && mode == "apply" {
				continue // Apply publication follows accepted work, tested separately below.
			}
			t.Run(phase+"/"+mode, func(t *testing.T) {
				source := &refreshAdmissionSource{refreshFixtureSource: refreshFixtureSource{name: "one"}}
				s, store := refreshFixture(t, source)
				request := refreshRequest("preview", "")
				if mode != "preview_empty" {
					preview := mustRefreshPreview(t, s)
					if mode == "apply" {
						request = refreshRequest("apply", preview.PlanID)
					}
				}
				old, revision := s.refreshPlan, store.Revision()
				var oldView protocol.DiagnosticMaintenance
				if old != nil {
					oldView = copyRefreshView(old.view)
				}
				at := time.Now().Add(5 * time.Second)
				expire := func() { at = time.Now().Add(-time.Second) }
				ctx := refreshAbsoluteDeadlineContext{Context: context.Background(), deadline: func() time.Time { return at }}
				if phase == "entry" {
					expire()
				}
				source.onDescriptor = func() {
					if phase == "targets" {
						expire()
					}
				}
				if phase == "publication" {
					s.SetResourcePublication(nil, func() protocol.Response { expire(); return protocol.Response{} })
				}
				calls := 0
				s.SetDiagnosticRefresh(func(context.Context) (collector.Result, error) { calls++; return collector.Result{}, nil })
				view, err := s.maintainDiagnostics(ctx, request)
				if ctx.Err() != nil || at.After(time.Now()) {
					t.Fatal("fixture did not model an expired deadline before timer notification")
				}
				if err == nil || view.PlanID != "" || view.OperationID != "" || calls != 0 || source.calls.Load() != 0 {
					t.Error("expired absolute deadline admitted preview/collection", err, calls)
				}
				if s.refreshPlan != old || old != nil && (old.consumed || !reflect.DeepEqual(old.view, oldView)) {
					t.Error("expired admission superseded or consumed the original plan")
				}
				_, _, operations, _ := store.OperationInspectionSnapshot()
				if len(operations) != 0 || store.Revision() != revision {
					t.Error("expired admission created operation/state effects")
				}
				if !s.maintenanceMu.TryLock() {
					t.Fatal("expired admission leaked maintenance serialization")
				}
				s.maintenanceMu.Unlock()
			})
		}
	}
}

func TestDiagnosticRefreshAbsoluteDeadlineBeforeNativeAdapter(t *testing.T) {
	s, store := refreshFixture(t, &refreshFixtureSource{name: "one"})
	preview := mustRefreshPreview(t, s)
	live, expired := time.Now().Add(5*time.Second), time.Now().Add(-time.Second)
	ctx := refreshAbsoluteDeadlineContext{Context: context.Background(), deadline: func() time.Time {
		if s.refreshPlan.consumed {
			return expired // Accepted operation exists before native execution context creation.
		}
		return live
	}}
	calls := 0
	s.SetDiagnosticRefresh(func(context.Context) (collector.Result, error) { calls++; return collector.Result{}, nil })
	view, err := s.maintainDiagnostics(ctx, refreshRequest("apply", preview.PlanID))
	if err != nil || view.Problem != "cancelled_or_timed_out" || view.Status != "returned" || view.Counts.Unverified != 1 || calls != 0 || !s.refreshPlan.consumed {
		t.Fatal("expired accepted execution invoked adapter or lost its consumed/unknown result", view, err, calls)
	}
	again, err := s.maintainDiagnostics(context.Background(), refreshRequest("apply", preview.PlanID))
	if err != nil || !reflect.DeepEqual(again, view) || calls != 0 {
		t.Fatal("expired accepted operation replayed collection or changed its retained result", err, calls)
	}
	_, _, operations, _ := store.OperationInspectionSnapshot()
	if len(operations) != 1 || operations[0].Status != "failed" || operations[0].FinishedAt == "" {
		t.Fatal("accepted expired operation was rolled back or certified successful", operations)
	}
}

func TestDiagnosticRefreshAbsoluteDeadlineAtReturnedOutcome(t *testing.T) {
	for _, phase := range []string{"native_return", "publication_return", "live_control"} {
		t.Run(phase, func(t *testing.T) {
			s, store := refreshFixture(t, &refreshFixtureSource{name: "one"})
			preview := mustRefreshPreview(t, s)
			at := time.Now().Add(5 * time.Second)
			ctx := refreshAbsoluteDeadlineContext{Context: context.Background(), deadline: func() time.Time { return at }}
			calls := 0
			s.SetDiagnosticRefresh(func(context.Context) (collector.Result, error) {
				calls++
				if phase == "native_return" {
					at = time.Now().Add(-time.Second)
				}
				return collector.Result{Attempts: map[string]protocol.DiagnosticCollectionAttempt{"one": {Outcome: "complete"}}}, nil
			})
			s.SetResourcePublication(nil, func() protocol.Response {
				if phase == "publication_return" {
					at = time.Now().Add(-time.Second)
				}
				return protocol.Response{ResourceRefreshPending: true}
			})
			view, err := s.maintainDiagnostics(ctx, refreshRequest("apply", preview.PlanID))
			wantProblem, wantStatus := "cancelled_or_timed_out", "partial"
			if phase == "live_control" {
				wantProblem, wantStatus = "none", "succeeded"
			}
			if err != nil || ctx.Err() != nil || view.Problem != wantProblem || view.Counts.Complete != 1 || !view.ResourceRefreshPending || calls != 1 {
				t.Fatal("late deadline certified success or discarded independent returned collection/publication facts", view, err, calls)
			}
			again, err := s.maintainDiagnostics(context.Background(), refreshRequest("apply", preview.PlanID))
			if err != nil || !reflect.DeepEqual(again, view) || calls != 1 {
				t.Fatal("late deadline renewed/replayed consumed collection", err, calls)
			}
			_, _, operations, _ := store.OperationInspectionSnapshot()
			if len(operations) != 1 || operations[0].Status != wantStatus || operations[0].FinishedAt == "" {
				t.Fatal("managed operation disagrees with returned deadline evidence", operations)
			}
			raw, err := json.Marshal(view)
			if err != nil || strings.Contains(string(raw), "private-provider") {
				t.Fatal("deadline result disclosed private provider evidence", err)
			}
		})
	}
}
