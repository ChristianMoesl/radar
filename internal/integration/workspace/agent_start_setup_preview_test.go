package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentWorkspaceStartSetupPreviewOriginalFiniteEffects(t *testing.T) {
	for _, commands := range [][]string{nil, {"private-command-one", "private-command-two"}} {
		t.Run(fmt.Sprint(len(commands)), func(t *testing.T) {
			options, req, r, repo := startSetupFixture(t, commands)
			p := captureStartSetup(t, options, req, r)
			want := integration.AgentStartSetupPreview{Location: integration.AgentStartSetupNone}
			if len(commands) > 0 {
				want = p.SetupPreview()
				if want.Location != integration.AgentStartSetupHost || want.Members != 1 || want.Commands != len(commands) {
					t.Fatal("lost original setup metadata")
				}
				for i, command := range commands {
					got, ok := want.Command(i)
					if !ok || got.Repository != repo || got.Path != p.capture.native.plan.setup[0].Path || got.Command != command {
						t.Fatal("lost exact original shell command/directory")
					}
				}
			}
			if p.SetupPreview() != want || !want.Valid() || len(r.commands) != 0 || p.RetainedBytes() < want.RetainedBytes() {
				t.Fatal("wrong/effectful setup preview", p.SetupPreview())
			}
			view := p.SetupPreview()
			view.Commands = 999
			view.Location = "private-mutation"
			writeStartSetup(t, repo, []string{"replacement"})
			// Inspection never re-reads changed configuration or restores admission.
			if p.SetupPreview() != want {
				t.Fatal("preview refreshed or caller mutated original evidence")
			}
			raw, err := json.Marshal(p.SetupPreview())
			if err != nil || strings.Contains(string(raw), repo) || strings.Contains(string(raw), "private-") {
				t.Fatal("private setup exposed", string(raw), err)
			}
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("changed setup completed")
				return nil
			})
			if p.SetupPreview() != want || len(r.commands) != 0 {
				t.Fatal("refusal changed preview or ran replacement")
			}
		})
	}
	var zero agentWorkspaceStartPlan
	if zero.SetupPreview().Valid() {
		t.Fatal("missing plan claimed known no setup")
	}
}

func TestAgentWorkspaceStartSetupPreviewAlreadyScheduledIsKnownNone(t *testing.T) {
	options, req, r, _ := startSetupFixture(t, []string{"private-already-scheduled"})
	if err := workspacegroup.Update(options.WorkspaceRoot, func(registry *workspacegroup.Registry) error {
		for i := range registry.Workspaces {
			for j := range registry.Workspaces[i].Members {
				registry.Workspaces[i].Members[j].SetupScheduled = true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := captureStartSetup(t, options, req, r)
	want := integration.AgentStartSetupPreview{Location: integration.AgentStartSetupNone}
	if p.SetupPreview() != want {
		t.Fatal("scheduled commands were disclosed as new execution")
	}
	completes := 0
	if _, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completes++; return nil }); err != nil || completes != 1 || len(r.commands) != 0 {
		t.Fatal("known none executed scheduled commands or lost native completion", err)
	}
}

func TestAgentWorkspaceStartSetupPreviewUsesPrivatePlanNotGenericChanges(t *testing.T) {
	plan := ReconcileWorkspacePlan{setup: []workspaceStartSetupPolicy{{Repository: "/private-a", Path: "/private-a", Commands: []string{"private-1", "private-2"}}, {Repository: "/private-b", Path: "/private-b"}, {Repository: "/private-c", Path: "/private-c", Commands: []string{"private-3"}}}}
	for _, sandbox := range []bool{false, true} {
		location := integration.AgentStartSetupHost
		if sandbox {
			plan.group.Sandbox = &workspacegroup.Sandbox{Name: "private-sandbox"}
			location = integration.AgentStartSetupSandbox
		}
		want := workspaceStartSetupPreview(plan)
		if !want.Valid() || want.Location != location || want.Members != 2 || want.Commands != 3 {
			t.Fatal("lost original command projection")
		}
		if got := workspaceStartSetupPreview(plan); !sameSetupCommands(got, want) {
			t.Fatal("lost full effective setup", got)
		}
		plan.Changes = []WorkspaceChange{{Action: "private-unknown", Summary: "private-not-authority"}}
		if got := workspaceStartSetupPreview(plan); !sameSetupCommands(got, want) {
			t.Fatal("generic public changes became setup authority", got)
		}
	}
}

func sameSetupCommands(a, b integration.AgentStartSetupPreview) bool {
	if a.Location != b.Location || a.Members != b.Members || a.Commands != b.Commands {
		return false
	}
	for i := 0; i < a.Commands; i++ {
		x, ok := a.Command(i)
		y, other := b.Command(i)
		if !ok || !other || x != y {
			return false
		}
	}
	return true
}
func TestAgentWorkspaceStartSetupCommandsOriginalExecutionAndBounds(t *testing.T) {
	original := []string{"printf original-first", "printf original-second"}
	options, req, r, repo := startSetupFixture(t, original)
	p := captureStartSetup(t, options, req, r)
	view := p.SetupPreview()
	for i, command := range original {
		c, ok := view.Command(i)
		if !ok || c.Command != command || c.Repository != repo {
			t.Fatal("lost original command")
		}
		c.Command = "private mutation"
	}
	// Formatting changes do not replace effective command authority.
	writeStartSetup(t, repo, original)
	completed := 0
	if _, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil }); err != nil || completed != 1 || len(r.commands) != len(original) {
		t.Fatal("stable native setup failed", err)
	}
	for i, want := range original {
		c, _ := view.Command(i)
		if c.Command != want || r.commands[i] != want || r.directories[i] != c.Path {
			t.Fatal("disclosure and original native executor diverged")
		}
	}
	if p.SetupPreview() != view {
		t.Fatal("execution replaced disclosure")
	}
	tooMany := ReconcileWorkspacePlan{setup: []workspaceStartSetupPolicy{{Repository: "/repository", Path: "/worktree", Commands: make([]string, 4097)}}}
	if workspaceStartSetupPreview(tooMany).Valid() {
		t.Fatal("unbounded original policy disclosed")
	}
}
