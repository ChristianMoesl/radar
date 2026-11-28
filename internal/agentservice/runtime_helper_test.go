package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"radar/internal/protocol"
)

const workspaceBindingFixtureEnv = "RADAR_TEST_AGENT_WORKSPACE_BINDING"

func TestMain(m *testing.M) {
	if raw, helper := os.LookupEnv(workspaceBindingFixtureEnv); helper {
		wire, err := workspaceBindingFixtureReply(raw, os.Args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if _, err := os.Stdout.Write(append(wire, '\n')); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// UseWorkspaceBindingFixture supplies only the selected local workspace-inspect
// reply. Reexecute the already compiled test binary instead of creating an
// executable shell script in data-only temporary storage. Exported only in the
// test build so the external native-workspace lifecycle uses the SAME helper.
// Real Node runners, stores, RPC, schedules and lifecycle assertions still run.
func UseWorkspaceBindingFixture(t *testing.T, binding protocol.AgentWorkspaceBinding) {
	t.Helper()
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(binding)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RADAR_BINARY", helper)
	t.Setenv(workspaceBindingFixtureEnv, string(wire))
}

func workspaceBindingFixtureReply(raw string, args []string) ([]byte, error) {
	var binding protocol.AgentWorkspaceBinding
	if json.Unmarshal([]byte(raw), &binding) != nil || binding.ID == "" || !filepath.IsAbs(binding.Path) || binding.Mode != "local" || binding.Sandbox != "" || !reflect.DeepEqual(args, []string{"workspace-exec", "--workspace", binding.Path, "--inspect", "--json"}) {
		return nil, errors.New("unsupported workspace binding fixture request")
	}
	return json.Marshal(binding)
}

func TestWorkspaceBindingFixtureExactInspectOnly(t *testing.T) {
	binding := protocol.AgentWorkspaceBinding{ID: "fixture", Path: filepath.Join(t.TempDir(), "space ' quote $()"), Mode: "local"}
	wire, _ := json.Marshal(binding)
	valid := []string{"workspace-exec", "--workspace", binding.Path, "--inspect", "--json"}
	for _, kind := range []string{"valid", "wrong_workspace", "missing_inspect", "missing_json", "extra_argument", "execute", "lease", "invalid_json", "empty_id", "relative_path", "sandbox_mode", "sandbox_on_local"} {
		t.Run(kind, func(t *testing.T) {
			raw, args := string(wire), append([]string(nil), valid...)
			changed := binding
			switch kind {
			case "wrong_workspace":
				args[2] = filepath.Join(t.TempDir(), "unrelated")
			case "missing_inspect":
				args = append(args[:3], args[4:]...)
			case "missing_json":
				args = args[:4]
			case "extra_argument":
				args = append(args, "--unexpected")
			case "execute":
				args = []string{"workspace-exec", "--workspace", binding.Path, "--json", "--", "sh", "-c", "false"}
			case "lease":
				args[0] = "workspace-lease"
			case "invalid_json":
				raw = "{"
			case "empty_id":
				changed.ID = ""
			case "relative_path":
				changed.Path = "relative"
			case "sandbox_mode":
				changed.Mode = "sbx"
			case "sandbox_on_local":
				changed.Sandbox = "unrelated"
			}
			if changed != binding {
				data, _ := json.Marshal(changed)
				raw = string(data)
				args[2] = changed.Path
			}
			actual, err := workspaceBindingFixtureReply(raw, args)
			if kind == "valid" {
				if err != nil || string(actual) != string(wire) {
					t.Fatal("exact inspect fixture changed", err)
				}
			} else if err == nil || len(actual) != 0 {
				t.Fatal("fixture supplied authority for an unsupported request")
			}
		})
	}
}

func TestWorkspaceBindingFixtureChildProcess(t *testing.T) {
	binding := protocol.AgentWorkspaceBinding{ID: "fixture", Path: filepath.Join(t.TempDir(), "literal ' space $()"), Mode: "local"}
	UseWorkspaceBindingFixture(t, binding)
	for _, kind := range []string{"inspect", "wrong_workspace", "execution_refused"} {
		t.Run(kind, func(t *testing.T) {
			args := []string{"workspace-exec", "--workspace", binding.Path, "--inspect", "--json"}
			if kind == "wrong_workspace" {
				args[2] = filepath.Join(t.TempDir(), "other")
			} else if kind == "execution_refused" {
				args = []string{"workspace-exec", "--workspace", binding.Path, "--json", "--", "false"}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, os.Getenv("RADAR_BINARY"), args...).Output()
			if kind != "inspect" {
				if err == nil || len(out) != 0 {
					t.Fatal("helper child accepted unrelated workspace or execution", err)
				}
				return
			}
			var got protocol.AgentWorkspaceBinding
			if err != nil || json.Unmarshal(out, &got) != nil || got != binding {
				t.Fatal("compiled helper child did not preserve literal binding", err)
			}
		})
	}
}
