package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// Record dispatch without replacing its result. Unlike startSetupRunner, this
// runs the real native shell commands as well as native Git/worktree execution.
type startActualSetupRunner struct {
	Runner
	commands    []string
	directories []string
	failures    int
}

func (r *startActualSetupRunner) Run(ctx context.Context, cwd, name string, args ...string) (string, error) {
	if name == "sh" && len(args) == 2 && args[0] == "-lc" {
		r.commands = append(r.commands, args[1])
		r.directories = append(r.directories, cwd)
	}
	output, err := r.Runner.Run(ctx, cwd, name, args...)
	if name == "sh" && err != nil {
		r.failures++
	}
	return output, err
}

func TestAgentWorkspaceStartActualSetupPartialEffectsNeverRestoreAdmission(t *testing.T) {
	for _, kind := range []string{"command_failure", "later_member_failure", "continuation_failure"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			first := "printf '%s' PRIVATE-first-applied >> fixture-setup-first"
			second := "printf '%s' PRIVATE-second-applied >> fixture-setup-second"
			third := "printf '%s' PRIVATE-third-applied >> fixture-setup-third"
			failing := second + "; printf '%s' PRIVATE-shell-error >&2; exit 23"
			commands := []string{first, second, third}
			if kind == "command_failure" {
				commands[1] = failing
			}
			if kind == "later_member_failure" {
				commands = commands[:2]
			}
			// Initial provisioning uses the existing intercepted fixture. Only
			// the retained attempt below runs real shell effects in these paths.
			options, req, _, _ := startSetupFixture(t, commands)
			if kind == "later_member_failure" {
				repo, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				initRepository(t, ctx, repo)
				writeStartSetup(t, repo, []string{first, failing, third})
				options.Worktrees = append(options.Worktrees, DesiredWorkspaceWorktree{Repository: repo, BranchMode: integration.WorkspaceBranchNew, Name: "later-member", Base: "HEAD"})
			}
			r := &startActualSetupRunner{Runner: ExecRunner{}}
			captured, err := captureAgentWorkspaceStart(ctx, r, func() (CreateOptions, error) { return *options, nil }, req)
			if err != nil {
				t.Fatal(err)
			}
			p := captured.(agentWorkspaceStartPlan)
			setup, registry := p.SetupPreview(), p.RegistryPreview()
			wantCommands := 3
			if kind == "later_member_failure" {
				wantCommands = 5
			}
			if setup.Commands != wantCommands || len(r.commands) != 0 {
				t.Fatal("capture lost original real-shell policy or executed it")
			}
			var expectedCommands, expectedDirectories []string
			for i := 0; i < setup.Commands; i++ {
				command, known := setup.Command(i)
				if !known {
					t.Fatal("missing captured command")
				}
				expectedCommands = append(expectedCommands, command.Command)
				expectedDirectories = append(expectedDirectories, command.Path)
				for _, name := range []string{"fixture-setup-first", "fixture-setup-second", "fixture-setup-third"} {
					if _, err := os.Lstat(filepath.Join(command.Path, name)); !os.IsNotExist(err) {
						t.Fatal("fixture already has a shell effect", err)
					}
				}
			}
			read := func(path string) []byte {
				t.Helper()
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			intentPath := filepath.Join(req.DataDir, "workspace.json")
			intentBefore := read(intentPath)
			completed := 0
			binding, err := p.Execute(ctx, func(ctx context.Context, b protocol.AgentWorkspaceBinding) error {
				completed++
				assertAgentPreparationAdmissionHeld(t, options.WorkspaceRoot, b)
				return errors.New("PRIVATE-continuation-error")
			})
			if err == nil || err.Error() != agentWorkspaceStartUnavailable().Error() || strings.Contains(err.Error(), "PRIVATE") || binding != (protocol.AgentWorkspaceBinding{}) {
				t.Fatal("partial shell/native failure became completion or private disclosure", err)
			}
			continuationFailure := kind == "continuation_failure"
			wantCompleted, launched := 0, wantCommands-1
			if continuationFailure {
				wantCompleted, launched = 1, wantCommands
			}
			wantFailures := 1
			if continuationFailure {
				wantFailures = 0
			}
			if completed != wantCompleted || r.failures != wantFailures || !reflect.DeepEqual(r.commands, expectedCommands[:launched]) || !reflect.DeepEqual(r.directories, expectedDirectories[:launched]) {
				t.Fatal("wrong native shell order, directory, failure or continuation boundary")
			}
			// Read actual shell files, not only dispatch records or setup flags.
			for _, dir := range []string{expectedDirectories[0], expectedDirectories[launched-1]} {
				for _, row := range []struct{ name, content string }{{"fixture-setup-first", "PRIVATE-first-applied"}, {"fixture-setup-second", "PRIVATE-second-applied"}} {
					if string(read(filepath.Join(dir, row.name))) != row.content {
						t.Fatal("successful/failed command's actual partial effect missing or repeated")
					}
				}
				thirdPath := filepath.Join(dir, "fixture-setup-third")
				if continuationFailure {
					if string(read(thirdPath)) != "PRIVATE-third-applied" {
						t.Fatal("successful setup did not precede failing continuation")
					}
				} else if _, err := os.Lstat(thirdPath); !os.IsNotExist(err) {
					t.Fatal("command after failure ran", err)
				}
			}
			loaded, err := workspacegroup.DiagnosticLoad(options.WorkspaceRoot)
			if err != nil {
				t.Fatal(err)
			}
			actual, found := workspacegroup.FindByID(loaded, req.Expected.ID)
			checkpoint, known := registry.Write(registry.Count() - 2)
			if continuationFailure {
				checkpoint, known = registry.Write(registry.Count() - 1)
			}
			if !found || !known || !reflect.DeepEqual(actual, registryPolicyRecord(t, checkpoint.Record)) {
				t.Fatal("actual registry is not the native failure-boundary checkpoint")
			}
			for _, member := range actual.Members {
				// A later member failure leaves even an earlier successful member
				// unscheduled in the registry: the final write is after the loop.
				if member.SetupScheduled != continuationFailure {
					t.Fatal("setup flag became per-command success or rollback evidence")
				}
			}
			observed := p.ObserveRegistry(ctx)
			if observed.Same(observed) != continuationFailure || !bytes.Equal(read(intentPath), intentBefore) {
				t.Fatal("partial setup became final registry evidence or rewrote ownership")
			}
			registryPath := workspacegroup.Path(options.WorkspaceRoot)
			registryAfter := read(registryPath)
			laterPath := filepath.Join(expectedDirectories[0], "fixture-setup-first")
			later := []byte("PRIVATE-external-after-attempt")
			if err := os.WriteFile(laterPath, later, 0600); err != nil {
				t.Fatal(err)
			}
			copy := p
			requireWorkspaceStartRefusal(t, copy, ctx, func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("partial native setup restored continuation")
				return nil
			})
			if len(r.commands) != launched || p.SetupPreview() != setup || p.RegistryPreview() != registry || !bytes.Equal(read(laterPath), later) || !bytes.Equal(read(registryPath), registryAfter) || !bytes.Equal(read(intentPath), intentBefore) {
				t.Fatal("consumed capture refreshed, repeated setup or repaired partial effects")
			}
			if raw, err := json.Marshal(p); err != nil || string(raw) != "{}" {
				t.Fatal("private shell/native authority serialized", err)
			}
		})
	}
}
