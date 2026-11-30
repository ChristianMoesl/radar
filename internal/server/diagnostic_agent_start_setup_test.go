package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"radar/internal/integration"
)

func TestDiagnosticAgentStartPrivateOriginalSetupDisclosureAndApproval(t *testing.T) {
	for _, location := range []integration.AgentStartSetupLocation{integration.AgentStartSetupNone, integration.AgentStartSetupHost, integration.AgentStartSetupSandbox} {
		for _, deny := range []bool{false, true} {
			t.Run(string(location)+map[bool]string{false: "_partial_native", true: "_denied"}[deny], func(t *testing.T) {
				s, groups, _, w, q, file, _ := startAdapterFixture(t, "origin")
				if location == integration.AgentStartSetupSandbox {
					configureStartAdapterSandbox(t, s, groups, w, file)
					w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
				}
				var commands []integration.AgentStartSetupCommand
				if location != integration.AgentStartSetupNone {
					commands = []integration.AgentStartSetupCommand{{Repository: "/private/repository-a", Path: "/private/member-a", Command: "printf original-first"}, {Repository: "/private/repository-a", Path: "/private/member-a", Command: "printf original-second"}, {Repository: "/private/repository-b", Path: "/private/member-b", Command: "printf original-third"}}
				}
				setup, err := integration.NewAgentStartSetupPreview(location, commands)
				if err != nil {
					t.Fatal(err)
				}
				w.setup = setup
				v := mustStartPreview(t, s, q)
				if v.setup != setup || w.effects != 0 {
					t.Fatal("missing/effectful exact setup capture")
				}
				if len(commands) > 0 {
					commands[1].Command = "private replacement"
				}
				w.setup = integration.AgentStartSetupPreview{}
				approvals := 0
				got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(_ context.Context, shown diagnosticAgentStartView) error {
					approvals++
					if shown.setup != setup || shown != v || w.effects != 0 {
						t.Fatal("approval did not see original setup")
					}
					if location != integration.AgentStartSetupNone {
						c, ok := shown.setup.Command(1)
						if !ok || c.Repository != "/private/repository-a" || c.Path != "/private/member-a" || c.Command != "printf original-second" {
							t.Fatal("approval lost exact original command/source/directory")
						}
						c.Command = "private mutation"
					}
					shown.setup.Commands = 999
					if deny {
						return errors.New("private denial")
					}
					return nil
				})
				if approvals != 1 {
					t.Fatal("approval not exactly once")
				}
				if deny {
					if err == nil || w.effects != 0 {
						t.Fatal("denial executed setup")
					}
				} else if err != nil || !got.dispatched || got.setup != setup || w.effects != 1 || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" {
					t.Fatal("partial native outcome refreshed or overclaimed setup", err)
				}
				if location != integration.AgentStartSetupNone {
					c, ok := v.setup.Command(1)
					if !ok || c.Command != "printf original-second" {
						t.Fatal("caller/approval mutated original evidence")
					}
				}
				before := w.effects
				if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil || w.effects != before {
					t.Fatal("setup disclosure restored admission")
				}
				raw, _ := json.Marshal(setup)
				if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "printf") {
					t.Fatal("commands leaked into JSON", string(raw))
				}
				raw, _ = json.Marshal(v)
				if string(raw) != "{}" {
					t.Fatal("private approval view serialized")
				}
			})
		}
	}
}
func TestDiagnosticAgentStartPrivateRefusesUnknownOrInvalidSetupDisclosure(t *testing.T) {
	for _, bad := range []integration.AgentStartSetupPreview{{}, {Location: "private-command", Members: 1, Commands: 1}, {Location: integration.AgentStartSetupHost, Members: 2, Commands: 1}, {Location: integration.AgentStartSetupHost, Members: 2, Commands: 3}, {Location: integration.AgentStartSetupNone, Commands: 1}} {
		s, _, provider, w, q, _, _ := startAdapterFixture(t, "origin")
		v := mustStartPreview(t, s, q)
		provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
			return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes(), preview: func(v integration.AgentStartPreview) integration.AgentStartPreview { v.Setup = bad; return v }}
		}
		if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
			t.Fatal("incomplete setup disclosure replaced valid admission", err)
		}
	}
}
func TestDiagnosticAgentStartPrivateRejectsWrongSetupCommandLocationAndBudget(t *testing.T) {
	for _, kind := range []string{"sandbox_on_host", "host_in_sandbox", "underreported_bytes", "tampered_metadata"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, provider, w, q, file, _ := startAdapterFixture(t, "origin")
			if kind == "host_in_sandbox" {
				configureStartAdapterSandbox(t, s, groups, w, file)
				w.sandbox = integration.AgentStartSandboxPreview{Name: w.binding.Sandbox, Effect: integration.AgentStartSandboxRetain}
			}
			v := mustStartPreview(t, s, q)
			location := integration.AgentStartSetupHost
			if kind == "sandbox_on_host" {
				location = integration.AgentStartSetupSandbox
			}
			bad, err := integration.NewAgentStartSetupPreview(location, []integration.AgentStartSetupCommand{{Repository: "/private/repository", Path: "/private/member", Command: "printf original"}})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "tampered_metadata" {
				bad.Commands++
			}
			provider.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				bytes := native.RetainedBytes()
				if kind == "underreported_bytes" {
					bytes = bad.RetainedBytes() - 1
				}
				return startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: bytes, preview: func(p integration.AgentStartPreview) integration.AgentStartPreview { p.Setup = bad; return p }}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || w.effects != 0 || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("wrong setup location/budget replaced valid admission", err)
			}
		})
	}
}
