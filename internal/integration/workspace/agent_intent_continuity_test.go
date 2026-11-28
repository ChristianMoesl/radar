package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func changeAgentWorkspaceIntent(t *testing.T, path, kind string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if kind == "missing" {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return nil
	}
	var intent agentWorkspaceIntent
	if err := json.Unmarshal(data, &intent); err != nil {
		t.Fatal(err)
	}
	switch kind {
	case "identity":
		intent.AgentID = "private-unrelated-agent"
		data, err = json.Marshal(intent)
	case "ambiguous":
		data = []byte(strings.Replace(string(data), "{", `{"AGENT_ID":"private-unrelated-agent",`, 1))
	case "same_identity_rewrite":
		// Reformatting is not proof the original private evidence stayed current.
		data = append(data, '\n')
	default:
		t.Fatal("unknown intent drift fixture", kind)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return data
}

func assertAgentIntentPreserved(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if want == nil {
		if !os.IsNotExist(err) {
			t.Error("missing concurrent intent was recreated", err)
		}
	} else if err != nil || !bytes.Equal(got, want) {
		t.Error("concurrent intent was normalized, repaired or overwritten", err)
	}
}

func TestAgentWorkspaceIntentContinuityBeforePlanAdmission(t *testing.T) {
	for _, mode := range []string{"preview", "stopped", "missing", "retained_add"} {
		for _, kind := range []string{"identity", "ambiguous", "missing", "same_identity_rewrite"} {
			t.Run(mode+"/"+kind, func(t *testing.T) {
				options, request, base := agentWorkspaceFixture(t)
				binding, _, err := prepareAgentWorkspace(context.Background(), base, options, request, true)
				if err != nil {
					t.Fatal(err)
				}
				request.Path, request.Expected, request.Preview = binding.Path, &binding, mode == "preview"
				if mode == "retained_add" {
					request.Path, request.Expected = "", nil
				}
				if mode == "missing" {
					delete(base.live, binding.Sandbox)
				} else {
					live := base.live[binding.Sandbox]
					live.Status = "stopped"
					base.live[binding.Sandbox] = live
				}
				file := filepath.Join(request.DataDir, "workspace.json")
				original, _ := os.ReadFile(file)
				registry, _ := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
				var changed []byte
				injected, completed := false, 0
				runner := &agentNotePlanningRunner{Runner: base, beforePlan: func() {
					injected = true
					changed = changeAgentWorkspaceIntent(t, file, kind)
				}}
				if request.Expected != nil {
					request.Complete = func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil }
				}
				calls := len(base.calls)
				actual, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
				if !injected {
					t.Fatal("fixture did not reach planning", err)
				}
				if err == nil || !strings.Contains(err.Error(), "ownership intent changed or unavailable") || strings.Contains(err.Error(), "private-") || actual != (protocol.AgentWorkspaceBinding{}) || completed != 0 {
					t.Error("changed retained intent authorized planning or runner completion", actual, completed, err)
				}
				for _, call := range base.calls[calls:] {
					if call.name == "sbx" && len(call.args) > 0 && (call.args[0] == "create" || call.args[0] == "rm" || call.args[0] == "exec") {
						t.Error("changed intent entered runtime effects", call.args[0])
					}
				}
				assertAgentIntentPreserved(t, file, changed)
				after, _ := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
				if !bytes.Equal(registry, after) {
					t.Error("refused intent drift changed registration")
				}
				// Restore only this fixture's injected drift. Refusal must release
				// native admission and leave normal original recovery available.
				if err := os.WriteFile(file, original, 0600); err != nil {
					t.Fatal(err)
				}
				request.Preview = false
				if actual, _, err := prepareAgentWorkspace(context.Background(), base, options, request, true); err != nil || actual != binding {
					t.Fatal("intent refusal leaked native admission or broke recovery", actual, err)
				}
			})
		}
	}
}

func TestAgentWorkspaceIntentContinuityThroughNativeCompletion(t *testing.T) {
	for _, state := range []string{"new", "stopped", "missing"} {
		for _, phase := range []string{"provision", "resume", "verify", "runner"} {
			if (state == "new" && phase == "runner") || (state == "stopped" && phase == "provision") {
				continue
			}
			for _, kind := range []string{"identity", "missing"} {
				t.Run(state+"/"+phase+"/"+kind, func(t *testing.T) {
					options, request, base := agentWorkspaceFixture(t)
					request.Preview = true
					binding, _, err := prepareAgentWorkspace(context.Background(), base, options, request, true)
					if err != nil {
						t.Fatal(err)
					}
					request.Preview = false
					if state != "new" {
						binding, _, err = prepareAgentWorkspace(context.Background(), base, options, request, true)
						if err != nil {
							t.Fatal(err)
						}
						request.Path, request.Expected = binding.Path, &binding
						if state == "missing" {
							delete(base.live, binding.Sandbox)
						} else {
							live := base.live[binding.Sandbox]
							live.Status = "stopped"
							base.live[binding.Sandbox] = live
						}
					}
					file := filepath.Join(request.DataDir, "workspace.json")
					injected, resumed, verified, completed := false, false, false, 0
					var changed []byte
					change := func() {
						t.Helper()
						if injected {
							t.Fatal("fixture repeated its ownership drift")
						}
						injected = true
						assertAgentPreparationAdmissionHeld(t, options.WorkspaceRoot, binding)
						changed = changeAgentWorkspaceIntent(t, file, kind)
					}
					if state != "new" {
						request.Complete = func(context.Context, protocol.AgentWorkspaceBinding) error {
							completed++
							if phase == "runner" {
								change()
							}
							return nil
						}
					}
					runner := activationRunner{Runner: base, run: func(ctx context.Context, cwd, name string, args ...string) (string, error) {
						out, err := base.Run(ctx, cwd, name, args...)
						if err != nil || name != "sbx" || len(args) == 0 {
							return out, err
						}
						if args[0] == "create" && phase == "provision" {
							change()
						}
						if len(args) == 5 && args[0] == "exec" && args[4] == "true" {
							resumed = true
							if phase == "resume" {
								change()
							}
						}
						if resumed && args[0] == "ls" {
							verified = true
							if phase == "verify" {
								change()
							}
						}
						return out, nil
					}}
					actual, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
					if !injected {
						t.Fatal("fixture never reached ownership-drift boundary", err)
					}
					if err == nil || !strings.Contains(err.Error(), "ownership intent changed or unavailable") || actual != (protocol.AgentWorkspaceBinding{}) {
						t.Error("completion certified changed or unavailable ownership", actual, err)
					}
					wantCalls := 0
					if phase == "runner" {
						wantCalls = 1
					}
					if completed != wantCalls || (phase == "provision" && resumed) || (phase == "resume" && verified) {
						t.Error("intent drift continued later native completion", resumed, verified, completed)
					}
					assertAgentIntentPreserved(t, file, changed)
					// Already accepted native effects are not rolled back and do not
					// establish safe retry or prove the runner/runtime absent.
					if _, _, found, err := RegisteredWorkspace(binding.Path, options.WorkspaceRoot); err != nil || !found {
						t.Error("intent refusal discarded accepted registration", err)
					}
					if release, err := acquireWorkspaceLeases(context.Background(), workspacegroup.Workspace{Path: binding.Path, Sandbox: &workspacegroup.Sandbox{Name: binding.Sandbox}}); err != nil {
						t.Error("intent refusal leaked workspace admission", err)
					} else {
						release()
					}
				})
			}
		}
	}
}

func TestAgentWorkspaceIntentContinuityNewPreviewDoesNotAdoptConcurrentIntent(t *testing.T) {
	options, request, base := agentWorkspaceFixture(t)
	request.Preview = true
	file := filepath.Join(request.DataDir, "workspace.json")
	concurrent := []byte(`{"private_extension":"other-owner"}`)
	runner := &agentNotePlanningRunner{Runner: base, beforePlan: func() {
		if err := os.MkdirAll(request.DataDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, concurrent, 0600); err != nil {
			t.Fatal(err)
		}
	}}
	actual, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
	if err == nil || !strings.Contains(err.Error(), "ownership intent changed or unavailable") || actual != (protocol.AgentWorkspaceBinding{}) {
		t.Error("new preview ignored concurrent ownership publication", actual, err)
	}
	assertAgentIntentPreserved(t, file, concurrent)
	if countAgentCalls(base, "create")+countAgentCalls(base, "rm")+countAgentCalls(base, "exec") != 0 {
		t.Error("preview entered runtime mutation")
	}
}

func TestAgentWorkspaceIntentContinuityUnchangedPrivateEvidence(t *testing.T) {
	options, request, runner := agentWorkspaceFixture(t)
	binding, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(request.DataDir, "workspace.json")
	original, _ := os.ReadFile(file)
	// Unknown private extensions, including their own duplicate members, are
	// not interpreted authority. Stable original bytes remain supported.
	original = []byte(strings.Replace(string(original), "{", `{"private_extension":{"value":1,"value":2},`, 1))
	if err := os.WriteFile(file, original, 0600); err != nil {
		t.Fatal(err)
	}
	request.Path, request.Expected = binding.Path, &binding
	completed := 0
	request.Complete = func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil }
	actual, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
	if err != nil || actual != binding || completed != 1 {
		t.Fatal("stable native intent/private extensions rejected", actual, completed, err)
	}
	assertAgentIntentPreserved(t, file, original)
}

func TestAgentWorkspaceIntentContinuityUnsafeReplacementRefused(t *testing.T) {
	for _, kind := range []string{"symlink", "fifo", "directory", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			options, request, base := agentWorkspaceFixture(t)
			binding, _, err := prepareAgentWorkspace(context.Background(), base, options, request, true)
			if err != nil {
				t.Fatal(err)
			}
			request.Path, request.Expected, request.Preview = binding.Path, &binding, true
			file := filepath.Join(request.DataDir, "workspace.json")
			original, _ := os.ReadFile(file)
			runner := &agentNotePlanningRunner{Runner: base, beforePlan: func() {
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "symlink":
					target := filepath.Join(t.TempDir(), "same-intent.json")
					if err := os.WriteFile(target, original, 0600); err != nil {
						t.Fatal(err)
					}
					err = os.Symlink(target, file)
				case "fifo":
					err = unix.Mkfifo(file, 0600)
				case "directory":
					err = os.Mkdir(file, 0700)
				case "oversized":
					err = os.WriteFile(file, append(original, bytes.Repeat([]byte(" "), 1<<20)...), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
			}}
			actual, _, err := prepareAgentWorkspace(context.Background(), runner, options, request, true)
			if err == nil || !strings.Contains(err.Error(), "ownership intent changed or unavailable") || actual != (protocol.AgentWorkspaceBinding{}) {
				t.Error("substituted ownership leaf supplied a usable preview", actual, err)
			}
			info, err := os.Lstat(file)
			if err != nil {
				t.Fatal("refusal removed concurrent evidence", err)
			}
			if (kind == "symlink" && info.Mode()&os.ModeSymlink == 0) || (kind == "fifo" && info.Mode()&os.ModeNamedPipe == 0) || (kind == "directory" && !info.IsDir()) || (kind == "oversized" && info.Size() != int64(len(original)+(1<<20))) {
				t.Error("refusal replaced concurrent evidence")
			}
		})
	}
}
