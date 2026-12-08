package agentservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"radar/internal/protocol"
)

func TestNativeStartLogUnsafeCaptureRefusesWithoutEffects(t *testing.T) {
	for _, kind := range []string{"symlink", "fifo", "directory"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "runner.log")
			private := filepath.Join(t.TempDir(), "PRIVATE-sentinel")
			if err := os.WriteFile(private, []byte("PRIVATE-log-content"), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			switch kind {
			case "symlink":
				err = os.Symlink(private, path)
			case "fifo":
				err = syscall.Mkfifo(path, 0600)
			case "directory":
				err = os.Mkdir(path, 0700)
			}
			if err != nil {
				t.Fatal(err)
			}
			before := startFixtureRegistration(t, reg)
			m.retry[reg.ID] = retryState{attempts: 3}
			guards := 0
			p, err := m.PrepareStart(context.Background(), reg.ID, reg.Workspace, func(context.Context, func() error) error { guards++; return nil })
			requireStartRefusal(t, err)
			if p.capture != nil || guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("unsafe log reached execution")
			}
			assertNativeStartUnchanged(t, reg, before, m)
			data, err := os.ReadFile(private)
			if err != nil || string(data) != "PRIVATE-log-content" {
				t.Fatal("capture changed private target", err)
			}
		})
	}
}

func TestNativeStartLogOriginalTargetDriftConsumesBeforeWorkspaceEffects(t *testing.T) {
	for _, phase := range []string{"before_apply", "inside_guard", "during_workspace"} {
		for _, kind := range []string{"symlink", "same_bytes_replacement", "permission", "removed", "created"} {
			t.Run(phase+"/"+kind, func(t *testing.T) {
				reg, m, w := nativeStartPlanFixture(t)
				dir, _ := instanceDir(reg.ID)
				path := filepath.Join(dir, "runner.log")
				if kind != "created" {
					if err := os.WriteFile(path, []byte("PRIVATE-log-content"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				before := startFixtureRegistration(t, reg)
				m.retry[reg.ID] = retryState{attempts: 3}
				mutate := func() {
					t.Helper()
					var err error
					switch kind {
					case "symlink":
						err = os.Remove(path)
						if err == nil {
							err = os.Symlink(filepath.Join(dir, "config.json"), path)
						}
					case "same_bytes_replacement":
						err = os.Rename(path, path+".original")
						if err == nil {
							err = os.WriteFile(path, []byte("PRIVATE-log-content"), 0600)
						}
					case "permission":
						err = os.Chmod(path, 0640)
					case "removed":
						err = os.Remove(path)
					case "created":
						err = os.WriteFile(path, []byte("PRIVATE-unapproved-log"), 0600)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				// Trap even the original continuation: red tests must not launch.
				w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
					return w.binding, errors.New("private workspace trap")
				}
				guards := 0
				p := prepareNativeStart(t, m, reg, func(_ context.Context, execute func() error) error {
					guards++
					if phase == "inside_guard" {
						mutate()
					}
					return execute()
				})
				if phase == "before_apply" {
					mutate()
				}
				if phase == "during_workspace" {
					w.plan.execute = func(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
						mutate()
						if p.capture.current(ctx) {
							t.Error("changed original log still admitted during workspace execution")
						}
						return w.binding, errors.New("private workspace trap")
					}
				}
				requireStartRefusal(t, p.Execute(context.Background()))
				wantGuards, wantCalls := 1, int32(0)
				if phase == "before_apply" {
					wantGuards = 0
				}
				if phase == "during_workspace" {
					wantCalls = 1
				}
				if guards != wantGuards || w.plan.calls.Load() != wantCalls || w.ordinary.Load() != 0 {
					t.Fatal("drift reached extra/native fallback effects", guards, w.plan.calls.Load())
				}
				assertNativeStartUnchanged(t, reg, before, m)
				requireStartRefusal(t, p.Execute(context.Background()))
				if guards != wantGuards || w.plan.calls.Load() != wantCalls {
					t.Fatal("drift restored retry admission")
				}
				if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(startPlanUnavailable().Error(), "PRIVATE") {
					t.Fatal("private log error")
				}
			})
		}
	}
}

func TestNativeStartLogOriginalAppendTargetAndExclusiveCreation(t *testing.T) {
	for _, kind := range []string{"absent", "existing", "existing_growth", "large_sparse"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			dir, _ := instanceDir(reg.ID)
			path := filepath.Join(dir, "runner.log")
			if kind != "absent" {
				if err := os.WriteFile(path, []byte("PRIVATE-original\n"), 0600); err != nil {
					t.Fatal(err)
				}
				if kind == "large_sparse" {
					if err := os.Truncate(path, 2*1024*1024); err != nil {
						t.Fatal(err)
					}
				}
			}
			before := startFixtureRegistration(t, reg)
			m.retry[reg.ID] = retryState{attempts: 3}
			guards := 0
			p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error { guards++; return nil })
			d, ok := p.Preview().Runner.Declaration()
			if !ok || d.LogPath != path || d.LogExists != (kind != "absent") {
				t.Fatal("original log target not disclosed")
			}
			if kind == "absent" {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("capture created log", err)
				}
			}
			if kind == "existing_growth" {
				file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				_, err = file.WriteString("PRIVATE-external-growth\n")
				file.Close()
				if err != nil || !p.capture.current(context.Background()) {
					t.Fatal("growth treated as target replacement", err)
				}
			}
			log, err := p.capture.openLog(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			info, err := log.Stat()
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
				t.Fatal("unsafe opened log", err)
			}
			_, writeErr := log.WriteString("accepted-append\n")
			closeErr := log.Close()
			if writeErr != nil || closeErr != nil || !p.capture.current(context.Background()) {
				t.Fatal("own log creation/append broke admission", writeErr, closeErr)
			}
			data, err := os.ReadFile(path)
			if err != nil || !strings.HasSuffix(string(data), "accepted-append\n") || kind != "absent" && !strings.HasPrefix(string(data), "PRIVATE-original\n") {
				t.Fatal("log truncated or not appended", err)
			}
			assertNativeStartUnchanged(t, reg, before, m)
			if original, ok := p.Preview().Runner.Declaration(); !ok || original != d {
				t.Fatal("own log creation changed original approval disclosure")
			}
			if guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("log admission invoked runner/workspace/guard")
			}
			// The accepted descriptor never authorizes a replacement target.
			if err := os.Rename(path, path+".original"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("PRIVATE-replacement"), 0600); err != nil {
				t.Fatal(err)
			}
			file, err := p.capture.openLog(context.Background())
			requireStartRefusal(t, err)
			if file != nil {
				file.Close()
				t.Fatal("replacement opened")
			}
		})
	}
}

func TestNativeStartLogCancelledOrExpiredDoesNotCreate(t *testing.T) {
	for _, kind := range []string{"cancelled", "expired"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, _ := nativeStartPlanFixture(t)
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancelled" {
				cancel()
			} else {
				p.capture.expires = time.Now().Add(-time.Second)
			}
			file, err := p.capture.openLog(ctx)
			requireStartRefusal(t, err)
			if file != nil {
				file.Close()
				t.Fatal("late log opened")
			}
			dir, _ := instanceDir(reg.ID)
			if _, err := os.Lstat(filepath.Join(dir, "runner.log")); !os.IsNotExist(err) {
				t.Fatal("late log created", err)
			}
		})
	}
}

func TestNativeStartLogAcceptedCreationSurvivesLaterRefusalWithoutReplay(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	guards := 0
	p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error { guards++; return nil })
	original, _ := p.Preview().Runner.Declaration()
	file, err := p.capture.openLog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	requireStartRefusal(t, p.Execute(ctx))
	requireStartRefusal(t, p.Execute(context.Background()))
	info, err := os.Lstat(original.LogPath)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatal("accepted log creation rolled back", err)
	}
	if got, ok := p.Preview().Runner.Declaration(); !ok || got != original || got.LogExists || guards != 0 || w.plan.calls.Load() != 0 {
		t.Fatal("partial creation changed original preview or restored admission")
	}
}
