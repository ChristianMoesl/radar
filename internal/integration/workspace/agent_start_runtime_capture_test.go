package workspace

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentWorkspaceStartRuntimeCaptureKeepsOriginalPlannerLifetime(t *testing.T) {
	options, req, runner := workspaceStartPlanFixture(t)
	before := workspaceStartEffects(runner)
	changed := false
	runner.beforeRun = func(args []string) {
		if !changed && args[0] == "ports" {
			changed = true
			actual := runner.live[req.Expected.Sandbox]
			actual.ID = "private-replacement-during-planning"
			runner.live[req.Expected.Sandbox] = actual
		}
	}
	p, err := captureAgentWorkspaceStart(context.Background(), runner, func() (CreateOptions, error) { return *options, nil }, req)
	if !changed || err == nil || p != nil || err.Error() != agentWorkspaceStartUnavailable().Error() {
		t.Fatal("capture adopted later lifetime", p, err)
	}
	assertWorkspaceStartNoEffects(t, runner, before)
}

func TestAgentWorkspaceStartRuntimeFinalAdmissionRejectsLateReplacement(t *testing.T) {
	options, req, runner := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, runner)
	before := workspaceStartEffects(runner)
	registryBefore, _ := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
	listings := 0
	runner.beforeRun = func(args []string) {
		if args[0] == "ls" {
			listings++
			// One original planner observation, then the independent read under
			// native admission. A fresh same-shape public plan cannot rebind it.
			if listings == 2 {
				actual := runner.live[req.Expected.Sandbox]
				actual.ID = "private-late-replacement"
				runner.live[req.Expected.Sandbox] = actual
			}
		}
	}
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
		t.Fatal("late lifetime drift completed")
		return nil
	})
	if listings < 2 {
		t.Fatal("missing independent final runtime read")
	}
	assertWorkspaceStartNoEffects(t, runner, before)
	registryAfter, _ := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
	if string(registryBefore) != string(registryAfter) {
		t.Fatal("late refusal changed registry before resource admission")
	}
}

func TestAgentWorkspaceStartRuntimeIndependentReadRefusesUnsafeEvidence(t *testing.T) {
	for _, kind := range []string{"stable", "replaced", "absent", "status", "renamed", "duplicate_id", "duplicate_name", "invalid_id", "invalid_expected", "unknown_expected", "cancelled", "absolute_expired", "cancel_during_read"} {
		t.Run(kind, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			p := mustWorkspaceStartPlan(t, options, req, runner)
			plan := p.capture.native.plan
			actual := runner.live[req.Expected.Sandbox]
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var readCtx context.Context = ctx
			switch kind {
			case "replaced":
				actual.ID = "private-other"
				runner.live[req.Expected.Sandbox] = actual
			case "absent":
				delete(runner.live, req.Expected.Sandbox)
			case "status":
				actual.Status = "unknown-private-state"
				runner.live[req.Expected.Sandbox] = actual
			case "renamed":
				delete(runner.live, req.Expected.Sandbox)
				actual.Name = "renamed"
				runner.live[actual.Name] = actual
			case "duplicate_id":
				actual.Name = "other"
				runner.live[actual.Name] = actual
			case "duplicate_name":
				actual.ID = "other"
				runner.live["other-map-key"] = actual
			case "invalid_id":
				actual.ID = ""
				runner.live[req.Expected.Sandbox] = actual
			case "invalid_expected":
				plan.startupSandbox.ID = strings.Repeat("private", 1024)
			case "unknown_expected":
				plan.startupSandbox.Status = "private-unknown"
			case "cancelled":
				cancel()
			case "absolute_expired":
				readCtx = delayedRepositoryPolicyDeadline{Context: ctx, deadline: time.Now().Add(-time.Second)}
			case "cancel_during_read":
				runner.beforeRun = func(args []string) {
					if args[0] == "ls" {
						cancel()
					}
				}
			}
			before := workspaceStartEffects(runner)
			if got := workspaceStartSandboxCurrent(readCtx, runner, plan); got != (kind == "stable") {
				t.Fatal("unsafe lifetime treated as original", kind, got)
			}
			assertWorkspaceStartNoEffects(t, runner, before)
			for _, value := range []any{p, p.capture.native.plan, integrationPlan(p.capture.native.plan)} {
				raw, err := json.Marshal(value)
				if err != nil || strings.Contains(string(raw), plan.startupSandbox.ID) && plan.startupSandbox.ID != "" {
					t.Fatal("private runtime lifetime exposed", string(raw), err)
				}
			}
		})
	}
}

func TestAgentWorkspaceStartRuntimeLocalEvidenceHasNoProviderIO(t *testing.T) {
	runner := &recreationRunner{}
	if !workspaceStartSandboxCurrent(context.Background(), runner, ReconcileWorkspacePlan{}) || len(runner.calls) != 0 {
		t.Fatal("local capture observed external runtimes")
	}
	if workspaceStartSandboxCurrent(context.Background(), runner, ReconcileWorkspacePlan{startupSandbox: workspaceStartSandboxEvidence{Present: true, ID: "private"}}) || len(runner.calls) != 0 {
		t.Fatal("local plan accepted unrelated sandbox evidence")
	}
}
