package agentservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"radar/internal/integration"
)

// Exercise copies after real native desired/log/child effects, not only while
// the guard is blocked before dispatch. Neither partial effects nor a competing
// Execute may publish a result before the original attempt finishes.
func TestNativeStartObservationPublishesOnlyAfterRealAttemptFinishes(t *testing.T) {
	for _, existing := range []bool{false, true} {
		for _, cancelled := range []bool{false, true} {
			name := map[bool]string{false: "created", true: "original"}[existing] + "/" + map[bool]string{false: "child_error", true: "cancelled"}[cancelled]
			t.Run(name, func(t *testing.T) {
				reg, manager, workspace := nativeStartPlanFixture(t)
				fixture := t.TempDir()
				marker, release := filepath.Join(fixture, "child"), filepath.Join(fixture, "release")
				markerJSON, _ := json.Marshal(marker)
				releaseJSON, _ := json.Marshal(release)
				host := filepath.Join(fixture, "hold.cjs")
				// The child is genuinely launched by the existing native executor.
				// It never binds a listener, and exits only when the test releases it
				// or native caller cancellation kills it.
				script := "const fs=require('node:fs'), p=" + string(markerJSON) + "; fs.writeFileSync(p+'.tmp',String(process.pid)); fs.renameSync(p+'.tmp',p); setInterval(()=>{if(fs.existsSync(" + string(releaseJSON) + "))process.exit(23)},5);\n"
				if err := os.WriteFile(host, []byte(script), 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("RADAR_AGENT_HOST", host)
				dir, _ := instanceDir(reg.ID)
				logPath := filepath.Join(dir, "runner.log")
				if existing {
					if err := os.WriteFile(logPath, []byte("PRIVATE-existing-log"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				plan := prepareNativeStart(t, manager, reg, allowStartGuard)
				original := plan.Preview()
				ctx, cancel := context.WithCancel(context.Background())
				done := make(chan error, 1)
				pid, collected := 0, false
				defer func() {
					cancel()
					if pid > 1 && pid != os.Getpid() && runnerProcessAlive(pid) {
						process, _ := os.FindProcess(pid)
						_ = process.Kill()
					}
					if !collected {
						select {
						case <-done:
						case <-time.After(3 * time.Second):
							t.Error("native attempt did not drain during cleanup")
						}
					}
				}()
				go func() { done <- plan.Execute(ctx) }()
				until := time.Now().Add(5 * time.Second)
				for pid == 0 && time.Now().Before(until) {
					if raw, err := os.ReadFile(marker); err == nil {
						pid, _ = strconv.Atoi(string(raw))
					}
					select {
					case err := <-done:
						collected = true
						t.Fatal("attempt returned before real child effects", err)
					default:
					}
					if pid == 0 {
						time.Sleep(5 * time.Millisecond)
					}
				}
				if pid <= 1 || pid == os.Getpid() || !runnerProcessAlive(pid) {
					t.Fatal("fixture child never became live")
				}
				current, err := load(reg.ID)
				log, logErr := os.Lstat(logPath)
				if err != nil || !current.Desired || logErr != nil || !log.Mode().IsRegular() || workspace.plan.calls.Load() != 1 {
					t.Fatal("fixture did not reach actual accepted desired/log effects", err, logErr)
				}
				var readers sync.WaitGroup
				for range 8 {
					readers.Go(func() {
						copy := plan
						for range 16 {
							if copy.Observation() != (integration.AgentStartObservation{}) || copy.Preview() != original {
								t.Error("in-flight copy published partial facts or changed original disclosure")
								return
							}
							if err := copy.Execute(context.Background()); err == nil || err.Error() != startPlanUnavailable().Error() {
								t.Error("copy regained admission or returned an unsanitized error")
								return
							}
						}
					})
				}
				readers.Wait()
				select {
				case err := <-done:
					collected = true
					t.Fatal("competing copies ended the original attempt", err)
				default:
				}
				if !runnerProcessAlive(pid) || workspace.plan.calls.Load() != 1 || workspace.ordinary.Load() != 0 {
					t.Fatal("competing copies interrupted/replayed native effects")
				}
				wantLog := integration.AgentStartRunnerLogCreated
				if existing {
					wantLog = integration.AgentStartRunnerLogOriginal
				}
				// Readers span the publication itself. Every copy must see either
				// zero or the whole final tuple, never an intermediate field set.
				stopReaders, ready := make(chan struct{}), make(chan struct{}, 8)
				var stopOnce sync.Once
				stop := func() { stopOnce.Do(func() { close(stopReaders) }); readers.Wait() }
				defer stop()
				for range 8 {
					readers.Go(func() {
						copy := plan
						if copy.Observation() != (integration.AgentStartObservation{}) {
							t.Error("evidence published before original attempt completed")
						}
						ready <- struct{}{}
						for {
							select {
							case <-stopReaders:
								return
							default:
							}
							o := copy.Observation()
							if o != (integration.AgentStartObservation{}) && (cancelled || o.ObservedAt.IsZero() || o.Registration != integration.AgentStartRegistrationDesired || o.Runner != integration.AgentStartRunnerAbsent || o.RunnerLog != wantLog) {
								t.Error("copy observed a torn or cancelled publication", o)
								return
							}
							runtime.Gosched()
						}
					})
				}
				for range 8 {
					select {
					case <-ready:
					case <-time.After(time.Second):
						t.Fatal("observation reader blocked during real native execution")
					}
				}
				if cancelled {
					cancel()
				} else if err := os.WriteFile(release, nil, 0600); err != nil {
					t.Fatal(err)
				}
				select {
				case err := <-done:
					collected = true
					requireStartRefusal(t, err)
				case <-time.After(3 * time.Second):
					t.Fatal("native attempt did not finish after release/cancellation")
				}
				stop()
				frozen := plan.Observation()
				if cancelled {
					if frozen != (integration.AgentStartObservation{}) {
						t.Fatal("cancelled attempt published partial facts", frozen)
					}
				} else {
					if frozen.ObservedAt.IsZero() || frozen.Registration != integration.AgentStartRegistrationDesired || frozen.Runner != integration.AgentStartRunnerAbsent || frozen.RunnerLog != wantLog {
						t.Fatal("completed failed attempt lost independent accepted effects", frozen)
					}
				}
				current, err = load(reg.ID)
				if err != nil || !current.Desired {
					t.Fatal("failed/cancelled attempt rolled back accepted intent", err)
				}
				if _, err := os.Lstat(logPath); err != nil {
					t.Fatal("failed/cancelled attempt rolled back accepted log target", err)
				}
				// Once published, observations remain immutable and read-free even
				// when the original instance disappears and callers cancel later.
				cancel()
				if err := os.Rename(dir, dir+".retained"); err != nil {
					t.Fatal(err)
				}
				for range 8 {
					readers.Go(func() {
						copy := plan
						for range 16 {
							if copy.Observation() != frozen || copy.Preview() != original {
								t.Error("published evidence reread disk or changed with a copy")
								return
							}
							if err := copy.Execute(context.Background()); err == nil || err.Error() != startPlanUnavailable().Error() {
								t.Error("copy regained admission or returned an unsanitized error")
								return
							}
						}
					})
				}
				readers.Wait()
				if workspace.plan.calls.Load() != 1 || workspace.ordinary.Load() != 0 {
					t.Fatal("published failure restored admission or generic fallback")
				}
			})
		}
	}
}
