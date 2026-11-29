package agentservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func initialStartupManager(t *testing.T) *Manager {
	t.Helper()
	return New(workspaceFixture{
		lookup: func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
			t.Error("unsafe initial registration reached workspace/runner inspection")
			return protocol.AgentWorkspaceBinding{}, errors.New("fixture unavailable")
		},
		prepare: func(context.Context, integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
			t.Error("unsafe initial registration reached workspace planning")
			return protocol.AgentWorkspaceBinding{}, integration.WorkspaceReconcilePlan{}, errors.New("fixture unavailable")
		},
	})
}

func TestNativeStartupInitialRegistrationRefusesUnsafeEvidence(t *testing.T) {
	for _, operation := range []string{"start", "restart"} {
		for _, mode := range []string{"preview", "apply"} {
			for _, kind := range []string{"symlink", "dangling_symlink", "directory", "missing", "root_symlink", "instance_symlink"} {
				t.Run(operation+"/"+mode+"/"+kind, func(t *testing.T) {
					reg := probeFixture(t)
					dir, _ := instanceDir(reg.ID)
					file := filepath.Join(dir, "registration.json")
					original, err := os.ReadFile(file)
					if err != nil {
						t.Fatal(err)
					}
					private := filepath.Join(dir, "private-registration.json")
					if strings.HasSuffix(kind, "_symlink") && kind != "dangling_symlink" {
						anchor := dir
						if kind == "root_symlink" {
							anchor = filepath.Dir(dir)
						}
						if err := os.Rename(anchor, anchor+".private"); err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink(anchor+".private", anchor); err != nil {
							t.Fatal(err)
						}
						private = file
					} else {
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
						}
						if err != nil {
							t.Fatal(err)
						}
					}
					before := registrationAdmissionSnapshot(t, file)
					manager := initialStartupManager(t)
					retry := retryState{attempts: 3, problem: "retained retry evidence"}
					manager.retry[reg.ID] = retry
					value, err := manager.Handle(context.Background(), protocol.AgentRequest{ID: reg.ID, Operation: operation, Preview: mode == "preview"})
					if err == nil || len(value) != 0 || strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), "private-registration") {
						t.Error("unsafe registration accepted or exposed a private I/O path", err)
					}
					after := registrationAdmissionSnapshot(t, file)
					preserved, readErr := os.ReadFile(private)
					if !sameStopFile(before.info, after.info) || !bytes.Equal(before.data, after.data) || before.link != after.link || readErr != nil || !bytes.Equal(original, preserved) || manager.retry[reg.ID] != retry {
						t.Fatal("refusal repaired registration or changed private/retry evidence", readErr)
					}
					for _, name := range []string{"pid", "runner.log"} {
						if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
							t.Fatal("refusal created runner evidence", name, err)
						}
					}
				})
			}
		}
	}
}

// Reexecute the compiled test binary: a blocking initial FIFO read must be
// killed/collected, never strand the package or depend on an executable TMPDIR.
func TestNativeStartupInitialRegistrationFIFO(t *testing.T) {
	const marker = "RADAR_TEST_START_REGISTRATION_FIFO"
	if operation := os.Getenv(marker); operation != "" {
		manager := initialStartupManager(t)
		value, err := manager.Handle(context.Background(), protocol.AgentRequest{ID: "worker", Operation: operation, Preview: os.Getenv(marker+"_PREVIEW") == "true"})
		if err == nil || len(value) != 0 || strings.Contains(err.Error(), os.Getenv("RADAR_AGENT_ROOT")) {
			t.Fatal("FIFO initial registration accepted or exposed a private path", err)
		}
		return
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"start", "restart"} {
		for _, mode := range []string{"preview", "apply"} {
			t.Run(operation+"/"+mode, func(t *testing.T) {
				reg := probeFixture(t)
				dir, _ := instanceDir(reg.ID)
				file := filepath.Join(dir, "registration.json")
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
				if err := unix.Mkfifo(file, 0600); err != nil {
					t.Fatal(err)
				}
				before, err := os.Lstat(file)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, binary, "-test.run=^TestNativeStartupInitialRegistrationFIFO$")
				cmd.Env = append(os.Environ(), marker+"="+operation, marker+"_PREVIEW="+map[bool]string{true: "true", false: "false"}[mode == "preview"])
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("initial registration FIFO blocked or failed; child killed/collected: %v (%v)\n%s", err, ctx.Err(), output)
				}
				after, err := os.Lstat(file)
				if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
					t.Fatal("FIFO refusal changed retained evidence", err)
				}
			})
		}
	}
}

func TestNativeStartupInitialRegistrationRegularControls(t *testing.T) {
	for _, operation := range []string{"start", "restart"} {
		for _, mode := range []string{"preview", "apply"} {
			for _, kind := range []string{"native", "hardlink", "private_extension"} {
				t.Run(operation+"/"+mode+"/"+kind, func(t *testing.T) {
					reg := probeFixture(t)
					dir, _ := instanceDir(reg.ID)
					file := filepath.Join(dir, "registration.json")
					if kind == "hardlink" {
						if err := os.Link(file, file+".link"); err != nil {
							t.Fatal(err)
						}
					} else if kind == "private_extension" {
						data, err := os.ReadFile(file)
						if err != nil {
							t.Fatal(err)
						}
						var object map[string]json.RawMessage
						if err := json.Unmarshal(data, &object); err != nil {
							t.Fatal(err)
						}
						object["private_extension"] = json.RawMessage(`{"entrypoint":"unrelated","nested":{"desired":null},"padding":"` + strings.Repeat("x", 64*1024) + `"}`)
						if err := atomicJSON(file, object); err != nil {
							t.Fatal(err)
						}
					}
					prepared := 0
					manager := New(workspaceFixture{
						lookup: func(context.Context, string) (protocol.AgentWorkspaceBinding, error) { return reg.Workspace, nil },
						prepare: func(_ context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
							prepared++
							if !req.Preview {
								nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"worker"}`, nativeStatusSnapshot(reg))
							}
							return reg.Workspace, integration.WorkspaceReconcilePlan{PlanID: strings.Repeat("a", 64)}, nil
						},
					})
					value, err := manager.Handle(context.Background(), protocol.AgentRequest{ID: reg.ID, Operation: operation, Preview: mode == "preview"})
					if err != nil || len(value) == 0 || prepared != 1 {
						t.Fatal("regular initial registration was refused or replanned", err, prepared)
					}
				})
			}
		}
	}
}
