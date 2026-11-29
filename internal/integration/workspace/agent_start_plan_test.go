package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
	"radar/internal/workspacelease"
)

func workspaceStartPlanFixture(t *testing.T) (*CreateOptions, integration.AgentWorkspaceRequest, *recreationRunner) {
	t.Helper()
	options, req, runner := agentWorkspaceFixture(t)
	binding, _, err := prepareAgentWorkspace(context.Background(), runner, options, req, true)
	if err != nil {
		t.Fatal(err)
	}
	req.Path, req.Expected = binding.Path, &binding
	return &options, req, runner
}
func mustWorkspaceStartPlan(t *testing.T, options *CreateOptions, req integration.AgentWorkspaceRequest, runner Runner) agentWorkspaceStartPlan {
	t.Helper()
	p, err := captureAgentWorkspaceStart(context.Background(), runner, func() (CreateOptions, error) { return *options, nil }, req)
	if err != nil || p == nil {
		t.Fatal("native capture failed", err)
	}
	return p.(agentWorkspaceStartPlan)
}
func workspaceStartEffects(r *recreationRunner) map[string]int {
	result := map[string]int{}
	for _, op := range []string{"create", "rm", "exec", "stop"} {
		result[op] = countAgentCalls(r, op)
	}
	return result
}
func assertWorkspaceStartNoEffects(t *testing.T, r *recreationRunner, before map[string]int) {
	t.Helper()
	for op, count := range before {
		if countAgentCalls(r, op) != count {
			t.Error("refusal/capture caused runtime effects", op)
		}
	}
}
func requireWorkspaceStartRefusal(t *testing.T, p agentWorkspaceStartPlan, ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) {
	t.Helper()
	binding, err := p.Execute(ctx, complete)
	if err == nil || binding != (protocol.AgentWorkspaceBinding{}) || err.Error() != agentWorkspaceStartUnavailable().Error() {
		t.Fatal("refusal exposed a binding or private native error", binding, err)
	}
}

func TestAgentWorkspaceStartPlanCapturesOnceAndCompletesUnderNativeAdmission(t *testing.T) {
	for _, mode := range []string{"running", "stopped", "missing"} {
		t.Run(mode, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			binding := *req.Expected
			if mode == "stopped" {
				s := runner.live[binding.Sandbox]
				s.Status = "stopped"
				runner.live[binding.Sandbox] = s
			}
			if mode == "missing" {
				delete(runner.live, binding.Sandbox)
			}
			intent := filepath.Join(req.DataDir, "workspace.json")
			before, _ := os.ReadFile(intent)
			effects := workspaceStartEffects(runner)
			p := mustWorkspaceStartPlan(t, options, req, runner)
			copy := p
			if p.Binding() != binding || p.ExpiresAt().Before(time.Now()) || p.ExpiresAt().After(time.Now().Add(31*time.Second)) || p.RetainedBytes() < 65536 || p.RetainedBytes() > 9*1024*1024 {
				t.Fatal("invalid retention metadata", p.Binding(), p.ExpiresAt(), p.RetainedBytes())
			}
			encoded, err := json.Marshal(p)
			if err != nil || string(encoded) != "{}" {
				t.Fatal("private capture serialized", string(encoded), err)
			}
			assertWorkspaceStartNoEffects(t, runner, effects)
			after, _ := os.ReadFile(intent)
			if !bytes.Equal(before, after) {
				t.Fatal("capture rewrote ownership")
			}
			if release, err := workspacelease.Acquire(binding.Path, true); err != nil {
				t.Fatal("capture acquired a lease", err)
			} else {
				release()
			}
			// Returned values and caller-owned request pointers are not retained authority.
			view := p.Binding()
			view.ID = "unrelated"
			req.Expected.ID = "changed-caller-pointer"
			calls := 0
			actual, err := p.Execute(context.Background(), func(ctx context.Context, got protocol.AgentWorkspaceBinding) error {
				calls++
				if got != binding || workspaceStartExpired(ctx) {
					t.Fatal("invalid completion binding/context", got)
				}
				assertAgentPreparationAdmissionHeld(t, options.WorkspaceRoot, binding)
				return nil
			})
			if err != nil || actual != binding || calls != 1 {
				t.Fatal("native retained preparation failed", actual, calls, err)
			}
			after, _ = os.ReadFile(intent)
			if !bytes.Equal(before, after) {
				t.Fatal("application rewrote ownership")
			}
			effects = workspaceStartEffects(runner)
			requireWorkspaceStartRefusal(t, copy, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { t.Fatal("copy replayed"); return nil })
			assertWorkspaceStartNoEffects(t, runner, effects)
			if release, err := workspacelease.Acquire(binding.Path, true); err != nil {
				t.Fatal("admission leaked", err)
			} else {
				release()
			}
		})
	}
}

func TestAgentWorkspaceStartPlanCaptureRefusesUnavailableOrAmbiguousInput(t *testing.T) {
	for _, kind := range []string{"nil_expected", "wrong_binding", "wrong_agent", "explicit", "initial_add", "preview", "plan_id", "note", "complete", "relative_data", "noncanonical_data", "relative_path", "missing", "symlink", "fifo", "oversized", "cancelled", "absolute_expired", "option_failure", "oversized_options"} {
		t.Run(kind, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			effects := workspaceStartEffects(runner)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var captureCtx context.Context = ctx
			file := filepath.Join(req.DataDir, "workspace.json")
			switch kind {
			case "nil_expected":
				req.Expected = nil
			case "wrong_binding":
				req.Expected.ID = "different"
			case "wrong_agent":
				req.ID = "unrelated"
			case "explicit":
				req.DataDir = t.TempDir()
			case "initial_add":
				req.Expected = nil
				req.Path = ""
			case "preview":
				req.Preview = true
			case "plan_id":
				req.PlanID = "not-consent"
			case "note":
				req.Note = []byte(`{"path":"private"}`)
			case "complete":
				req.Complete = func(context.Context, protocol.AgentWorkspaceBinding) error {
					t.Fatal("capture invoked completion")
					return nil
				}
			case "relative_data":
				req.DataDir = "relative"
			case "noncanonical_data":
				req.DataDir += "/../" + filepath.Base(req.DataDir)
			case "relative_path":
				req.Path = "relative"
			case "missing":
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
			case "symlink", "fifo":
				if err := os.Rename(file, file+".original"); err != nil {
					t.Fatal(err)
				}
				var err error
				if kind == "symlink" {
					err = os.Symlink(file+".original", file)
				} else {
					err = unix.Mkfifo(file, 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
			case "oversized":
				if err := os.WriteFile(file, bytes.Repeat([]byte(" "), agentWorkspaceStartLimit+1), 0600); err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				cancel()
			case "absolute_expired":
				captureCtx = delayedRepositoryPolicyDeadline{Context: ctx, deadline: time.Now().Add(-time.Second)}
			case "oversized_options":
				options.Model = strings.Repeat("private", agentWorkspaceStartLimit)
			}
			p, err := captureAgentWorkspaceStart(captureCtx, runner, func() (CreateOptions, error) {
				if kind == "option_failure" {
					return CreateOptions{}, errors.New("private option failure")
				}
				return *options, nil
			}, req)
			if err == nil || p != nil || err.Error() != agentWorkspaceStartUnavailable().Error() {
				t.Fatal("unsafe capture accepted or leaked private paths", p, err)
			}
			assertWorkspaceStartNoEffects(t, runner, effects)
		})
	}
}

func TestAgentWorkspaceStartPlanConsumesEveryRefusalAndPreservesConcurrentEvidence(t *testing.T) {
	for _, kind := range []string{"nil_complete", "cancelled", "absolute_expired", "expired", "busy_anchor", "busy_sandbox", "busy_anchor_writer", "busy_sandbox_writer", "intent_format", "intent_extension", "intent_replace", "intent_fifo", "intent_symlink", "intent_missing", "directory_replace", "root_replace", "option_model", "option_slice", "registry_session", "registry_recipe", "registry_note", "private_plan_flag", "private_request_flag", "native_state"} {
		t.Run(kind, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			options.SandboxReadyCommand = []string{"true"}
			p := mustWorkspaceStartPlan(t, options, req, runner)
			file := filepath.Join(req.DataDir, "workspace.json")
			data, _ := os.ReadFile(file)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var applyCtx context.Context = ctx
			calls := 0
			complete := func(context.Context, protocol.AgentWorkspaceBinding) error { calls++; return nil }
			switch kind {
			case "nil_complete":
				complete = nil
			case "cancelled":
				cancel()
			case "absolute_expired":
				applyCtx = delayedRepositoryPolicyDeadline{Context: ctx, deadline: time.Now().Add(-time.Second)}
			case "expired":
				p.capture.expires = time.Now().Add(-time.Second)
			case "busy_anchor", "busy_sandbox", "busy_anchor_writer", "busy_sandbox_writer":
				var release func()
				var err error
				if kind == "busy_anchor_writer" {
					release, err = workspacelease.AcquireMutation(req.Path)
				} else if kind == "busy_sandbox_writer" {
					release, err = workspacelease.AcquireSandboxMutation(req.Expected.Sandbox)
				} else if kind == "busy_anchor" {
					release, err = workspacelease.Acquire(req.Path, true)
				} else {
					release, err = workspacelease.AcquireSandbox(req.Expected.Sandbox, true)
				}
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			case "intent_format":
				if err := os.WriteFile(file, append(data, '\n'), 0600); err != nil {
					t.Fatal(err)
				}
			case "intent_extension":
				var object map[string]json.RawMessage
				if err := json.Unmarshal(data, &object); err != nil {
					t.Fatal(err)
				}
				object["private_extension"] = json.RawMessage(`{"new":true}`)
				changed, _ := json.MarshalIndent(object, "", "  ")
				if err := os.WriteFile(file, changed, 0600); err != nil {
					t.Fatal(err)
				}
			case "intent_replace":
				if err := os.WriteFile(file+".new", data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(file+".new", file); err != nil {
					t.Fatal(err)
				}
			case "intent_fifo", "intent_symlink":
				if err := os.Rename(file, file+".original"); err != nil {
					t.Fatal(err)
				}
				var err error
				if kind == "intent_fifo" {
					err = unix.Mkfifo(file, 0600)
				} else {
					err = os.Symlink(file+".original", file)
				}
				if err != nil {
					t.Fatal(err)
				}
			case "intent_missing":
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
			case "directory_replace", "root_replace":
				old := req.DataDir
				if kind == "root_replace" {
					old = filepath.Dir(old)
				}
				if err := os.Rename(old, old+".original"); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(req.DataDir, 0700); err != nil {
					t.Fatal(err)
				}
				from := filepath.Join(old+".original", "workspace.json")
				if kind == "root_replace" {
					from = filepath.Join(old+".original", filepath.Base(req.DataDir), "workspace.json")
				}
				if err := os.Link(from, file); err != nil {
					t.Fatal(err)
				}
			case "option_model":
				options.Model = "changed-private-model"
			case "option_slice":
				options.SandboxReadyCommand[0] = "changed-private-command"
			case "registry_session", "registry_recipe", "registry_note":
				if err := workspacegroup.Update(options.WorkspaceRoot, func(r *workspacegroup.Registry) error {
					w := &r.Workspaces[0]
					if kind == "registry_session" {
						w.SessionName = "changed"
					} else if kind == "registry_recipe" {
						w.Sandbox.ReadyCommand = []string{"changed"}
					} else {
						w.NoteLinkingKey = "radar.agent:changed"
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			case "private_plan_flag":
				p.capture.native.plan.forkSession = "changed-private-flag"
			case "private_request_flag":
				p.capture.native.request.creating = !p.capture.native.request.creating
			case "native_state":
				delete(runner.live, req.Expected.Sandbox)
			}
			// Read only regular evidence: unsafe leaves must remain untouched, not hung.
			info, _ := os.Lstat(file)
			var want []byte
			if info != nil && info.Mode().IsRegular() {
				want, _ = os.ReadFile(file)
			}
			registry, _ := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
			effects := workspaceStartEffects(runner)
			requireWorkspaceStartRefusal(t, p, applyCtx, complete)
			if calls != 0 {
				t.Fatal("refusal reached startup continuation", calls)
			}
			assertWorkspaceStartNoEffects(t, runner, effects)
			if info != nil {
				after, err := os.Lstat(file)
				if err != nil || !os.SameFile(info, after) {
					t.Fatal("refusal replaced concurrent intent", err)
				}
				if want != nil {
					after, _ := os.ReadFile(file)
					if !bytes.Equal(want, after) {
						t.Fatal("refusal rewrote concurrent intent")
					}
				}
			} else if _, err := os.Lstat(file); !os.IsNotExist(err) {
				t.Fatal("refusal repaired missing evidence", err)
			}
			afterRegistry, _ := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
			if !bytes.Equal(registry, afterRegistry) {
				t.Fatal("refusal rewrote workspace registry")
			}
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("refused plan replayed")
				return nil
			})
		})
	}
}

func TestAgentWorkspaceStartPlanLateNativeAndContinuationFailuresNeverRestoreAdmission(t *testing.T) {
	for _, kind := range []string{"native_error", "completion_error", "completion_cancelled", "late_expiry", "intent_during_plan", "intent_during_completion", "registry_during_completion", "panic"} {
		t.Run(kind, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			p := mustWorkspaceStartPlan(t, options, req, runner)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			if kind == "native_error" {
				runner.failReady = req.Expected.Sandbox
			}
			if kind == "intent_during_plan" {
				changed := false
				runner.beforeRun = func(args []string) {
					if !changed && args[0] == "ls" {
						changed = true
						changeAgentWorkspaceIntent(t, filepath.Join(req.DataDir, "workspace.json"), "same_identity_rewrite")
					}
				}
			}
			complete := func(context.Context, protocol.AgentWorkspaceBinding) error {
				calls++
				assertAgentPreparationAdmissionHeld(t, options.WorkspaceRoot, *req.Expected)
				switch kind {
				case "completion_error":
					return errors.New("private startup error")
				case "completion_cancelled":
					cancel()
				case "late_expiry":
					p.capture.expires = time.Now().Add(-time.Second)
				case "intent_during_completion":
					changeAgentWorkspaceIntent(t, filepath.Join(req.DataDir, "workspace.json"), "same_identity_rewrite")
				case "registry_during_completion":
					if err := workspacegroup.Update(options.WorkspaceRoot, func(r *workspacegroup.Registry) error { r.Workspaces[0].SessionName = "concurrent"; return nil }); err != nil {
						t.Fatal(err)
					}
				case "panic":
					panic("fixture startup interrupted")
				}
				return nil
			}
			if kind == "panic" {
				func() {
					defer func() {
						if recover() == nil {
							t.Fatal("startup panic disappeared")
						}
					}()
					_, _ = p.Execute(ctx, complete)
				}()
			} else {
				requireWorkspaceStartRefusal(t, p, ctx, complete)
			}
			want := 1
			if kind == "native_error" || kind == "intent_during_plan" {
				want = 0
			}
			if calls != want {
				t.Fatal("unexpected completion count", calls, want)
			}
			effects := workspaceStartEffects(runner)
			requireWorkspaceStartRefusal(t, p, context.Background(), complete)
			assertWorkspaceStartNoEffects(t, runner, effects)
			if release, err := workspacelease.Acquire(req.Path, true); err != nil {
				t.Fatal("failure leaked native admission", err)
			} else {
				release()
			}
			if _, _, found, err := RegisteredWorkspace(req.Path, options.WorkspaceRoot); err != nil || !found {
				t.Fatal("failure removed retained workspace", found, err)
			}
		})
	}
}

func TestAgentWorkspaceStartPlanZeroIsUnavailable(t *testing.T) {
	var p agentWorkspaceStartPlan
	if p.Binding() != (protocol.AgentWorkspaceBinding{}) || !p.ExpiresAt().IsZero() || p.RetainedBytes() != 0 {
		t.Fatal("zero plan has authority")
	}
	requireWorkspaceStartRefusal(t, p, context.Background(), nil)
}

// Active shared cleanup protection remains compatible with native preparation;
// only cleanup exclusivity and another writer must block it.
func TestAgentWorkspaceStartPlanPreservesSharedLeaseCompatibility(t *testing.T) {
	for _, resource := range []string{"anchor", "sandbox"} {
		t.Run(resource, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			req.Note = make([]byte, 0, 1024*1024)
			p := mustWorkspaceStartPlan(t, options, req, runner)
			if p.capture.req.Note != nil {
				t.Fatal("capture retained caller note backing allocation")
			}
			var release func()
			var err error
			if resource == "anchor" {
				release, err = workspacelease.Acquire(req.Path, false)
			} else {
				release, err = workspacelease.AcquireSandbox(req.Expected.Sandbox, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			called := 0
			got, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { called++; return nil })
			if err != nil || got != *req.Expected || called != 1 {
				t.Fatal("compatible shared lease blocked native preparation", got, called, err)
			}
		})
	}
}
