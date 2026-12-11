package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func registryPolicyRecord(t *testing.T, raw string) workspacegroup.Workspace {
	t.Helper()
	var w workspacegroup.Workspace
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatal(err)
	}
	return w
}
func TestAgentWorkspaceStartRegistryPolicyMatchesNativeSuccessAndPartial(t *testing.T) {
	for _, kind := range []string{"setup", "empty_setup", "addition", "partial_after_setup"} {
		t.Run(kind, func(t *testing.T) {
			commands := []string{"printf original"}
			if kind == "empty_setup" {
				commands = nil
			}
			options, req, r, repo := startSetupFixture(t, commands)
			if kind == "addition" {
				options.Worktrees = append(options.Worktrees, DesiredWorkspaceWorktree{Repository: repo, BranchMode: integration.WorkspaceBranchNew, Name: "additional", Base: "HEAD"})
			}
			before, err := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
			if err != nil {
				t.Fatal(err)
			}
			p := captureStartSetup(t, options, req, r)
			view := p.RegistryPreview()
			target, known := view.Target()
			if !known || !view.ValidFor(*req.Expected) || target.Path != workspacegroup.Path(options.WorkspaceRoot) || target.WorkspaceID != req.Expected.ID || p.RetainedBytes() < view.RetainedBytes() {
				t.Fatal("lost original exact registry policy")
			}
			normalized, err := workspacegroup.RegistrationSnapshot(p.capture.native.plan.current)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(registryPolicyRecord(t, target.Record), normalized) {
				t.Fatal("incomplete original record")
			}
			after, err := os.ReadFile(target.Path)
			if err != nil || !reflect.DeepEqual(before, after) || len(r.commands) != 0 {
				t.Fatal("capture changed registry/resources", err)
			}
			if kind == "addition" {
				step, ok := view.Write(0)
				if !ok || view.Count() != 3 || step.Phase != integration.AgentStartRegistryMember || len(registryPolicyRecord(t, step.Record).Members) != 2 {
					t.Fatal("missing addition checkpoint")
				}
			} else if view.Count() != 2 {
				t.Fatal("invented checkpoint")
			}
			early, _ := view.Write(view.Count() - 2)
			final, _ := view.Write(view.Count() - 1)
			if early.Phase != integration.AgentStartRegistryBeforeRuntime || final.Phase != integration.AgentStartRegistryAfterSetup {
				t.Fatal("checkpoint order lost")
			}
			for _, m := range registryPolicyRecord(t, final.Record).Members {
				if !m.SetupScheduled {
					t.Fatal("final scheduled marker missing")
				}
			}
			if kind == "partial_after_setup" {
				r.afterSetup = func() { writeStartSetup(t, repo, []string{"printf changed"}) }
			}
			completed := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			reg, loadErr := workspacegroup.Load(options.WorkspaceRoot)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			want := final.Record
			if kind == "partial_after_setup" {
				want = early.Record
				if err == nil || completed != 0 || binding != (protocol.AgentWorkspaceBinding{}) {
					t.Fatal("partial preparation completed")
				}
			} else if err != nil || completed != 1 || binding != *req.Expected {
				t.Fatal("native preparation failed", err)
			}
			if !reflect.DeepEqual(reg.Workspaces[0], registryPolicyRecord(t, want)) {
				t.Fatal("actual native record differs from conditional policy")
			}
			observed := p.ObserveRegistry(context.Background())
			if observed.Same(observed) != (kind != "partial_after_setup") {
				t.Fatal("provider observation confused final and earlier native checkpoints")
			}
			if p.RegistryPreview() != view {
				t.Fatal("execution refreshed original")
			}
			raw, _ := json.Marshal(view)
			if string(raw) != "{}" {
				t.Fatal("private records serialized")
			}
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("registry policy restored replay")
				return nil
			})
		})
	}
}
func TestAgentWorkspaceStartRegistryPolicyOriginalOrderedNoteMemberRecords(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	plan := p.capture.native.plan
	before, err := workspacegroup.RegistrationSnapshot(plan.current)
	if err != nil {
		t.Fatal(err)
	}
	desired, err := workspacegroup.RegistrationSnapshot(plan.group)
	if err != nil {
		t.Fatal(err)
	}
	plan.group = desired
	plan.current = before
	plan.noteAdded = true
	plan.group.NotePath = filepath.Join(options.WorkspaceRoot, "private-new-note.md")
	plan.group.NoteLinkingKey = "fixture:added-note"
	for _, name := range []string{"second", "first"} {
		m := workspacegroup.Member{Repository: filepath.Join(options.WorkspaceRoot, "repo-"+name), Path: filepath.Join(req.Path, name), Branch: name}
		plan.group.Members = append(plan.group.Members, m)
		plan.additions = append(plan.additions, reconcileAddition{plan: WorktreePlan{Path: m.Path}})
	}
	calls := len(r.calls)
	view := workspaceStartRegistryPreview(plan)
	target, ok := view.Target()
	if !ok || !view.ValidFor(*req.Expected) || view.Count() != 5 || len(r.calls) != calls || !reflect.DeepEqual(registryPolicyRecord(t, target.Record), before) {
		t.Fatal("original projection lost records or performed I/O")
	}
	for i, phase := range []integration.AgentStartRegistryPhase{integration.AgentStartRegistryNote, integration.AgentStartRegistryMember, integration.AgentStartRegistryMember, integration.AgentStartRegistryBeforeRuntime, integration.AgentStartRegistryAfterSetup} {
		step, ok := view.Write(i)
		if !ok || step.Phase != phase {
			t.Fatal("wrong original checkpoint order")
		}
		record := registryPolicyRecord(t, step.Record)
		if record.NotePath != plan.group.NotePath || record.NoteLinkingKey != plan.group.NoteLinkingKey {
			t.Fatal("note checkpoint incomplete")
		}
		count := len(before.Members)
		if i >= 1 {
			count++
		}
		if i >= 2 {
			count++
		}
		if len(record.Members) != count {
			t.Fatal("member checkpoints reordered")
		}
		if i == 1 && record.Members[count-1].Branch != "second" {
			t.Fatal("private native addition order lost")
		}
	}
	want, _ := view.Write(0)
	plan.group.Members[0].Branch = "private-mutation"
	plan.Changes = []WorkspaceChange{{Action: "remove", Resource: "registry", Path: "/private/not-authority"}}
	actual, _ := view.Write(0)
	if actual != want {
		t.Fatal("native graph mutated copied disclosure")
	}
	display := p.capture.native.plan
	display.Changes = plan.Changes
	projected := workspaceStartRegistryPreview(display)
	origin, _ := p.RegistryPreview().Target()
	again, _ := projected.Target()
	if again != origin || projected.Count() != p.RegistryPreview().Count() || len(r.calls) != calls {
		t.Fatal("display became registry authority")
	}
}
func TestAgentWorkspaceStartRegistryPolicyRejectsUnrepresentableNativePlan(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	for _, kind := range []string{"create", "not_prepared", "unregistered", "open_existing", "removal", "root", "id", "path", "invalid_record", "missing_member", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			plan := p.capture.native.plan
			plan.group, _ = workspacegroup.RegistrationSnapshot(plan.group)
			switch kind {
			case "create":
				plan.create = true
			case "not_prepared":
				plan.prepareOnly = false
			case "unregistered":
				plan.registered = false
			case "open_existing":
				plan.openExisting = true
			case "removal":
				plan.removals = []reconcileRemoval{{}}
			case "root":
				plan.root = "relative"
			case "id":
				plan.WorkspaceID = "other"
			case "path":
				plan.group.Path = filepath.Join(req.Path, "other")
			case "invalid_record":
				plan.group.Name = ""
			case "missing_member":
				plan.additions = []reconcileAddition{{plan: WorktreePlan{Path: "/private/missing"}}}
			case "oversized":
				plan.group.Model = strings.Repeat("x", 1024*1024)
			}
			got := workspaceStartRegistryPreview(plan)
			if got.ValidFor(*req.Expected) || got.RetainedBytes() != 0 {
				t.Fatal("unrepresentable registry policy admitted")
			}
		})
	}
	var zero agentWorkspaceStartPlan
	if zero.RegistryPreview().ValidFor(*req.Expected) {
		t.Fatal("zero capture claimed policy")
	}
}
