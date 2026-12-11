package agentservice_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"radar/internal/agentservice"
	"radar/internal/integration"
	"radar/internal/integration/agent"
	"radar/internal/integration/obsidian"
	"radar/internal/integration/workspace"
	"radar/internal/protocol"
)

// Actual explicit provider -> retained native full workspace plan -> original
// startup continuation -> real Node hello/snapshot, in disposable local state.
func TestAgentStartSourceRetainsNativeGuardPlanAndIndependentObservations(t *testing.T) {
	for _, kind := range []string{"healthy", "denied", "nil_guard", "intent_drift"} {
		t.Run(kind, func(t *testing.T) {
			short, err := os.MkdirTemp("", "rast-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(short) })
			root, configHome := t.TempDir(), t.TempDir()
			if err := os.MkdirAll(filepath.Join(configHome, "radar"), 0700); err != nil {
				t.Fatal(err)
			}
			cfg := fmt.Sprintf("workspace:\n  root_dir: %q\n  auto_confirm: true\nsbx:\n  enabled: false\n", root)
			if err := os.WriteFile(filepath.Join(configHome, "radar/config.yaml"), []byte(cfg), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CONFIG_HOME", configHome)
			t.Setenv("RADAR_STATE", filepath.Join(t.TempDir(), "state.db"))
			t.Setenv("RADAR_SOCKET", filepath.Join(short, "radar.sock"))
			t.Setenv("RADAR_AGENT_ROOT", filepath.Join(short, "agents"))
			_, file, _, _ := runtime.Caller(0)
			repo := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
			t.Setenv("RADAR_AGENT_HOST", filepath.Join(repo, "agent-host/src/runner.ts"))
			source := agent.NewSource(workspace.NewSource(obsidian.NewSourceAt(t.TempDir())))
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			value, err := source.ManageAgent(ctx, protocol.AgentRequest{ID: "counter", Operation: "add", Entrypoint: filepath.Join(repo, "agent-host/examples/counter.ts")})
			var added protocol.AgentStatus
			if err != nil || json.Unmarshal(value, &added) != nil {
				t.Fatal("fixture registration failed", err)
			}
			agentservice.UseWorkspaceBindingFixture(t, added.Workspace)
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_, _ = source.ManageAgent(ctx, protocol.AgentRequest{ID: "counter", Operation: "stop"})
			})
			provider, err := integration.NewRegistry(source).AgentStartDiagnostics()
			if err != nil || provider != source {
				t.Fatal("missing explicit native startup provider", err)
			}
			guards := 0
			guard := integration.AgentStartGuard(func(_ context.Context, execute func() error) error {
				guards++
				if kind == "denied" {
					return errors.New("private-denied")
				}
				return execute()
			})
			if kind == "nil_guard" {
				guard = nil
			}
			plan, err := provider.PrepareDiagnosticAgentStart(ctx, added.ID, added.Workspace, guard)
			if kind == "nil_guard" {
				if err == nil || plan != nil {
					t.Fatal("unguarded/typed-zero native plan escaped")
				}
				return
			}
			noReadiness, _ := integration.NewAgentStartReadinessPreview("", "", nil, 0)
			if err != nil || guards != 0 || plan.Preview() != (integration.AgentStartPreview{ID: added.ID, Desired: false, Runner: plan.Preview().Runner, Setup: integration.AgentStartSetupPreview{Location: integration.AgentStartSetupNone}, Sandbox: integration.AgentStartSandboxPreview{Effect: integration.AgentStartSandboxNone}, Readiness: noReadiness, Note: plan.Preview().Note, SharedDirectory: plan.Preview().SharedDirectory, Registry: plan.Preview().Registry, Worktrees: plan.Preview().Worktrees}) || !plan.Preview().SharedDirectory.ValidFor(added.Workspace) || !plan.Preview().Note.ValidFor(added.Workspace) || !plan.Preview().Worktrees.ValidFor(added.Workspace) || plan.Preview().Worktrees.Count() != 0 || plan.Observation() != (integration.AgentStartObservation{}) || plan.RetainedBytes() <= 0 || !time.Now().Before(plan.ExpiresAt()) {
				t.Fatal("bad/effectful source capture", err)
			}
			runner, runnerKnown := plan.Preview().Runner.Declaration()
			node, nodeErr := exec.LookPath("node")
			directory, directoryErr := os.Getwd()
			if !runnerKnown || nodeErr != nil || directoryErr != nil || !plan.Preview().Runner.ValidFor(added.ID, added.Workspace) || runner.Node != node || runner.HostOverride != os.Getenv("RADAR_AGENT_HOST") || runner.Entrypoint != added.Entrypoint || runner.WorkingDirectory != directory || plan.RetainedBytes() < plan.Preview().Runner.RetainedBytes() {
				t.Fatal("provider lost original native runner declaration", nodeErr)
			}
			note, known := plan.Preview().Note.Note()
			registryTarget, registryKnown := plan.Preview().Registry.Target()
			if !registryKnown || !plan.Preview().Registry.ValidFor(added.Workspace) || registryTarget.WorkspaceID != added.Workspace.ID || registryTarget.Path != filepath.Join(root, ".radar-workspaces.json") || plan.Preview().Registry.Count() != 2 {
				t.Fatal("provider lost original native registry policy")
			}
			owned, noteErr := workspace.AgentWorkspaceNote(added.ID, added.DataDir, added.Workspace)
			shared, sharedKnown := plan.Preview().SharedDirectory.Directory()
			if !sharedKnown || shared.Effect != integration.AgentStartSharedDirectoryNone || shared.Path != "" || shared.Parent != "" || shared.Mode != 0 {
				t.Fatal("local provider invented shared directory", shared)
			}
			if !known || noteErr != nil || owned == nil || note.Effect != integration.AgentStartNoteRetain || note.Path != owned.Path || note.LinkingKey != owned.LinkingKey || note.LinkPath != filepath.Join(added.Workspace.Path, "notes.md") || note.Title != "" {
				t.Fatal("provider lost original registered canonical note", noteErr)
			}
			raw, _ := json.Marshal(plan)
			if string(raw) != "{}" {
				t.Fatal("source serialized native authority")
			}
			guard = func(context.Context, func() error) error { t.Error("original guard replaced"); return nil }
			regPath := filepath.Join(added.DataDir, "registration.json")
			before, err := os.ReadFile(regPath)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "intent_drift" {
				path := filepath.Join(added.DataDir, "workspace.json")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
					t.Fatal(err)
				}
			}
			started := time.Now()
			err = plan.Execute(ctx)
			got := plan.Observation()
			if got.WorktreeDirectories != integration.AgentStartWorktreeDirectoriesUnknown {
				t.Fatal("known-empty native worktree plan fabricated directory presence")
			}
			if kind == "healthy" {
				if err != nil || got.Registration != integration.AgentStartRegistrationDesired || got.Runner != integration.AgentStartRunnerPresent || got.RunnerLog != integration.AgentStartRunnerLogCreated || got.Registry != integration.AgentStartRegistryFinalPresent || got.NoteLink != integration.AgentStartNoteLinkPresent || got.ObservedAt.Before(started) || guards != 1 {
					t.Fatal("provider lost native startup/independent observations", err, got)
				}
			} else {
				if err == nil {
					t.Fatal("refusal became success")
				}
				after, readErr := os.ReadFile(regPath)
				if readErr != nil || !bytes.Equal(before, after) {
					t.Fatal("refused provider enabled desired state", readErr)
				}
				if kind == "denied" && (got != (integration.AgentStartObservation{}) || guards != 1) {
					t.Fatal("denied guard acquired observations", got)
				}
				// The registry already equals the planned final record, but native
				// workspace preparation refused before its effect sequence. That
				// provider cannot acquire post-attempt registry evidence; retain the
				// independently acquired registration/runner/log/note-link facts.
				if kind == "intent_drift" && (got.Registration != integration.AgentStartRegistrationOriginal || got.Runner != integration.AgentStartRunnerAbsent || got.RunnerLog != integration.AgentStartRunnerLogAbsent || got.Registry != integration.AgentStartRegistryUnknown || got.NoteLink != integration.AgentStartNoteLinkPresent) {
					t.Fatal("native refusal lost independent original/absent evidence", got)
				}
			}
			if plan.Execute(ctx) == nil || plan.Observation() != got {
				t.Fatal("provider replayed or changed frozen observation")
			}
		})
	}
}
