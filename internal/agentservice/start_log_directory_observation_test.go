package agentservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/integration"
)

// The final registration/owner capture precedes the final log metadata read.
// A retained or absent log leaf alone cannot attest its original parent chain.
func TestNativeStartLogObservationBindsOriginalDirectoriesAtEachLogRead(t *testing.T) {
	for _, logState := range []string{"absent", "original", "accepted_created"} {
		for _, target := range []string{"root", "instance"} {
			for _, change := range []string{"unchanged", "unrelated_write", "replacement", "symlink", "mode"} {
				t.Run(logState+"/"+target+"/"+change, func(t *testing.T) {
					reg, manager, w := nativeStartPlanFixture(t)
					dir, err := instanceDir(reg.ID)
					if err != nil {
						t.Fatal(err)
					}
					log := filepath.Join(dir, "runner.log")
					if logState == "original" {
						if err := os.WriteFile(log, []byte("PRIVATE-log-contents"), 0600); err != nil {
							t.Fatal(err)
						}
					}
					p := prepareNativeStart(t, manager, reg, allowStartGuard)
					original := p.Preview()
					if logState == "accepted_created" {
						file, err := p.capture.openLog(context.Background())
						if err != nil {
							t.Fatal(err)
						}
						if err := file.Close(); err != nil {
							t.Fatal(err)
						}
					}
					captures := 0
					capture := func(id string) (stopFiles, Registration, error) {
						files, registration, err := captureStopFiles(id)
						captures++
						if err != nil || captures != 2 {
							return files, registration, err
						}
						path := dir
						if target == "root" {
							path = filepath.Dir(dir)
						}
						switch change {
						case "unrelated_write":
							if err := os.WriteFile(filepath.Join(path, "unrelated"), []byte("PRIVATE"), 0600); err != nil {
								t.Fatal(err)
							}
						case "mode":
							if err := os.Chmod(path, 0750); err != nil {
								t.Fatal(err)
							}
						case "replacement", "symlink":
							retained := path + ".retained"
							if err := os.Rename(path, retained); err != nil {
								t.Fatal(err)
							}
							if change == "symlink" {
								if err := os.Symlink(retained, path); err != nil {
									t.Fatal(err)
								}
							} else {
								if err := os.MkdirAll(dir, 0700); err != nil {
									t.Fatal(err)
								}
								if logState != "absent" {
									oldLog := filepath.Join(retained, "runner.log")
									if target == "root" {
										oldLog = filepath.Join(retained, reg.ID, "runner.log")
									}
									// Preserve the exact leaf inode/mode: only its parent changed.
									if err := os.Link(oldLog, log); err != nil {
										t.Fatal(err)
									}
								}
							}
						}
						return files, registration, err
					}
					got := p.capture.observeStart(context.Background(), capture, observeRunner)
					want := integration.AgentStartRunnerLogUnknown
					if change == "unchanged" || change == "unrelated_write" {
						want = integration.AgentStartRunnerLogAbsent
						if logState == "original" {
							want = integration.AgentStartRunnerLogOriginal
						} else if logState == "accepted_created" {
							want = integration.AgentStartRunnerLogCreated
						}
					}
					if got.RunnerLog != want || got.Registration != integration.AgentStartRegistrationOriginal || got.Runner != integration.AgentStartRunnerAbsent || got.ObservedAt.IsZero() {
						t.Fatal("log leaf substituted for original-directory evidence or erased independent earlier facts", got, want)
					}
					if captures != 2 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 || p.Preview() != original {
						t.Fatal("observation executed, replanned or changed retained disclosure")
					}
					raw, err := json.Marshal(got)
					if err != nil || strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), dir) {
						t.Fatal("private directory/log evidence escaped", err)
					}
				})
			}
		}
	}
}
