package server

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestDiagnosticAgentStartEffectSummaryOriginalPolicyNotOutcomes(t *testing.T) {
	for _, mode := range []string{"local", "sbx"} {
		t.Run(mode, func(t *testing.T) {
			s, groups, provider, w, q, file, pending := startAdapterFixture(t, "origin")
			if mode == "sbx" {
				configureStartAdapterSandbox(t, s, groups, w, file)
				w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRecreate}
				var err error
				w.setup, err = integration.NewAgentStartSetupPreview(integration.AgentStartSetupSandbox, []integration.AgentStartSetupCommand{{Repository: "/PRIVATE/repository", Path: "/PRIVATE/member", Command: "printf PRIVATE"}})
				if err != nil {
					t.Fatal(err)
				}
				w.readiness, err = integration.NewAgentStartReadinessPreview(w.binding.Sandbox, w.binding.Path, []string{"PRIVATE-tool", "argument", ""}, time.Second)
				if err != nil {
					t.Fatal(err)
				}
				w.note, err = integration.NewAgentStartNotePreview(w.binding.Path, integration.AgentStartNote{Effect: integration.AgentStartNoteCreateAttach, Path: "/PRIVATE/note", LinkPath: filepath.Join(w.binding.Path, "notes.md"), LinkingKey: "task", Title: "PRIVATE title"})
				if err != nil {
					t.Fatal(err)
				}
				w.sharedDirectory, err = integration.NewAgentStartSharedDirectoryPreview(w.binding.Path, filepath.Join(w.binding.Path, "shared"))
				if err != nil {
					t.Fatal(err)
				}
				w.worktrees, err = integration.NewAgentStartWorktreePreview(w.binding.Path, []integration.AgentStartWorktree{{Repository: "/PRIVATE/repository", Path: filepath.Join(w.binding.Path, "member"), BranchMode: integration.WorkspaceBranchNew, Branch: "topic", Base: "main", CopyFiles: []string{"private-file"}}})
				if err != nil {
					t.Fatal(err)
				}
				w.mounts, err = integration.NewAgentStartMountPreview([]integration.AgentStartMount{{Path: w.binding.Path}, {Path: "/PRIVATE/read-only", ReadOnly: true}})
				if err != nil {
					t.Fatal(err)
				}
				w.ports, err = integration.NewAgentStartPortPreview([]integration.AgentStartPort{{HostPort: 3000, SandboxPort: 8080}}, []integration.AgentStartPortChange{{HostPort: 3000, SandboxPort: 8080, Protocol: "tcp6"}, {HostPort: 3000, SandboxPort: 8080, Protocol: "tcp4", Publish: true}})
				if err != nil {
					t.Fatal(err)
				}
			}
			original := mustStartPreview(t, s, q)
			captures, prepares := w.captures, provider.prepares
			view, err := projectDiagnosticAgentStart(original, q)
			if err != nil || !protocol.ValidDiagnosticAgentStart(view, q) {
				t.Fatal("validated finite effect summary unavailable", err)
			}
			e := view.Effects
			if e.WorkspaceMode != mode || e.RegistryWrites != 2 || e.DesiredRegistration != "replace_with_desired_true" || e.ListenerDirectory != "ensure_parent_recursive_0700_existing_retained" {
				t.Fatal("lost native fixed effects")
			}
			if mode == "local" {
				if e.Sandbox != "none" || e.SetupLocation != "none" || e.SetupCommands != 0 || e.ReadinessArguments != 0 || e.ReadOnlyMounts != 0 || e.WritableMounts != 0 || e.DesiredPorts != 0 || e.PortUnpublications != 0 || e.Note != "none" || e.SharedDirectory != "none" || e.Worktrees != 0 {
					t.Fatal("known local absence inferred sandbox effects")
				}
			} else if e.Sandbox != "recreate" || e.SetupLocation != "sandbox" || e.SetupMembers != 1 || e.SetupCommands != 1 || e.ReadinessArguments != 3 || e.Note != "create_attach" || e.SharedDirectory != "ensure_private" || e.Worktrees != 1 || e.ReadOnlyMounts != 1 || e.WritableMounts != 1 || e.DesiredPorts != 1 || e.PortPublications != 1 || e.PortUnpublications != 1 {
				t.Fatal("lost original category, removal or execution count", e)
			}
			again, err := projectDiagnosticAgentStart(original, q)
			if err != nil || !reflect.DeepEqual(view, again) || w.captures != captures || provider.prepares != prepares || w.effects != 0 || *pending || stopDesired(t, file) {
				t.Fatal("pure summary renewed or executed admission", err)
			}
			raw, _ := json.Marshal(view)
			for _, private := range []string{"PRIVATE", w.binding.Path, "private-file", w.binding.Sandbox} {
				if private != "" && strings.Contains(string(raw), private) {
					t.Fatal("private effect selector escaped finite summary")
				}
			}
			// Mutating the provider's future disclosures cannot refresh the retained
			// original capture or alter the summary returned after partial failure.
			w.setup, w.ports = integration.AgentStartSetupPreview{}, integration.AgentStartPortPreview{}
			request := startApply(q, original)
			applied, err := s.applyDiagnosticAgentStart(context.Background(), request, "worker", allowDiagnosticStart)
			if err != nil || !applied.dispatched || w.effects != 1 || !*pending {
				t.Fatal("native partial fixture failed", err)
			}
			result, err := projectDiagnosticAgentStart(applied, request)
			if err != nil || result.Effects != e || result.Outcome != "unverified_may_be_partial" || result.Problem != "native_error" {
				t.Fatal("summary refreshed or confused with resource outcomes", err)
			}
		})
	}
}

func TestDiagnosticAgentStartEffectSummaryRefusesMissingOrUnboundPolicy(t *testing.T) {
	s, groups, provider, w, q, file, pending := startAdapterFixture(t, "origin")
	configureStartAdapterSandbox(t, s, groups, w, file)
	w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
	original := mustStartPreview(t, s, q)
	captures, prepares := w.captures, provider.prepares
	for _, kind := range []string{"runner", "setup", "sandbox", "readiness", "note", "shared", "registry", "worktrees", "mounts", "ports", "agent", "workspace"} {
		t.Run(kind, func(t *testing.T) {
			bad := original
			switch kind {
			case "runner":
				bad.runner = integration.AgentStartRunnerPreview{}
			case "setup":
				bad.setup = integration.AgentStartSetupPreview{}
			case "sandbox":
				bad.sandbox.Effect = "PRIVATE"
			case "readiness":
				bad.readiness = integration.AgentStartReadinessPreview{}
			case "note":
				bad.note = integration.AgentStartNotePreview{}
			case "shared":
				bad.sharedDirectory = integration.AgentStartSharedDirectoryPreview{}
			case "registry":
				bad.registry = integration.AgentStartRegistryPreview{}
			case "worktrees":
				bad.worktrees = integration.AgentStartWorktreePreview{}
			case "mounts":
				bad.mounts = integration.AgentStartMountPreview{}
			case "ports":
				bad.desiredPorts = integration.AgentStartPortPreview{}
			case "agent":
				bad.agent = "other"
			case "workspace":
				bad.workspace = "other"
			}
			view, err := projectDiagnosticAgentStart(bad, q)
			if err == nil || !reflect.DeepEqual(view, protocol.DiagnosticAgentStart{}) || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("unavailable policy became known no effects or echoed private data", err)
			}
		})
	}
	if _, err := projectDiagnosticAgentStart(original, q); err != nil || w.captures != captures || provider.prepares != prepares || w.effects != 0 || *pending || stopDesired(t, file) || len(s.cleanupPlans) != 1 || s.cleanupPlans[original.taskID].id != original.planID {
		t.Fatal("refusal consumed/replaced admission or performed I/O", err)
	}
}

func TestDiagnosticAgentStartEffectSummaryRunnerAndHiddenPolicyBoundary(t *testing.T) {
	s, _, _, w, q, _, _ := startAdapterFixture(t, "origin")
	t.Setenv("RADAR_AGENT_HOST", "")
	original := mustStartPreview(t, s, q)
	for _, override := range []bool{false, true} {
		for _, appendLog := range []bool{false, true} {
			d, ok := original.runner.Declaration()
			if !ok {
				t.Fatal("missing original runner")
			}
			d.LogExists = appendLog
			if override {
				d.HostOverride, d.SuppliedRuntime = "/PRIVATE/override.js", ""
			}
			runner, err := integration.NewAgentStartRunnerPreview(d)
			if err != nil {
				t.Fatal(err)
			}
			changed := original
			changed.runner = runner
			view, err := projectDiagnosticAgentStart(changed, q)
			runtime, log := "supplied_materialize_or_reuse", "exclusive_create"
			if override {
				runtime = "explicit_override"
			}
			if appendLog {
				log = "append_original"
			}
			if err != nil || view.Effects.RunnerRuntime != runtime || view.Effects.RunnerLog != log {
				t.Fatal("runner category projection lost selection", err)
			}
		}
	}
	var baseline protocol.DiagnosticAgentStart
	for i, command := range []string{"printf PRIVATE-original", "printf PRIVATE-replacement"} {
		changed := original
		var err error
		changed.setup, err = integration.NewAgentStartSetupPreview(integration.AgentStartSetupHost, []integration.AgentStartSetupCommand{{Repository: "/PRIVATE/repository", Path: "/PRIVATE/member", Command: command}})
		if err != nil {
			t.Fatal(err)
		}
		view, err := projectDiagnosticAgentStart(changed, q)
		if err != nil || view.Effects.SetupCommands != 1 {
			t.Fatal("known command category missing", err)
		}
		if i == 0 {
			baseline = view
		} else if !reflect.DeepEqual(view, baseline) {
			t.Fatal("finite summary unexpectedly identifies private commands")
		}
	}
	if w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[original.taskID].id != original.planID {
		t.Fatal("data-only summary changed admission")
	}
}
