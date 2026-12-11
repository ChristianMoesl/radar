package workspace

import (
	"context"
	"errors"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

type runtimeObservationDeadlineRunner struct {
	*recreationRunner
	check func(context.Context)
}

func (r runtimeObservationDeadlineRunner) Run(ctx context.Context, cwd, executable string, args ...string) (string, error) {
	if executable == "sbx" && len(args) > 0 && args[0] == "ls" {
		r.check(ctx)
	}
	return r.recreationRunner.Run(ctx, cwd, executable, args...)
}

func TestAgentWorkspaceStartOriginalSandboxRuntimeObservation(t *testing.T) {
	for _, kind := range []string{"stable", "resume", "native_error", "unattempted", "panic", "cancelled", "expired", "busy", "create_policy", "recreate_policy", "local", "replacement", "missing", "renamed", "duplicate_id", "duplicate_name", "stopped", "unknown_status", "invalid_original", "cancel_during_read", "expire_during_read", "caller_deadline", "absolute_deadline"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r := workspaceStartPlanFixture(t)
			name := req.Expected.Sandbox
			if kind == "resume" {
				actual := r.live[name]
				actual.Status = "stopped"
				r.live[name] = actual
			}
			p := mustWorkspaceStartPlan(t, options, req, r)
			before := len(r.calls)
			if e := p.ObserveSandboxRuntime(context.Background()); e.SameFor(name, e) || len(r.calls) != before {
				t.Fatal("capture/consumption alone acquired evidence")
			}
			if kind != "unattempted" {
				func() {
					if kind == "panic" {
						defer func() {
							if recover() == nil {
								t.Error("native panic suppressed")
							}
						}()
					}
					_, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
						calls := len(r.calls)
						e := p.ObserveSandboxRuntime(context.Background())
						if e.SameFor(name, e) || len(r.calls) != calls {
							t.Fatal("in-flight acquisition crossed native-return gate")
						}
						if kind == "panic" {
							panic("PRIVATE-native-panic")
						}
						if kind == "native_error" {
							return errors.New("PRIVATE-native-error")
						}
						return nil
					})
					if (err != nil) != (kind == "native_error") {
						t.Fatal("native fixture outcome", err)
					}
				}()
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var readCtx context.Context = ctx
			switch kind {
			case "cancelled":
				cancel()
			case "expired":
				p.capture.expires = time.Now().Add(-time.Second)
			case "busy":
				p.capture.mu.Lock()
				defer p.capture.mu.Unlock()
			case "create_policy":
				p.capture.sandbox.Effect = integration.AgentStartSandboxCreate
			case "recreate_policy":
				p.capture.sandbox.Effect = integration.AgentStartSandboxRecreate
			case "local":
				p.capture.binding.Mode = "local"
			case "replacement":
				a := r.live[name]
				a.ID = "PRIVATE-replacement"
				r.live[name] = a
			case "missing":
				delete(r.live, name)
			case "renamed":
				a := r.live[name]
				delete(r.live, name)
				a.Name = "renamed"
				r.live[a.Name] = a
			case "duplicate_id":
				a := r.live[name]
				a.Name = "other"
				r.live[a.Name] = a
			case "duplicate_name":
				a := r.live[name]
				a.ID = "other"
				r.live["other-key"] = a
			case "stopped", "unknown_status":
				a := r.live[name]
				a.Status = "stopped"
				if kind == "unknown_status" {
					a.Status = "PRIVATE-unknown"
				}
				r.live[name] = a
			case "invalid_original":
				p.capture.native.plan.startupSandbox.ID = ""
			case "caller_deadline":
				var done context.CancelFunc
				readCtx, done = context.WithDeadline(ctx, time.Now().Add(time.Second))
				defer done()
			case "absolute_deadline":
				readCtx = delayedRepositoryPolicyDeadline{Context: ctx, deadline: time.Now().Add(-time.Second)}
			}
			r.beforeRun = func(args []string) {
				if args[0] == "ls" {
					if kind == "cancel_during_read" {
						cancel()
					}
					if kind == "expire_during_read" {
						p.capture.expires = time.Now().Add(-time.Second)
					}
				}
			}
			p.capture.runner = runtimeObservationDeadlineRunner{recreationRunner: r, check: func(probe context.Context) {
				d, ok := probe.Deadline()
				if !ok || d.After(time.Now().Add(2*time.Second)) || d.After(p.capture.expires) {
					t.Fatal("provider read renewed original/two-second deadline")
				}
				if kind == "caller_deadline" && d.After(time.Now().Add(time.Second)) {
					t.Fatal("provider read renewed caller deadline")
				}
			}}
			effects := workspaceStartEffects(r)
			calls := len(r.calls)
			got := p.ObserveSandboxRuntime(readCtx)
			valid := kind == "stable" || kind == "resume" || kind == "native_error" || kind == "caller_deadline"
			if got.SameFor(name, got) != valid {
				t.Fatal("original running lifetime misclassified", kind)
			}
			assertWorkspaceStartNoEffects(t, r, effects)
			for _, call := range r.calls[calls:] {
				if call.name != "sbx" || len(call.args) != 2 || call.args[0] != "ls" || call.args[1] != "--json" {
					t.Fatal("observation dispatched an effect or private provider read")
				}
			}
			if kind == "unattempted" || kind == "panic" || kind == "cancelled" || kind == "expired" || kind == "busy" || kind == "create_policy" || kind == "recreate_policy" || kind == "local" || kind == "invalid_original" || kind == "absolute_deadline" {
				if len(r.calls) != calls {
					t.Fatal("unavailable evidence performed provider I/O")
				}
			}
		})
	}
	var zero agentWorkspaceStartPlan
	e := zero.ObserveSandboxRuntime(context.Background())
	if e.SameFor("", e) {
		t.Fatal("zero plan fabricated evidence")
	}
}
