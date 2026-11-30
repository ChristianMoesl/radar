package server

import (
	"context"
	"encoding/json"
	"os"
	"radar/internal/agentservice"
	"radar/internal/integration"
	"testing"
)

func TestDiagnosticAgentStartPrivateOriginalSandboxDisclosureAndApproval(t *testing.T) {
	for _, effect := range []integration.AgentStartSandboxEffect{integration.AgentStartSandboxNone, integration.AgentStartSandboxRetain, integration.AgentStartSandboxResume, integration.AgentStartSandboxCreate, integration.AgentStartSandboxRecreate} {
		t.Run(string(effect), func(t *testing.T) {
			s, groups, _, w, q, file, _ := startAdapterFixture(t, "origin")
			if effect != integration.AgentStartSandboxNone {
				configureStartAdapterSandbox(t, s, groups, w, file)
			}
			w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: effect}
			want := w.sandbox
			v := mustStartPreview(t, s, q)
			if v.sandbox != want || w.effects != 0 {
				t.Fatal("missing/effectful original sandbox disclosure")
			}
			w.sandbox = integration.AgentStartSandboxPreview{}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
				approvals++
				if shown != v || shown.sandbox != want || w.effects != 0 {
					t.Fatal("approval did not receive original exact target/effect")
				}
				shown.sandbox.Name = "other"
				shown.sandbox.Effect = "private"
				return nil
			})
			// Fixture returns a native partial preparation failure: disclosure must survive
			// without claiming completion, refreshing it or restoring one-use authority.
			if err != nil || approvals != 1 || !got.dispatched || got.sandbox != want || w.effects != 1 || got.outcome != "unverified_may_be_partial" || got.problem != "native_error" {
				t.Fatal("sandbox disclosure refreshed or native result overclaimed", got, err)
			}
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != 1 {
				t.Fatal("sandbox approval restored admission")
			}
			raw, _ := json.Marshal(v)
			if string(raw) != "{}" {
				t.Fatal("private sandbox approval view serialized", string(raw))
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateRefusesUnknownOrDifferentSandboxDisclosure(t *testing.T) {
	for _, bad := range []integration.AgentStartSandboxPreview{{}, {Effect: "private-command"}, {Name: "other", Effect: integration.AgentStartSandboxNone}, {Name: "other", Effect: integration.AgentStartSandboxResume}} {
		s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
		v := mustStartPreview(t, s, q)
		provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
			return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes(), preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.Sandbox = bad; return p }}
		}
		if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
			t.Fatal("invalid sandbox metadata replaced existing valid plan", err)
		}
	}
}

func configureStartAdapterSandbox(t *testing.T, s *Server, groups *manualAdapterSource, w *startAdapterWorkspace, file string) {
	t.Helper()
	w.binding.Mode, w.binding.Sandbox = "sbx", "fixture-sandbox"
	mounts, mountErr := integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: w.binding.Path}})
	if mountErr != nil {
		t.Fatal(mountErr)
	}
	w.mounts = mounts
	w.ports, _ = integration.NewAgentStartPortPreview(nil, nil)
	var reg agentservice.Registration
	raw, _ := os.ReadFile(file)
	if json.Unmarshal(raw, &reg) != nil {
		t.Fatal("fixture registration")
	}
	reg.Workspace = w.binding
	raw, _ = json.Marshal(reg)
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	for i := range groups.groups {
		if groups.groups[i].ID == w.binding.ID {
			groups.groups[i].SandboxName = w.binding.Sandbox
		}
	}
	tasks := s.store.Tasks()
	for i := range tasks {
		for j := range tasks[i].SourceRefs {
			if tasks[i].SourceRefs[j].AgentID == "worker" {
				tasks[i].SourceRefs[j].Metadata["execution"] = "sbx"
			}
		}
	}
	s.store.SetTasks(tasks)
}
