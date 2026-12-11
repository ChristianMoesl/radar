package agentservice

import (
	"context"
	"errors"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartSandboxRuntimeEvidenceBracketsProbe(t *testing.T) {
	for _, kind := range []string{"stable", "unknown", "changed", "other_name", "cancel", "expire", "runner_unknown", "create_policy"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w, _ := sharedStartObservationFixture(t)
			id, name := "PRIVATE-original-id", reg.Workspace.Sandbox
			reads := 0
			w.plan.observeSandboxRuntime = func(ctx context.Context) integration.AgentStartSandboxRuntimeEvidence {
				reads++
				d, ok := ctx.Deadline()
				if !ok || d.After(time.Now().Add(5*time.Second)) {
					t.Fatal("runtime read escaped observation budget")
				}
				if kind == "unknown" {
					return integration.AgentStartSandboxRuntimeEvidence{}
				}
				return integration.NewAgentStartSandboxRuntimeEvidence(name, id, "running")
			}
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			if reads != 0 || p.Observation() != (integration.AgentStartObservation{}) {
				t.Fatal("capture/inspection read runtime state")
			}
			if kind == "create_policy" {
				p.capture.sandbox.Effect = integration.AgentStartSandboxCreate
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got := p.capture.observeStart(ctx, captureStopFiles, func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				if reads != 1 {
					t.Fatal("runtime read did not precede listener probe")
				}
				status, err := observeRunner(ctx, r)
				switch kind {
				case "changed":
					id = "PRIVATE-replacement"
				case "other_name":
					name = "other"
				case "cancel":
					cancel()
				case "expire":
					p.capture.expires = time.Now().Add(-time.Second)
				case "runner_unknown":
					return status, errors.New("PRIVATE-peer-error")
				}
				return status, err
			})
			if kind == "cancel" || kind == "expire" {
				if got != (integration.AgentStartObservation{}) || reads != 1 {
					t.Fatal("cancellation/expiry retained facts")
				}
			} else {
				want := integration.AgentStartSandboxRuntimeUnknown
				if kind == "stable" || kind == "runner_unknown" {
					want = integration.AgentStartSandboxRuntimeOriginalRunning
				}
				if got.SandboxRuntime != want || got.Registration != integration.AgentStartRegistrationOriginal || reads != 2 {
					t.Fatal("runtime fact or independent registration evidence lost", got)
				}
			}
			if w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("observation executed/replanned resources")
			}
		})
	}
}

func TestNativeStartSandboxRuntimeFailureObservationImmutable(t *testing.T) {
	for _, denied := range []bool{false, true} {
		t.Run(map[bool]string{false: "native_error", true: "denied"}[denied], func(t *testing.T) {
			reg, m, w, _ := sharedStartObservationFixture(t)
			reads := 0
			id := "PRIVATE-original-id"
			w.plan.observeSandboxRuntime = func(context.Context) integration.AgentStartSandboxRuntimeEvidence {
				reads++
				return integration.NewAgentStartSandboxRuntimeEvidence(reg.Workspace.Sandbox, id, "running")
			}
			w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				return reg.Workspace, errors.New("PRIVATE-native-error")
			}
			p := prepareNativeStart(t, m, reg, func(_ context.Context, execute func() error) error {
				if denied {
					return errors.New("PRIVATE-denied")
				}
				return execute()
			})
			if p.Execute(context.Background()) == nil {
				t.Fatal("native error/denial became success")
			}
			frozen := p.Observation()
			if denied {
				if frozen != (integration.AgentStartObservation{}) || reads != 0 {
					t.Fatal("denied approval acquired observations")
				}
			} else if frozen.SandboxRuntime != integration.AgentStartSandboxRuntimeOriginalRunning || reads != 2 {
				t.Fatal("native error erased runtime fact")
			}
			id = "PRIVATE-replacement"
			before := reads
			copy := p
			if copy.Execute(context.Background()) == nil || p.Observation() != frozen || copy.Observation() != frozen || reads != before {
				t.Fatal("inspection reread/replayed admission")
			}
		})
	}
}
