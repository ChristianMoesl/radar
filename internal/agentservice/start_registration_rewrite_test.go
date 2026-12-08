package agentservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func nativeStartRegistrationRewriteFixture(t *testing.T, desired bool) (Registration, *Manager, *nativeStartWorkspaceFixture, string, registrationAdmissionFile) {
	t.Helper()
	t.Setenv("NODE_OPTIONS", "")
	t.Setenv("NODE_PATH", "")
	reg, manager, workspace := nativeStartPlanFixture(t)
	reg.Desired = desired
	encoded, err := json.Marshal(reg)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &record); err != nil {
		t.Fatal(err)
	}
	record["private_extension"] = json.RawMessage(`{"value":"registration-private-extension"}`)
	var binding map[string]json.RawMessage
	if err := json.Unmarshal(record["workspace"], &binding); err != nil {
		t.Fatal(err)
	}
	binding["private_extension"] = json.RawMessage(`{"value":"workspace-private-extension"}`)
	record["workspace"], err = json.Marshal(binding)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := instanceDir(reg.ID)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "registration.json")
	if err := os.WriteFile(file, append(encoded, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0640); err != nil {
		t.Fatal(err)
	}
	manager.retry[reg.ID] = retryState{attempts: 3, problem: "retained fixture failure"}
	return reg, manager, workspace, file, registrationAdmissionSnapshot(t, file)
}

// This audits existing native effects, not a new writer or a runtime repair.
// Even Desired=true is a normalized replacement, not a bit-preserving no-op.
func TestNativeStartRegistrationRewriteMatchesDeclaredDataDirectory(t *testing.T) {
	for _, mode := range []string{"ordinary", "retained"} {
		for _, initial := range []string{"stopped", "already_desired"} {
			t.Run(mode+"/"+initial, func(t *testing.T) {
				reg, manager, workspace, file, before := nativeStartRegistrationRewriteFixture(t, initial == "already_desired")
				marker, host := filepath.Join(t.TempDir(), "child-registration"), filepath.Join(t.TempDir(), "fixture.cjs")
				quoted, _ := json.Marshal(marker)
				script := "const fs=require('node:fs'),path=require('node:path'); const dir=process.argv[process.argv.indexOf('--data-dir')+1]; fs.writeFileSync(" + string(quoted) + ",fs.readFileSync(path.join(dir,'registration.json')));\n"
				if err := os.WriteFile(host, []byte(script), 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("RADAR_AGENT_HOST", host)
				plan := prepareNativeStart(t, manager, reg, allowStartGuard)
				declaration, known := plan.Preview().Runner.Declaration()
				if !known || filepath.Join(declaration.DataDirectory, "registration.json") != file || plan.Preview().Desired != reg.Desired {
					t.Fatal("original directory/captured desired intent does not bind the native rewrite")
				}
				captured := registrationAdmissionSnapshot(t, file)
				if !sameStopFile(before.info, captured.info) || !bytes.Equal(before.data, captured.data) || workspace.plan.calls.Load() != 0 {
					t.Fatal("disclosure capture rewrote the registration or prepared resources")
				}
				if mode == "retained" {
					requireStartRefusal(t, plan.Execute(context.Background())) // Real child exits before readiness.
				} else {
					manager.workspace = runnerCompletionWorkspace{binding: reg.Workspace, prepare: func(ctx context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
						return reg.Workspace, integration.WorkspaceReconcilePlan{}, req.Complete(ctx, reg.Workspace)
					}}
					if err := manager.start(context.Background(), reg, protocol.AgentRequest{}); err == nil {
						t.Fatal("fixture child unexpectedly became ready")
					}
				}
				desired := reg
				desired.Desired = true
				want, err := json.MarshalIndent(desired, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				after := registrationAdmissionSnapshot(t, file)
				child, childErr := os.ReadFile(marker)
				if childErr != nil || !bytes.Equal(child, want) || !bytes.Equal(after.data, want) || os.SameFile(before.info, after.info) || after.info.Mode().Perm() != 0600 {
					t.Fatal("native startup did not replace the exact registration with its normalized private desired record", childErr)
				}
				if _, exists := manager.retry[reg.ID]; exists {
					t.Fatal("accepted native rewrite retained old retry state")
				}
				if pending, err := filepath.Glob(filepath.Join(declaration.DataDirectory, ".agent-*")); err != nil || len(pending) != 0 {
					t.Fatal("completed native rename left its temporary registration behind", err)
				}
				if got, ok := plan.Preview().Runner.Declaration(); !ok || got != declaration || plan.Preview().Desired != reg.Desired {
					t.Fatal("accepted rewrite changed the original declaration/capture facts")
				}
				if mode == "retained" {
					if workspace.plan.calls.Load() != 1 || workspace.ordinary.Load() != 0 {
						t.Fatal("retained registration rewrite used another workspace executor")
					}
					requireStartRefusal(t, plan.Execute(context.Background()))
					replayed := registrationAdmissionSnapshot(t, file)
					if !sameStopLeaf(stopFile{info: after.info}, stopFile{info: replayed.info}) || !bytes.Equal(after.data, replayed.data) || workspace.plan.calls.Load() != 1 {
						t.Fatal("consumed startup replayed its registration replacement")
					}
				}
				raw, err := json.Marshal(plan.Preview())
				if err != nil || strings.Contains(string(raw), file) || strings.Contains(string(raw), "private-extension") || strings.Contains(string(raw), "private_extension") {
					t.Fatal("registration path or private extension content entered default JSON", err)
				}
			})
		}
	}
}

func TestNativeStartRegistrationRewriteNotAuthorizedByCaptureOrRefusal(t *testing.T) {
	for _, initial := range []string{"stopped", "already_desired"} {
		for _, refusal := range []string{"denied", "cancelled"} {
			t.Run(initial+"/"+refusal, func(t *testing.T) {
				reg, manager, workspace, file, before := nativeStartRegistrationRewriteFixture(t, initial == "already_desired")
				guards := 0
				plan := prepareNativeStart(t, manager, reg, func(context.Context, func() error) error {
					guards++
					return errors.New("fixture approval denied")
				})
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if refusal == "cancelled" {
					cancel()
				}
				requireStartRefusal(t, plan.Execute(ctx))
				requireStartRefusal(t, plan.Execute(context.Background()))
				after := registrationAdmissionSnapshot(t, file)
				wantGuards := 1
				if refusal == "cancelled" {
					wantGuards = 0
				}
				if !sameStopFile(before.info, after.info) || !bytes.Equal(before.data, after.data) || after.info.Mode().Perm() != 0640 || manager.retry[reg.ID].attempts != 3 || guards != wantGuards || workspace.plan.calls.Load() != 0 || workspace.ordinary.Load() != 0 {
					t.Fatal("capture/refused consumed admission normalized private registration bytes, permissions or retry state")
				}
				if pending, err := filepath.Glob(filepath.Join(filepath.Dir(file), ".agent-*")); err != nil || len(pending) != 0 {
					t.Fatal("refused admission staged a registration write", err)
				}
			})
		}
	}
}
