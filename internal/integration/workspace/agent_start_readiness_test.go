package workspace

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentWorkspaceStartReadinessOriginalNativeInvocation(t *testing.T) {
	for _, kind := range []string{"retain", "resume", "create", "recreate", "failure", "none"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r := workspaceStartPlanFixture(t)
			argv := []string{"private-ready", "", " spaced argument ", "repeat", "repeat", "--flag", "$(not a shell)"}
			if kind == "none" {
				argv = nil
			}
			if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
				reg.Workspaces[0].Sandbox.ReadyCommand = argv
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			actual := r.live[req.Expected.Sandbox]
			switch kind {
			case "resume":
				actual.Status = "stopped"
				r.live[actual.Name] = actual
			case "create":
				delete(r.live, actual.Name)
			case "recreate":
				actual.Workspaces = append(actual.Workspaces, "/fixture/changed")
				r.live[actual.Name] = actual
			case "failure":
				r.failReady = actual.Name
			}
			before := workspaceStartEffects(r)
			p := mustWorkspaceStartPlan(t, options, req, r)
			view := p.ReadinessPreview()
			assertWorkspaceStartNoEffects(t, r, before)
			if !view.ValidFor(*req.Expected) || view.Count() != len(argv) || p.RetainedBytes() < view.RetainedBytes() {
				t.Fatal("lost original readiness")
			}
			if len(argv) > 0 && (view.Sandbox != req.Expected.Sandbox || view.Path != req.Expected.Path || view.Timeout != sandboxReadyTimeout) {
				t.Fatal("wrong native invocation target/timeout")
			}
			raw, _ := json.Marshal(view)
			if string(raw) != "{}" {
				t.Fatal("private readiness serialized")
			}
			calls, completed := len(r.calls), 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if kind == "failure" {
				if err == nil || binding != (protocol.AgentWorkspaceBinding{}) || completed != 0 {
					t.Fatal("failed readiness completed startup")
				}
			} else if err != nil || completed != 1 || binding != *req.Expected {
				t.Fatal("native preparation failed", err)
			}
			checks := 0
			for _, c := range r.calls[calls:] {
				if c.name != "sbx" || len(c.args) < 5 || c.args[0] != "exec" || c.args[1] != "--workdir" {
					continue
				}
				// Existing post-preparation runtime resumption uses its fixed
				// `true` probe; it is not the optional configured readiness.
				if len(c.args) == 5 && c.args[4] == "true" {
					continue
				}
				checks++
				want := append([]string{"exec", "--workdir", view.Path, view.Sandbox}, argv...)
				if !reflect.DeepEqual(c.args, want) || c.cwd != view.Path {
					t.Fatal("disclosure differs from native command", c.args, want)
				}
			}
			wantChecks := 1
			if len(argv) == 0 {
				wantChecks = 0
			}
			if checks != wantChecks || p.ReadinessPreview() != view {
				t.Fatal("readiness duplicated, lost or refreshed", checks)
			}
			calls = len(r.calls)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { t.Fatal("replayed"); return nil })
			if len(r.calls) != calls || p.ReadinessPreview() != view {
				t.Fatal("replay refreshed or executed")
			}
		})
	}
}

func TestAgentWorkspaceStartReadinessOriginalNotChangesOrLaterPolicy(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
		reg.Workspaces[0].Sandbox.ReadyCommand = []string{"original", "arg"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := mustWorkspaceStartPlan(t, options, req, r)
	view := p.ReadinessPreview()
	plan := p.capture.native.plan
	plan.Changes = []WorkspaceChange{{Action: "private-not-authority", Summary: "different command"}}
	shown := workspaceStartReadinessPreview(plan)
	if arg, _ := shown.Arg(0); arg != "original" {
		t.Fatal("generic change became readiness authority")
	}
	if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
		reg.Workspaces[0].Sandbox.ReadyCommand[0] = "replacement"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := workspaceStartEffects(r)
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
		t.Fatal("changed readiness completed")
		return nil
	})
	assertWorkspaceStartNoEffects(t, r, before)
	if arg, _ := p.ReadinessPreview().Arg(0); arg != "original" || p.ReadinessPreview() != view {
		t.Fatal("inspection refreshed original")
	}
	var zero agentWorkspaceStartPlan
	if zero.ReadinessPreview().ValidFor(*req.Expected) {
		t.Fatal("zero capture claimed known none")
	}
	local := workspaceStartReadinessPreview(ReconcileWorkspacePlan{})
	if !local.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) || local.Count() != 0 {
		t.Fatal("local readiness missing")
	}
}
