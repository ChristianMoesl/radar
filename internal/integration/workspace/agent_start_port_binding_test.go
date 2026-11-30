package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// A logical host/sandbox pair and generic "replace" change do not bind the
// original address/protocol exposure. The shipped port executor runs unchanged.
type startupPortBindingRunner struct {
	*recreationRunner
	state      portStateRunner
	beforeRead func()
	readError  bool
}

func (r *startupPortBindingRunner) Run(ctx context.Context, cwd, name string, args ...string) (string, error) {
	if name == "sbx" && len(args) >= 3 && args[0] == "ports" {
		if args[2] == "--json" {
			if r.beforeRead != nil {
				r.beforeRead()
			}
			if r.readError {
				return "", errors.New("PRIVATE port provider response")
			}
		}
		return r.state.Run(ctx, cwd, name, args...)
	}
	return r.recreationRunner.Run(ctx, cwd, name, args...)
}
func TestAgentWorkspaceStartPortBindingOriginalExposureDrift(t *testing.T) {
	for _, kind := range []string{"stable", "address_changed", "protocol_changed"} {
		t.Run(kind, func(t *testing.T) {
			options, req, base := workspaceStartPlanFixture(t)
			port := workspacegroup.SandboxPort{HostPort: 3000, SandboxPort: 8080}
			if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
				for i := range reg.Workspaces {
					if reg.Workspaces[i].ID == req.Expected.ID {
						reg.Workspaces[i].Sandbox.Ports = []workspacegroup.SandboxPort{port}
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			r := &startupPortBindingRunner{recreationRunner: base, state: portStateRunner{bindings: []sandboxPortBinding{{Port: port, HostIP: "::1", Protocol: "tcp6"}}}}
			p := mustWorkspaceStartPlan(t, options, req, r)
			if kind == "address_changed" {
				r.state.bindings[0].HostIP = "::"
			}
			if kind == "protocol_changed" {
				r.state.bindings[0].Protocol = "udp6"
			}
			effects := workspaceStartEffects(base)
			completed := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if kind == "stable" {
				if err != nil || completed != 1 || binding != *req.Expected || len(r.state.commands) != 2 {
					t.Fatal("unchanged original port reconciliation failed", err)
				}
			} else {
				if err == nil || completed != 0 || binding != (protocol.AgentWorkspaceBinding{}) || len(r.state.commands) != 0 {
					t.Fatal("changed original address/protocol admitted port mutation", err, r.state.commands)
				}
				assertWorkspaceStartNoEffects(t, base, effects)
			}
			commands := len(r.state.commands)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { return nil })
			if len(r.state.commands) != commands {
				t.Fatal("port drift refusal restored authority")
			}
		})
	}
}

func TestAgentWorkspaceStartPortBindingCaptureAndLateReadDrift(t *testing.T) {
	for _, phase := range []string{"capture", "before_native_effects"} {
		t.Run(phase, func(t *testing.T) {
			options, req, base := workspaceStartPlanFixture(t)
			r := &startupPortBindingRunner{recreationRunner: base, state: portStateRunner{bindings: []sandboxPortBinding{{Port: workspacegroup.SandboxPort{HostPort: 3000, SandboxPort: 8080}, HostIP: "::1", Protocol: "tcp6"}}}}
			var p agentWorkspaceStartPlan
			if phase == "before_native_effects" {
				p = mustWorkspaceStartPlan(t, options, req, r)
			}
			reads := 0
			r.beforeRead = func() {
				reads++
				if reads == 2 {
					r.state.bindings[0].HostIP = "::"
				}
			}
			before := workspaceStartEffects(base)
			if phase == "capture" {
				got, err := captureAgentWorkspaceStart(context.Background(), r, func() (CreateOptions, error) { return *options, nil }, req)
				if err == nil || got != nil || err.Error() != agentWorkspaceStartUnavailable().Error() {
					t.Fatal("capture refreshed original exposure", err)
				}
			} else {
				requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
					t.Fatal("late drift completed")
					return nil
				})
			}
			if reads < 2 || len(r.state.commands) != 0 {
				t.Fatal("missing independent original port comparison/effects on refusal")
			}
			assertWorkspaceStartNoEffects(t, base, before)
		})
	}
}
func TestAgentWorkspaceStartPortBindingIndependentRead(t *testing.T) {
	for _, kind := range []string{"stable", "reordered", "address", "protocol", "missing", "extra", "duplicate", "unsafe_address", "unknown_protocol", "read_error", "cancelled", "absolute_expired", "cancel_during_read", "lifetime_during_read", "unknown_expected"} {
		t.Run(kind, func(t *testing.T) {
			options, req, base := workspaceStartPlanFixture(t)
			first := sandboxPortBinding{Port: workspacegroup.SandboxPort{HostPort: 3000, SandboxPort: 8080}, HostIP: "::1", Protocol: "tcp6"}
			second := first
			second.HostIP = "127.0.0.1"
			second.Protocol = "tcp4"
			r := &startupPortBindingRunner{recreationRunner: base, state: portStateRunner{bindings: []sandboxPortBinding{first, second}}}
			p := mustWorkspaceStartPlan(t, options, req, r)
			plan := p.capture.native.plan
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var readCtx context.Context = ctx
			switch kind {
			case "reordered":
				r.state.bindings[0], r.state.bindings[1] = r.state.bindings[1], r.state.bindings[0]
			case "address":
				r.state.bindings[0].HostIP = "::"
			case "protocol":
				r.state.bindings[0].Protocol = "udp6"
			case "missing":
				r.state.bindings = r.state.bindings[:1]
			case "extra":
				extra := first
				extra.Port.HostPort = 3001
				r.state.bindings = append(r.state.bindings, extra)
			case "duplicate":
				r.state.bindings = append(r.state.bindings, first)
			case "unsafe_address":
				r.state.bindings[0].HostIP = "PRIVATE-address"
			case "unknown_protocol":
				r.state.bindings[0].Protocol = "PRIVATE-protocol"
			case "read_error":
				r.readError = true
			case "cancelled":
				cancel()
			case "absolute_expired":
				readCtx = delayedRepositoryPolicyDeadline{Context: ctx, deadline: time.Now().Add(-time.Second)}
			case "cancel_during_read":
				r.beforeRead = cancel
			case "lifetime_during_read":
				r.beforeRead = func() {
					runtime := base.live[req.Expected.Sandbox]
					runtime.ID = "private-replacement"
					base.live[req.Expected.Sandbox] = runtime
				}
			case "unknown_expected":
				plan.startupPorts.Known = false
			}
			before := workspaceStartEffects(base)
			if got := workspaceStartPortsCurrent(readCtx, r, plan); got != (kind == "stable" || kind == "reordered") {
				t.Fatal("unsafe exposure admitted", kind, got)
			}
			assertWorkspaceStartNoEffects(t, base, before)
			if len(r.state.commands) != 0 {
				t.Fatal("observation mutated ports")
			}
			for _, v := range []any{p, plan, integrationPlan(plan)} {
				raw, err := json.Marshal(v)
				if err != nil || strings.Contains(string(raw), "::1") || strings.Contains(string(raw), "tcp6") {
					t.Fatal("original raw exposure serialized", err, string(raw))
				}
			}
		})
	}
}
func TestAgentWorkspaceStartPortBindingFiniteCopiedEvidence(t *testing.T) {
	row := sandboxPortBinding{Port: workspacegroup.SandboxPort{HostPort: 3000, SandboxPort: 8080}, HostIP: "::1", Protocol: "tcp6"}
	input := []sandboxPortBinding{row}
	snapshot := captureWorkspaceStartPorts(sandboxObservation{portBindingsKnown: true, portBindings: input})
	input[0].HostIP = "::"
	if !snapshot.Known || len(snapshot.Bindings) != 1 || snapshot.Bindings[0] != row {
		t.Fatal("caller backing changed original evidence")
	}
	for _, rows := range [][]sandboxPortBinding{{{Port: row.Port, HostIP: "not-an-ip", Protocol: "tcp6"}}, {{Port: row.Port, HostIP: "fe80::1%private", Protocol: "tcp6"}}, {{Port: row.Port, HostIP: "::1", Protocol: "private"}}, {row, row}, make([]sandboxPortBinding, 4097)} {
		if evidence := captureWorkspaceStartPorts(sandboxObservation{portBindingsKnown: true, portBindings: rows}); evidence.Known {
			t.Fatal("unsafe/ambiguous/oversized evidence known")
		}
	}
	if captureWorkspaceStartPorts(sandboxObservation{}).Known {
		t.Fatal("missing observation became known empty")
	}
	for _, sandbox := range []bool{false, true} {
		options, req, base := agentWorkspaceFixture(t)
		options.Sandbox = sandbox
		binding, _, err := prepareAgentWorkspace(context.Background(), base, options, req, true)
		if err != nil {
			t.Fatal(err)
		}
		req.Expected, req.Path = &binding, binding.Path
		if sandbox {
			delete(base.live, binding.Sandbox)
		}
		p := mustWorkspaceStartPlan(t, &options, req, base)
		plan := p.capture.native.plan
		if !plan.startupPorts.Known || len(plan.startupPorts.Bindings) != 0 || !workspaceStartPortsCurrent(context.Background(), base, plan) {
			t.Fatal("known empty original local/absent exposure lost")
		}
	}
}
