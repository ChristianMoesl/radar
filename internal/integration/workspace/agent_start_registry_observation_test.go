package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
	"radar/internal/workspacelease"
)

func registryStartObservationFixture(t *testing.T) (agentWorkspaceStartPlan, string, workspacegroup.Workspace, workspacegroup.Workspace) {
	t.Helper()
	anchor := filepath.Join(t.TempDir(), "workspace")
	binding := protocol.AgentWorkspaceBinding{ID: workspacegroup.ID(anchor), Path: anchor, Mode: "local"}
	original := workspacegroup.Workspace{ID: binding.ID, Name: "fixture", Path: anchor, Members: []workspacegroup.Member{}}
	final := original
	final.Model = "PRIVATE-final-model"
	encode := func(record workspacegroup.Workspace) string {
		t.Helper()
		record, err := workspacegroup.RegistrationSnapshot(record)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	root := filepath.Join(t.TempDir(), "registry")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	preview, err := integration.NewAgentStartRegistryPreview(anchor, integration.AgentStartRegistryTarget{Path: workspacegroup.Path(root), WorkspaceID: binding.ID, Record: encode(original)}, []integration.AgentStartRegistryWrite{{Phase: integration.AgentStartRegistryBeforeRuntime, Record: encode(original)}, {Phase: integration.AgentStartRegistryAfterSetup, Record: encode(final)}})
	if err != nil {
		t.Fatal(err)
	}
	p := agentWorkspaceStartPlan{capture: &agentWorkspaceStartCapture{binding: binding, registry: preview, consumed: true, registryObservationReady: true, expires: time.Now().Add(30 * time.Second)}}
	return p, root, original, final
}

func writeStartObservationRegistry(t *testing.T, root string, records ...workspacegroup.Workspace) {
	t.Helper()
	raw, err := json.Marshal(workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: records})
	if err != nil {
		t.Fatal(err)
	}
	path := workspacegroup.Path(root)
	if err := os.WriteFile(path+".next", raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".next", path); err != nil {
		t.Fatal(err)
	}
}

func TestAgentWorkspaceStartRegistryIndependentObservation(t *testing.T) {
	for _, kind := range []string{"final", "external_final", "already_equal", "formatting", "unrelated_root_write", "other_record", "original", "changed_target", "missing_target", "missing_file", "missing_root", "file_symlink", "root_symlink", "fifo", "directory", "invalid", "oversized", "unsupported", "duplicate_target", "unknown_policy", "wrong_registry_filename", "root_replaced_during_probe", "root_mode_during_probe", "file_replaced_during_probe", "file_mode_during_probe", "record_changed_during_probe", "late_record_drift", "cancel_before", "cancel_during_probe", "expired_before", "expired_during_probe"} {
		t.Run(kind, func(t *testing.T) {
			p, root, original, final := registryStartObservationFixture(t)
			path := workspacegroup.Path(root)
			writeStartObservationRegistry(t, root, final)
			if kind == "already_equal" {
				target, _ := p.capture.registry.Target()
				last, _ := p.capture.registry.Write(1)
				target.Record = last.Record
				var err error
				p.capture.registry, err = integration.NewAgentStartRegistryPreview(p.capture.binding.Path, target, []integration.AgentStartRegistryWrite{{Phase: integration.AgentStartRegistryBeforeRuntime, Record: last.Record}, last})
				if err != nil {
					t.Fatal(err)
				}
			}
			preview := p.RegistryPreview()
			switch kind {
			case "original":
				writeStartObservationRegistry(t, root, original)
			case "changed_target":
				final.Model = "PRIVATE-changed-model"
				writeStartObservationRegistry(t, root, final)
			case "missing_target":
				writeStartObservationRegistry(t, root)
			case "other_record":
				other := original
				other.Path = filepath.Join(root, "other")
				other.ID = workspacegroup.ID(other.Path)
				writeStartObservationRegistry(t, root, final, other)
			case "duplicate_target":
				writeStartObservationRegistry(t, root, final, final)
			case "unknown_policy":
				p.capture.registry = integration.AgentStartRegistryPreview{}
			case "wrong_registry_filename":
				target, _ := p.capture.registry.Target()
				target.Path = filepath.Join(root, "PRIVATE-other.json")
				a, _ := p.capture.registry.Write(0)
				b, _ := p.capture.registry.Write(1)
				p.capture.registry, _ = integration.NewAgentStartRegistryPreview(p.capture.binding.Path, target, []integration.AgentStartRegistryWrite{a, b})
			case "missing_file", "fifo", "directory", "file_symlink":
				if err := os.Rename(path, path+".retained"); err != nil {
					t.Fatal(err)
				}
				var err error
				switch kind {
				case "fifo":
					err = syscall.Mkfifo(path, 0600)
				case "directory":
					err = os.Mkdir(path, 0700)
				case "file_symlink":
					err = os.Symlink(path+".retained", path)
				}
				if err != nil {
					t.Fatal(err)
				}
			case "missing_root", "root_symlink":
				if err := os.Rename(root, root+".retained"); err != nil {
					t.Fatal(err)
				}
				if kind == "root_symlink" {
					if err := os.Symlink(root+".retained", root); err != nil {
						t.Fatal(err)
					}
				}
			case "invalid", "oversized", "unsupported", "formatting":
				raw := []byte("PRIVATE-invalid")
				if kind == "oversized" {
					raw = []byte(strings.Repeat(" ", (1<<20)+1))
				} else if kind == "unsupported" {
					raw = []byte(`{"version":-1,"workspaces":[]}`)
				} else if kind == "formatting" {
					raw, _ = json.MarshalIndent(workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{final}}, "", "  ")
				}
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "external_final" {
				// Observed equality is not attribution to the native writer.
				writeStartObservationRegistry(t, root, final)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancel_before" {
				cancel()
			} else if kind == "expired_before" {
				p.capture.expires = time.Now().Add(-time.Second)
			}
			before := p.ObserveRegistry(ctx)
			switch kind {
			case "cancel_during_probe":
				cancel()
			case "expired_during_probe":
				p.capture.expires = time.Now().Add(-time.Second)
			case "root_replaced_during_probe":
				if err := os.Rename(root, root+".retained"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(root, 0700); err != nil {
					t.Fatal(err)
				}
				writeStartObservationRegistry(t, root, final)
			case "root_mode_during_probe":
				if err := os.Chmod(root, 0750); err != nil {
					t.Fatal(err)
				}
			case "file_replaced_during_probe":
				writeStartObservationRegistry(t, root, final)
			case "file_mode_during_probe":
				if err := os.Chmod(path, 0640); err != nil {
					t.Fatal(err)
				}
			case "record_changed_during_probe":
				writeStartObservationRegistry(t, root, original)
			case "unrelated_root_write":
				if err := os.WriteFile(filepath.Join(root, "PRIVATE-unrelated"), []byte("PRIVATE"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "late_record_drift" {
				writeStartObservationRegistry(t, root, original)
			}
			after := p.ObserveRegistry(ctx)
			want := kind == "final" || kind == "external_final" || kind == "already_equal" || kind == "formatting" || kind == "unrelated_root_write" || kind == "other_record"
			if before.Same(after) != want {
				t.Fatal("unsafe, non-final or drifting registry became evidence, or matching record lost", kind)
			}
			if kind != "unknown_policy" && kind != "wrong_registry_filename" && p.RegistryPreview() != preview {
				t.Fatal("observation mutated original disclosure")
			}

			if _, err := os.Lstat(filepath.Join(root, ".radar-workspaces.lock")); !os.IsNotExist(err) {
				t.Fatal("observation created native coordination file")
			}
			if kind == "missing_root" {
				if _, err := os.Lstat(root); !os.IsNotExist(err) {
					t.Fatal("observation created missing registry root")
				}
			}
			for _, evidence := range []integration.AgentStartRegistryEvidence{before, after} {
				raw, _ := json.Marshal(evidence)
				if string(raw) != "{}" {
					t.Fatal("private registry evidence escaped")
				}
			}

		})
	}
}

func TestAgentWorkspaceStartRegistryObservationZero(t *testing.T) {
	var zero agentWorkspaceStartPlan
	o := zero.ObserveRegistry(context.Background())
	if o.Same(o) {
		t.Fatal("zero plan fabricated registry evidence")
	}
	p, root, _, final := registryStartObservationFixture(t)
	writeStartObservationRegistry(t, root, final)
	p.capture.consumed = false
	before := p.ObserveRegistry(context.Background())
	if before.Same(before) {
		t.Fatal("unattempted plan acquired registry evidence")
	}
	p.capture.consumed = true
	p.capture.mu.Lock()
	busy := p.ObserveRegistry(context.Background())
	p.capture.mu.Unlock()
	if busy.Same(busy) {
		t.Fatal("busy plan acquired registry evidence")
	}
}

func TestAgentWorkspaceStartRegistryObservationRefusesConsumedUnattemptedPlan(t *testing.T) {
	for _, kind := range []string{"nil_complete", "cancelled", "absolute_expired", "expired", "intent_drift", "options_drift", "options_error", "private_plan_drift", "private_request_drift", "busy_anchor", "busy_sandbox"} {
		t.Run(kind, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			p := mustWorkspaceStartPlan(t, options, req, runner)
			// Already-equal final records cannot turn consumption into an attempt.
			equal := observeWorkspaceStartRegistry(context.Background(), p.capture.binding, p.capture.registry, p.capture.expires)
			if !equal.Same(equal) {
				t.Fatal("fixture did not have independently matching final record")
			}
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
			case "intent_drift":
				file := filepath.Join(req.DataDir, "workspace.json")
				raw, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, append(raw, '\n'), 0600); err != nil {
					t.Fatal(err)
				}
			case "options_drift":
				options.Model = "PRIVATE changed model"
			case "options_error":
				p.capture.loadOptions = func() (CreateOptions, error) { return CreateOptions{}, errors.New("PRIVATE loader error") }
			case "private_plan_drift":
				p.capture.native.plan.forkSession = "PRIVATE changed flag"
			case "private_request_drift":
				p.capture.native.request.creating = !p.capture.native.request.creating
			case "busy_anchor", "busy_sandbox":
				var release func()
				var err error
				if kind == "busy_anchor" {
					release, err = workspacelease.AcquireMutation(req.Path)
				} else {
					release, err = workspacelease.AcquireSandboxMutation(req.Expected.Sandbox)
				}
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			before, err := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
			if err != nil {
				t.Fatal(err)
			}
			effects := workspaceStartEffects(runner)
			requireWorkspaceStartRefusal(t, p, applyCtx, complete)
			if !p.capture.consumed || p.capture.native.effectsEntered || p.capture.registryObservationReady || calls != 0 {
				t.Fatal("pre-effect refusal gained observation eligibility or restored admission")
			}
			// Use a fresh live context after the refused attempt, not its cancelled one.
			got := p.ObserveRegistry(context.Background())
			if got.Same(got) {
				t.Fatal("consumed but unattempted plan fabricated post-attempt registry evidence")
			}
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("refused plan replayed")
				return nil
			})
			assertWorkspaceStartNoEffects(t, runner, effects)
			after, err := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("refusal or observation rewrote registry", err)
			}
		})
	}
}

func TestAgentWorkspaceStartRegistryObservationRequiresReturnedNativeAttempt(t *testing.T) {
	for _, kind := range []string{"success", "native_error", "completion_error", "cancelled_completion", "expired_completion", "panic"} {
		t.Run(kind, func(t *testing.T) {
			options, req, runner := workspaceStartPlanFixture(t)
			p := mustWorkspaceStartPlan(t, options, req, runner)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			inFlightReads, completions := 0, 0
			checkInFlight := func() {
				t.Helper()
				inFlightReads++
				evidence := p.ObserveRegistry(context.Background())
				if evidence.Same(evidence) {
					t.Fatal("in-flight native execution fabricated post-attempt evidence")
				}
			}
			runner.beforeRun = func([]string) { checkInFlight() }
			if kind == "native_error" {
				runner.failReady = req.Expected.Sandbox
			}
			complete := func(context.Context, protocol.AgentWorkspaceBinding) error {
				completions++
				checkInFlight()
				switch kind {
				case "completion_error":
					return errors.New("PRIVATE continuation error")
				case "cancelled_completion":
					cancel()
				case "expired_completion":
					p.capture.expires = time.Now().Add(-time.Second)
				case "panic":
					panic("PRIVATE interrupted continuation")
				}
				return nil
			}
			if kind == "panic" {
				func() {
					defer func() {
						if recover() == nil {
							t.Fatal("native panic disappeared")
						}
					}()
					_, _ = p.Execute(ctx, complete)
				}()
			} else {
				binding, err := p.Execute(ctx, complete)
				if kind == "success" {
					if err != nil || binding != *req.Expected {
						t.Fatal("successful preparation changed", binding, err)
					}
				} else if err == nil || binding != (protocol.AgentWorkspaceBinding{}) {
					t.Fatal("native failure became success")
				}
			}
			wantReady := kind == "success" || kind == "native_error" || kind == "completion_error"
			if !p.capture.consumed || !p.capture.native.effectsEntered || p.capture.registryObservationReady != wantReady || inFlightReads == 0 || (completions != 1 && kind != "native_error") || (kind == "native_error" && completions != 0) {
				t.Fatal("native attempt/return boundary changed", kind, inFlightReads, completions)
			}
			got := p.ObserveRegistry(context.Background())
			if got.Same(got) != wantReady {
				t.Fatal("post-attempt evidence lost or gained on panic/cancellation/expiry", kind)
			}
			raw, _ := json.Marshal(got)
			if string(raw) != "{}" {
				t.Fatal("observation eligibility exposed private metadata")
			}
			requireWorkspaceStartRefusal(t, p, context.Background(), complete)
			retained := p.ObserveRegistry(context.Background())
			if got.Same(retained) != wantReady {
				t.Fatal("replay refusal changed retained observation eligibility")
			}
		})
	}
}
