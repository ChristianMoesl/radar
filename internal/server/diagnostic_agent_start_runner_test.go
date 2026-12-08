package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"radar/internal/agentruntime"
	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalRunnerDisclosureAndApproval(t *testing.T) {
	for _, host := range []string{"", "/PRIVATE/original runner.js"} {
		for _, kind := range []string{"deny", "partial_native", "selector_drift", "directory_drift", "log_drift", "binary_drift", "daemon_socket_drift"} {
			t.Run(map[bool]string{true: "supplied", false: "override"}[host == ""]+"/"+kind, func(t *testing.T) {
				s, _, _, w, q, _, pending := startAdapterFixture(t, "origin")
				t.Chdir(t.TempDir())
				t.Setenv("RADAR_AGENT_HOST", host)
				t.Setenv("RADAR_BINARY", "")
				v := mustStartPreview(t, s, q)
				node, err := exec.LookPath("node")
				if err != nil {
					t.Fatal(err)
				}
				original, ok := v.runner.Declaration()
				if host == "" {
					expected, err := agentruntime.RunnerPath(os.Getenv("RADAR_AGENT_ROOT"))
					if err != nil || original.SuppliedRuntime != expected {
						t.Fatal("original runtime materialization target missing from approval", err)
					}
				} else if original.SuppliedRuntime != "" {
					t.Fatal("override claims supplied runtime materialization")
				}
				executable, executableErr := os.Executable()
				directory, directoryErr := os.Getwd()
				if !ok || directoryErr != nil || !v.runner.ValidFor(q.AgentID, w.binding) || original.Node != node || original.HostOverride != host || original.Entrypoint != "PRIVATE entrypoint" || original.Workspace != w.binding || original.WorkingDirectory != directory || original.LogPath != filepath.Join(os.Getenv("RADAR_AGENT_ROOT"), q.AgentID, "runner.log") || original.LogExists || executableErr != nil || original.DaemonSocket != os.Getenv("RADAR_SOCKET") || original.RadarBinary != executable || original.RadarBinaryOverride || original.DataDirectory != filepath.Join(os.Getenv("RADAR_AGENT_ROOT"), q.AgentID) || original.ConfigPath != filepath.Join(original.DataDirectory, "config.json") || original.ListenerSocket == "" || original.ListenerSocket == original.DaemonSocket || filepath.Dir(original.ListenerSocket) != filepath.Dir(original.DaemonSocket) || w.effects != 0 {
					t.Fatal("missing original runner disclosure", err)
				}
				if kind == "selector_drift" {
					t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/replacement.js")
				}
				if kind == "directory_drift" {
					t.Chdir(t.TempDir())
				}
				if kind == "log_drift" {
					if err := os.WriteFile(original.LogPath, []byte("PRIVATE-new-log"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if kind == "binary_drift" {
					t.Setenv("RADAR_BINARY", "/PRIVATE/replacement/radar")
				}
				if kind == "daemon_socket_drift" {
					t.Setenv("RADAR_SOCKET", filepath.Join(filepath.Dir(original.DaemonSocket), "PRIVATE-replacement.sock"))
				}
				approvals := 0
				got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), q.AgentID, func(_ context.Context, shown diagnosticAgentStartView) error {
					approvals++
					declaration, ok := shown.runner.Declaration()
					if !ok || shown != v || declaration != original || w.effects != 0 {
						t.Fatal("approval adopted a new runner declaration")
					}
					declaration.Entrypoint, declaration.Node, declaration.HostOverride, declaration.WorkingDirectory = "replacement", "/replacement", "/replacement", "/replacement"
					declaration.DataDirectory, declaration.ConfigPath, declaration.ListenerSocket = "/replacement", "/replacement", "/replacement"
					declaration.SuppliedRuntime = "/replacement"
					if kind == "deny" {
						return errors.New("PRIVATE denial")
					}
					return nil
				})
				if approvals != 1 {
					t.Fatal("approval missing or repeated")
				}
				if kind == "partial_native" {
					if err != nil || !got.dispatched || got.runner != v.runner || got.problem != "native_error" || w.effects != 1 || !*pending {
						t.Fatal("partial native failure lost original runner declaration", err)
					}
				} else if err == nil || w.effects != 0 || *pending {
					t.Fatal("denial/drift entered native effects", err)
				}
				if d, ok := v.runner.Declaration(); !ok || d != original {
					t.Fatal("approval mutated original runner declaration")
				}
				before := w.effects
				if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), q.AgentID, allowDiagnosticStart); err == nil || w.effects != before {
					t.Fatal("runner disclosure restored one-use admission")
				}
				for _, item := range []any{v, v.runner} {
					raw, err := json.Marshal(item)
					if err != nil || string(raw) != "{}" {
						t.Fatal("private runner disclosure serialized", err)
					}
				}
			})
		}
	}
}

func TestDiagnosticAgentStartPrivateInvalidRunnerDisclosurePreservesOriginalPlan(t *testing.T) {
	for _, kind := range []string{"missing", "wrong_agent", "wrong_binding", "underreported_bytes"} {
		t.Run(kind, func(t *testing.T) {
			s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			declaration, _ := v.runner.Declaration()
			if kind == "wrong_agent" {
				declaration.ID = "other"
				declaration.DataDirectory = filepath.Join(filepath.Dir(declaration.DataDirectory), "other")
				declaration.ConfigPath = filepath.Join(declaration.DataDirectory, "config.json")
				declaration.LogPath = filepath.Join(declaration.DataDirectory, "runner.log")
			}
			if kind == "wrong_binding" {
				declaration.Workspace.Path = "/PRIVATE/replacement"
			}
			bad, err := integration.NewAgentStartRunnerPreview(declaration)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "missing" {
				bad = integration.AgentStartRunnerPreview{}
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_bytes" {
					bytes = bad.RetainedBytes() - 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.Runner = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, q.AgentID); err == nil || strings.Contains(err.Error(), "PRIVATE") || w.effects != 0 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("bad runner disclosure replaced original plan", err)
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateUnsafeRunnerDirectoryPreservesOriginalPlan(t *testing.T) {
	for _, kind := range []string{"control", "unavailable"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _, w, q, _, pending := startAdapterFixture(t, "origin")
			t.Chdir(t.TempDir())
			v := mustStartPreview(t, s, q)
			captures := w.captures
			directory := filepath.Join(t.TempDir(), "PRIVATE\ncwd")
			if err := os.Mkdir(directory, 0700); err != nil {
				t.Fatal(err)
			}
			t.Chdir(directory)
			if kind == "unavailable" {
				if err := os.Remove(directory); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, q.AgentID); err == nil || strings.Contains(err.Error(), "PRIVATE") || w.captures != captures || w.effects != 0 || *pending || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("unsafe host cwd replaced valid plan or reached native effects", err)
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateUnsafeLogPreservesOriginalPlan(t *testing.T) {
	for _, kind := range []string{"symlink", "directory"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _, w, q, _, pending := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			declaration, _ := v.runner.Declaration()
			captures := w.captures
			var err error
			if kind == "symlink" {
				err = os.Symlink(filepath.Join(filepath.Dir(declaration.LogPath), "config.json"), declaration.LogPath)
			} else {
				err = os.Mkdir(declaration.LogPath, 0700)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, q.AgentID); err == nil || strings.Contains(err.Error(), "PRIVATE") || w.captures != captures || w.effects != 0 || *pending || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("unsafe log replaced original admission or reached effects", err)
			}
			if original, ok := v.runner.Declaration(); !ok || original != declaration {
				t.Fatal("failed capture mutated original disclosure")
			}
		})
	}
}

func TestDiagnosticAgentStartPrivateUnsafeControlEnvironmentPreservesOriginalPlan(t *testing.T) {
	for _, kind := range []string{"binary", "socket"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _, w, q, _, pending := startAdapterFixture(t, "origin")
			t.Setenv("RADAR_BINARY", "")
			v := mustStartPreview(t, s, q)
			original, _ := v.runner.Declaration()
			captures := w.captures
			if kind == "binary" {
				t.Setenv("RADAR_BINARY", "PRIVATE/relative/radar")
			} else {
				t.Setenv("RADAR_SOCKET", filepath.Join(filepath.Dir(original.DaemonSocket), "PRIVATE\n.sock"))
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, q.AgentID); err == nil || strings.Contains(err.Error(), "PRIVATE") || w.captures != captures || w.effects != 0 || *pending || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("unsafe control environment replaced original plan or reached effects", err)
			}
			if got, ok := v.runner.Declaration(); !ok || got != original {
				t.Fatal("failed recapture changed original control declaration")
			}
		})
	}
}
