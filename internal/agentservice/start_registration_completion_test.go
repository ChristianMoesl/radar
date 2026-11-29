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
	"sync"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

// The launch boundary is selected by the real log preparation, not elapsed time
// or a context-call count. Deadline remains live; no production timer is relaxed.
type startRegistrationLaunchContext struct {
	context.Context
	atLaunch func()
}

func (c startRegistrationLaunchContext) Deadline() (time.Time, bool) {
	c.atLaunch()
	return time.Now().Add(time.Hour), true
}

type startRegistrationCompletionChange struct {
	mu       sync.Mutex
	injected bool
	file     registrationAdmissionFile
}

func (c *startRegistrationCompletionChange) apply(t *testing.T, reg Registration, kind string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.injected {
		return
	}
	current, err := load(reg.ID)
	if err != nil || !current.Desired {
		t.Fatal("fixture drift preceded accepted desired persistence", err)
	}
	registrationAdmissionDrift(t, current, kind)
	dir, _ := instanceDir(reg.ID)
	c.file = registrationAdmissionSnapshot(t, filepath.Join(dir, "registration.json"))
	c.injected = true
}

func (c *startRegistrationCompletionChange) assertPreserved(t *testing.T, reg Registration) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.injected {
		t.Fatal("fixture did not reach its accepted-registration boundary")
	}
	dir, _ := instanceDir(reg.ID)
	after := registrationAdmissionSnapshot(t, filepath.Join(dir, "registration.json"))
	if !sameStopFile(c.file.info, after.info) || !bytes.Equal(c.file.data, after.data) || c.file.link != after.link {
		t.Fatal("late startup repaired, rewrote or rolled back concurrent registration evidence")
	}
}

func TestNativeStartRegistrationContinuityBeforeLaunch(t *testing.T) {
	for _, kind := range []string{"entrypoint", "collection", "desired", "workspace", "extension", "same_bytes_replacement", "same_inode_rewrite", "missing", "symlink", "fifo", "instance_replacement", "root_replacement", "unchanged", "unrelated_file"} {
		t.Run(kind, func(t *testing.T) {
			node, err := exec.LookPath("node")
			if err != nil {
				t.Fatal("Node runtime required for native launch regression", err)
			}
			reg := probeFixture(t)
			dir, _ := instanceDir(reg.ID)
			marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
			quoted, _ := json.Marshal(marker)
			if err := os.WriteFile(host, []byte("require('node:fs').writeFileSync("+string(quoted)+", 'launched');\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", host)
			t.Setenv("PATH", filepath.Dir(node))
			var change startRegistrationCompletionChange
			ctx := startRegistrationLaunchContext{Context: context.Background(), atLaunch: func() {
				if _, err := os.Stat(filepath.Join(dir, "runner.log")); err == nil {
					change.apply(t, reg, kind)
				}
			}}
			prepared := 0
			manager := New(workspaceFixture{
				lookup: func(context.Context, string) (protocol.AgentWorkspaceBinding, error) { return reg.Workspace, nil },
				prepare: func(context.Context, integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
					prepared++
					return reg.Workspace, integration.WorkspaceReconcilePlan{}, nil
				},
			})
			manager.retry[reg.ID] = retryState{attempts: 3, problem: "prior failure"}
			err = manager.start(ctx, reg, protocol.AgentRequest{})
			control := kind == "unchanged" || kind == "unrelated_file"
			_, launched := os.Stat(marker)
			if control {
				if launched != nil || err == nil || strings.Contains(err.Error(), "registration changed") {
					t.Fatal("unchanged launch control did not execute its fixture child", err, launched)
				}
			} else if err == nil || !strings.Contains(err.Error(), "registration changed or unavailable") || !os.IsNotExist(launched) {
				t.Error("changed accepted registration launched a stale child or hid refusal", err, launched)
			}
			change.assertPreserved(t, reg)
			if prepared != 1 {
				t.Fatal("startup repeated or skipped native preparation", prepared)
			}
			if _, exists := manager.retry[reg.ID]; exists {
				t.Fatal("late refusal rolled back already accepted retry clearing")
			}
		})
	}
}

func TestNativeStartRegistrationContinuityThroughCompletion(t *testing.T) {
	for _, phase := range []string{"readiness_reply", "provider_return"} {
		for _, kind := range []string{"entrypoint", "collection", "desired", "workspace", "extension", "same_bytes_replacement", "same_inode_rewrite", "missing", "symlink", "fifo", "instance_replacement", "root_replacement", "unchanged", "unrelated_file"} {
			t.Run(phase+"/"+kind, func(t *testing.T) {
				reg := probeFixture(t)
				var change startRegistrationCompletionChange
				calls := 0
				manager := New(runnerCompletionWorkspace{binding: reg.Workspace, prepare: func(ctx context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
					rawDiagnosticAgentPeer(t, reg, func(method string) string {
						if method == "hello" {
							return `{"jsonrpc":"2.0","id":1,"result":{"protocol":1,"instanceId":"worker"}}`
						}
						if phase == "readiness_reply" {
							change.apply(t, reg, kind)
						}
						return `{"jsonrpc":"2.0","id":1,"result":` + nativeStatusSnapshot(reg) + `}`
					})
					completionErr := req.Complete(ctx, reg.Workspace)
					calls++
					if phase == "provider_return" {
						if completionErr != nil {
							t.Fatal("unchanged completion failed before provider drift", completionErr)
						}
						change.apply(t, reg, kind)
					}
					// Swallow any callback refusal. Native startup must keep it sticky
					// rather than letting a provider certify changed registration.
					return reg.Workspace, integration.WorkspaceReconcilePlan{}, nil
				}})
				manager.retry[reg.ID] = retryState{attempts: 4, problem: "prior failure"}
				err := manager.start(context.Background(), reg, protocol.AgentRequest{})
				control := kind == "unchanged" || kind == "unrelated_file"
				if control && err != nil || !control && (err == nil || !strings.Contains(err.Error(), "registration changed or unavailable")) {
					t.Error("changed registration became successful readiness/provider completion", err)
				}
				if calls != 1 {
					t.Fatal("completion was replayed or skipped", calls)
				}
				change.assertPreserved(t, reg)
				if _, exists := manager.retry[reg.ID]; exists {
					t.Fatal("late completion refusal restored obsolete retry evidence")
				}
			})
		}
	}
}

func TestNativeStartRegistrationContinuityPreservesNativeFailure(t *testing.T) {
	reg := probeFixture(t)
	var change startRegistrationCompletionChange
	failure := errors.New("fixture native provider failed after acceptance")
	manager := New(runnerCompletionWorkspace{binding: reg.Workspace, prepare: func(ctx context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
		nativeStatusPeer(t, reg, `{"protocol":1,"instanceId":"worker"}`, nativeStatusSnapshot(reg))
		if err := req.Complete(ctx, reg.Workspace); err != nil {
			t.Fatal(err)
		}
		change.apply(t, reg, "entrypoint")
		return reg.Workspace, integration.WorkspaceReconcilePlan{}, failure
	}})
	if err := manager.start(context.Background(), reg, protocol.AgentRequest{}); !errors.Is(err, failure) {
		t.Fatal("late registration drift erased the original native failure", err)
	}
	change.assertPreserved(t, reg)
}
