package workspace

import (
	"context"
	"errors"
	"fmt"
	"testing"

	workspacegroup "radar/internal/integration/workspace/group"
)

func TestAgentWorkspaceStartPortEffectsUseOriginalNativeCommands(t *testing.T) {
	port := workspacegroup.SandboxPort{HostPort: 3000, SandboxPort: 8080}
	extra := workspacegroup.SandboxPort{HostPort: 9000, SandboxPort: 9001}
	for _, kind := range []string{"retain", "resume", "create", "recreate", "empty_desired"} {
		t.Run(kind, func(t *testing.T) {
			options, req, base := workspaceStartPlanFixture(t)
			desired := []workspacegroup.SandboxPort{port}
			if kind == "empty_desired" {
				desired = nil
			}
			if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
				for i := range reg.Workspaces {
					if reg.Workspaces[i].ID == req.Expected.ID {
						reg.Workspaces[i].Sandbox.Ports = desired
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			original := []sandboxPortBinding{{Port: port, HostIP: "::1", Protocol: "tcp6"}, {Port: port, HostIP: "127.0.0.1", Protocol: "tcp4"}, {Port: extra, HostIP: "127.0.0.1", Protocol: "tcp4"}}
			r := &startupPortBindingRunner{recreationRunner: base, state: portStateRunner{bindings: original}}
			if kind == "resume" {
				runtime := base.live[req.Expected.Sandbox]
				runtime.Status = "stopped"
				base.live[req.Expected.Sandbox] = runtime
			}
			if kind == "create" {
				delete(base.live, req.Expected.Sandbox)
				r.state.bindings = nil
			}
			if kind == "recreate" {
				runtime := base.live[req.Expected.Sandbox]
				runtime.Workspaces = append(runtime.Workspaces, "/fixture/changed")
				base.live[req.Expected.Sandbox] = runtime
			}
			p := mustWorkspaceStartPlan(t, options, req, r)
			view := p.PortPreview()
			expected := []string{"--unpublish 3000:8080/tcp4", "--unpublish 3000:8080/tcp6", "--unpublish 9000:9001/tcp4", "--publish 3000:8080/tcp4"}
			if kind == "empty_desired" {
				expected = expected[:3]
			}
			if kind == "create" || kind == "recreate" {
				expected = []string{"--publish 3000:8080/tcp4"}
			}
			if view.ChangeCount() != len(expected) {
				t.Fatal("lost original native effects", view.ChangeCount(), len(expected))
			}
			for i, want := range expected {
				change, ok := view.Change(i)
				flag := "--unpublish"
				if change.Publish {
					flag = "--publish"
				}
				got := fmt.Sprintf("%s %d:%d/%s", flag, change.HostPort, change.SandboxPort, change.Protocol)
				if !ok || got != want {
					t.Fatal("incorrect original selector/order", got, want)
				}
			}
			// Runtime recreation drops original bindings before port reconciliation. The
			// ordinary port executor below must match the disclosed post-runtime commands.
			bindings := original
			if kind == "create" || kind == "recreate" {
				bindings = nil
			}
			executor := &portStateRunner{bindings: bindings}
			published, unpublished, err := reconcileSandboxPorts(context.Background(), executor, req.Expected.Sandbox, desired)
			if err != nil || len(executor.commands) != len(expected) || published+unpublished != len(expected) {
				t.Fatal("native commands failed", err)
			}
			for i, want := range expected {
				if executor.commands[i] != want {
					t.Fatal("disclosure and shipped executor diverged")
				}
			}
			calls := len(base.calls)
			copy, ok := view.Change(0)
			if !ok {
				t.Fatal("missing command")
			}
			copy.Publish = !copy.Publish
			copy.Protocol = "private"
			if p.PortPreview() != view || len(base.calls) != calls {
				t.Fatal("inspection refreshed/executed")
			}
		})
	}
}
func TestAgentWorkspaceStartPortEffectsRejectMissingOriginalEvidence(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	plan := p.capture.native.plan
	plan.startupPorts.Known = false
	if _, err := workspaceStartPortPreview(plan); err == nil {
		t.Fatal("unknown actual bindings became empty command authority")
	}
	plan = p.capture.native.plan
	plan.startupSandboxEffect = "private"
	if _, err := workspaceStartPortPreview(plan); err == nil {
		t.Fatal("unknown runtime effect disclosed port commands")
	}
}

func TestAgentWorkspaceStartPortEffectsSharedNativePartialAdmission(t *testing.T) {
	port := workspacegroup.SandboxPort{HostPort: 3000, SandboxPort: 8080}
	r := &portStateRunner{bindings: []sandboxPortBinding{{Port: port, HostIP: "127.0.0.1", Protocol: "tcp4"}, {Port: port, HostIP: "::1", Protocol: "tcp6"}}}
	checks := 0
	published, unpublished, err := reconcileSandboxPortsChecked(context.Background(), r, "fixture", []workspacegroup.SandboxPort{port}, func() error {
		checks++
		if checks == 3 {
			return errors.New("private admission refusal")
		}
		return nil
	})
	if err == nil || published != 0 || unpublished != 1 || len(r.commands) != 1 || r.commands[0] != "--unpublish 3000:8080/tcp4" {
		t.Fatal("shared planning lost per-command admission/partial counts", published, unpublished, err, r.commands)
	}
}
