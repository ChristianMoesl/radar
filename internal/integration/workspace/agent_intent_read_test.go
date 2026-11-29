package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func agentIntentInitialReadRefusal(t *testing.T, mode, kind string) {
	t.Helper()
	options, request, runner := agentWorkspaceFixture(t)
	binding, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(request.DataDir, "workspace.json")
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(request.DataDir, "private-intent-target.json")
	if err := os.Rename(file, private); err != nil {
		t.Fatal(err)
	}
	switch kind {
	case "symlink":
		err = os.Symlink(private, file)
	case "dangling_symlink":
		err = os.Symlink(private+".missing", file)
	case "directory":
		err = os.Mkdir(file, 0700)
	case "fifo":
		err = unix.Mkfifo(file, 0600)
	default:
		t.Fatal("unknown initial intent fixture")
	}
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(file)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
	if err != nil {
		t.Fatal(err)
	}
	calls, completed := len(runner.calls), 0
	if mode == "inspection" {
		var note *DesiredWorkspaceNote
		note, err = AgentWorkspaceNote(request.ID, request.DataDir, binding)
		if note != nil {
			t.Error("nonregular intent supplied ownership evidence")
		}
	} else {
		request.Path, request.Expected = binding.Path, &binding
		request.Preview = mode == "preview"
		request.Complete = func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil }
		if mode == "retained_add" {
			request.Path, request.Expected, request.Complete = "", nil, nil
		}
		var actual protocol.AgentWorkspaceBinding
		actual, _, err = prepareAgentWorkspace(context.Background(), runner, options, request, true)
		if actual != (protocol.AgentWorkspaceBinding{}) {
			t.Error("nonregular intent supplied an execution binding")
		}
	}
	if err == nil || strings.Contains(err.Error(), request.DataDir) || strings.Contains(err.Error(), "private-intent-target") {
		t.Error("nonregular intent was accepted or exposed a private path", err)
	}
	if len(runner.calls) != calls || completed != 0 {
		t.Error("nonregular intent entered native planning, runtime effects or runner completion")
	}
	after, statErr := os.Lstat(file)
	if statErr != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
		t.Error("refusal replaced or repaired the nonregular intent", statErr)
	}
	if kind == "symlink" || kind == "dangling_symlink" {
		target, readErr := os.Readlink(file)
		want := private
		if kind == "dangling_symlink" {
			want += ".missing"
		}
		if readErr != nil || target != want {
			t.Error("refusal changed a retained symlink", readErr)
		}
	}
	preserved, readErr := os.ReadFile(private)
	afterRegistry, registryErr := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
	if readErr != nil || registryErr != nil || !bytes.Equal(original, preserved) || !bytes.Equal(registry, afterRegistry) {
		t.Error("refusal changed the private target or workspace registration", readErr, registryErr)
	}
}

func TestAgentWorkspaceIntentInitialReadRefusesNonregularLeaves(t *testing.T) {
	for _, mode := range []string{"inspection", "preview", "recovery", "retained_add"} {
		for _, kind := range []string{"symlink", "dangling_symlink", "directory"} {
			t.Run(mode+"/"+kind, func(t *testing.T) { agentIntentInitialReadRefusal(t, mode, kind) })
		}
	}
}

// Reexecute the compiled test binary, not a temporary executable on the inherited
// data filesystem. A regression to a blocking FIFO read must fail this fixture,
// not strand the whole package or leak a blocked goroutine into other tests.
func TestAgentWorkspaceIntentInitialReadFIFO(t *testing.T) {
	const marker = "RADAR_TEST_INTENT_FIFO"
	if mode := os.Getenv(marker); mode != "" {
		dataDir := os.Getenv(marker + "_DIR")
		binding := protocol.AgentWorkspaceBinding{ID: "fixture", Path: filepath.Join(dataDir, "anchor"), Mode: "local"}
		var err error
		if mode == "inspection" {
			var note *DesiredWorkspaceNote
			note, err = AgentWorkspaceNote("fixture", dataDir, binding)
			if note != nil {
				t.Fatal("FIFO supplied ownership evidence")
			}
		} else {
			request := integration.AgentWorkspaceRequest{ID: "fixture", DataDir: dataDir, Path: binding.Path, Expected: &binding, Preview: mode == "preview"}
			if mode == "retained_add" {
				request.Path, request.Expected = "", nil
			} else if mode != "preview" && mode != "recovery" {
				t.Fatal("invalid intent FIFO helper mode")
			}
			// Initial evidence must refuse before a runner, note author or
			// workspace configuration can be needed. No cold database setup
			// belongs inside this bounded read-only subprocess check.
			var actual protocol.AgentWorkspaceBinding
			actual, _, err = prepareAgentWorkspace(context.Background(), nil, CreateOptions{}, request, true)
			if actual != (protocol.AgentWorkspaceBinding{}) {
				t.Fatal("FIFO supplied an execution binding")
			}
		}
		if err == nil || strings.Contains(err.Error(), dataDir) {
			t.Fatal("FIFO was accepted or exposed a private path", err)
		}
		return
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"inspection", "preview", "recovery", "retained_add"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			dataDir := t.TempDir()
			file := filepath.Join(dataDir, "workspace.json")
			if err := unix.Mkfifo(file, 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(file)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestAgentWorkspaceIntentInitialReadFIFO$")
			cmd.Env = append(os.Environ(), marker+"="+mode, marker+"_DIR="+dataDir)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("intent FIFO read failed or blocked: %v (%v)\n%s", err, ctx.Err(), out)
			}
			after, err := os.Lstat(file)
			if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
				t.Fatal("FIFO refusal replaced or repaired retained evidence", err)
			}
		})
	}
}

func TestAgentWorkspaceIntentInitialReadPreservesRegularEvidence(t *testing.T) {
	for _, kind := range []string{"native", "hardlink", "large_private_extension"} {
		t.Run(kind, func(t *testing.T) {
			options, request, runner := agentWorkspaceFixture(t)
			binding, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(request.DataDir, "workspace.json")
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "large_private_extension" {
				var object map[string]json.RawMessage
				if err := json.Unmarshal(data, &object); err != nil {
					t.Fatal(err)
				}
				object["private_extension"], err = json.Marshal(strings.Repeat("x", protocol.AgentMaxFrameBytes+1))
				if err != nil {
					t.Fatal(err)
				}
				data, err = json.Marshal(object)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, data, 0600); err != nil {
					t.Fatal(err)
				}
			} else if kind == "hardlink" {
				if err := os.Link(file, file+".link"); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if note, err := AgentWorkspaceNote(request.ID, request.DataDir, binding); err != nil || note == nil {
				t.Fatal("valid retained ownership inspection failed", err)
			}
			request.Path, request.Expected, request.Preview = binding.Path, &binding, true
			if actual, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true); err != nil || actual != binding {
				t.Fatal("valid retained ownership preview failed", actual, err)
			}
			request.Preview = false
			if actual, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true); err != nil || actual != binding {
				t.Fatal("valid retained ownership recovery failed", actual, err)
			}
			after, statErr := os.Stat(file)
			preserved, readErr := os.ReadFile(file)
			if statErr != nil || readErr != nil || !os.SameFile(before, after) || !bytes.Equal(data, preserved) {
				t.Fatal("regular ownership evidence was rewritten", statErr, readErr)
			}
		})
	}
}
