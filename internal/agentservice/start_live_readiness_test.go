package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartReadinessNeverOpensCachedSnapshot(t *testing.T) {
	for _, mode := range []string{"ordinary", "retained"} {
		for _, leaf := range []string{"fifo", "symlink"} {
			t.Run(mode+"/"+leaf, func(t *testing.T) {
				reg, manager, workspace := nativeStartPlanFixture(t)
				dir, _ := instanceDir(reg.ID)
				snapshot := filepath.Join(dir, "snapshot.json")
				fifo := snapshot
				if leaf == "symlink" {
					fifo = filepath.Join(dir, "private-checkpoint")
					if err := os.Symlink(fifo, snapshot); err != nil {
						t.Fatal(err)
					}
				}
				if err := unix.Mkfifo(fifo, 0600); err != nil {
					t.Fatal(err)
				}
				// Run the existing native Node launcher, but deliberately never open
				// a listener. A cached snapshot cannot make this child ready.
				marker, host := filepath.Join(t.TempDir(), "child"), filepath.Join(t.TempDir(), "fixture.cjs")
				quoted, _ := json.Marshal(marker)
				script := "const fs=require('node:fs'), p=" + string(quoted) + "; fs.writeFileSync(p+'.tmp',String(process.pid)); fs.renameSync(p+'.tmp',p); setInterval(()=>{},1000);\n"
				if err := os.WriteFile(host, []byte(script), 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("RADAR_AGENT_HOST", host)
				ctx, cancel := context.WithCancel(context.Background())
				var plan StartPlan
				if mode == "retained" {
					plan = prepareNativeStart(t, manager, reg, allowStartGuard)
				} else {
					manager = New(runnerCompletionWorkspace{binding: reg.Workspace, prepare: func(c context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
						return reg.Workspace, integration.WorkspaceReconcilePlan{}, req.Complete(c, reg.Workspace)
					}})
				}
				done := make(chan error, 1)
				collected, writer, pid := false, -1, 0
				defer func() {
					cancel()
					// Release an old implementation's blocked read before draining
					// startup. Keep the writer open until the cancellation assertion.
					if writer >= 0 {
						_ = unix.Close(writer)
					} else if fd, err := unix.Open(fifo, unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0); err == nil {
						_ = unix.Close(fd)
					}
					if !collected && pid > 1 && pid != os.Getpid() {
						process, _ := os.FindProcess(pid)
						_ = process.Kill()
					}
					if !collected {
						select {
						case <-done:
						case <-time.After(3 * time.Second):
							t.Error("native startup did not drain after fixture cleanup")
						}
					}
				}()
				go func() {
					if mode == "retained" {
						done <- plan.Execute(ctx)
					} else {
						done <- manager.start(ctx, reg, protocol.AgentRequest{})
					}
				}()
				until := time.Now().Add(5 * time.Second)
				for pid == 0 && time.Now().Before(until) {
					if raw, err := os.ReadFile(marker); err == nil {
						pid, _ = strconv.Atoi(string(raw))
					}
					select {
					case err := <-done:
						collected = true
						t.Fatal("fixture child did not reach readiness wait", err)
					default:
					}
					if pid == 0 {
						time.Sleep(5 * time.Millisecond)
					}
				}
				if pid <= 1 || pid == os.Getpid() {
					t.Fatal("fixture child never started")
				}
				// A nonblocking writer can open only if startup opened a reader.
				// It supplies no bytes and therefore cannot satisfy that read.
				until = time.Now().Add(time.Second)
				for time.Now().Before(until) {
					var err error
					writer, err = unix.Open(fifo, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
					if err == nil {
						t.Error("startup readiness opened a private cached snapshot")
						break
					}
					if !errors.Is(err, unix.ENXIO) {
						t.Fatal("FIFO reader observation unavailable", err)
					}
					time.Sleep(5 * time.Millisecond)
				}
				cancel()
				select {
				case err := <-done:
					collected = true
					if err == nil {
						t.Fatal("unready cancelled startup became success")
					}
				case <-time.After(time.Second):
					t.Fatal("cached snapshot blocked native startup cancellation")
				}
				current, err := load(reg.ID)
				if err != nil || !current.Desired {
					t.Fatal("cancelled readiness rolled back accepted desired intent", err)
				}
				if mode == "retained" {
					calls := workspace.plan.calls.Load()
					requireStartRefusal(t, plan.Execute(context.Background()))
					if workspace.plan.calls.Load() != calls {
						t.Fatal("cancelled readiness restored consumed admission")
					}
				}
			})
		}
	}
}
