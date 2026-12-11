package agentservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func startRegistryEvidenceFixture(t *testing.T) (string, func(context.Context) integration.AgentStartRegistryEvidence) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "record")
	if err := os.WriteFile(path, []byte("PRIVATE-record"), 0600); err != nil {
		t.Fatal(err)
	}
	return path, func(context.Context) integration.AgentStartRegistryEvidence {
		dir, _ := os.Lstat(root)
		file, _ := os.Lstat(path)
		return integration.NewAgentStartRegistryEvidence(dir, file)
	}
}

func TestNativeStartRegistryProviderEvidenceBracketsProbe(t *testing.T) {
	for _, kind := range []string{"stable", "unknown", "changed", "cancel", "expire", "runner_unknown"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w := nativeStartPlanFixture(t)
			path, observe := startRegistryEvidenceFixture(t)
			reads := 0
			w.plan.observeRegistry = func(ctx context.Context) integration.AgentStartRegistryEvidence {
				reads++
				if kind == "unknown" {
					return integration.AgentStartRegistryEvidence{}
				}
				return observe(ctx)
			}
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			if reads != 0 || p.Observation() != (integration.AgentStartObservation{}) {
				t.Fatal("capture or immutable inspection acquired observations")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			probes := 0
			got := p.capture.observeStart(ctx, captureStopFiles, func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				probes++
				if reads != 1 {
					t.Fatal("provider evidence did not precede the existing probe")
				}
				status, err := observeRunner(ctx, r)
				switch kind {
				case "changed":
					if err := os.Chmod(path, 0640); err != nil {
						t.Fatal(err)
					}
				case "cancel":
					cancel()
				case "expire":
					p.capture.expires = time.Now().Add(-time.Second)
				case "runner_unknown":
					return status, errors.New("PRIVATE-runner-error")
				}
				return status, err
			})
			if kind == "cancel" || kind == "expire" {
				if got != (integration.AgentStartObservation{}) || reads != 1 {
					t.Fatal("cancellation/expiry retained facts or continued reading")
				}
			} else {
				want := integration.AgentStartRegistryUnknown
				if kind == "stable" || kind == "runner_unknown" {
					want = integration.AgentStartRegistryFinalPresent
				}
				if got.Registry != want || got.Registration != integration.AgentStartRegistrationOriginal || got.ObservedAt.IsZero() || reads != 2 {
					t.Fatal("provider continuity or independent registration evidence lost", got)
				}
			}
			if probes != 1 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("observation executed or replanned resources")
			}
		})
	}
}

func TestNativeStartRegistryProviderEvidenceAfterFailureIsImmutable(t *testing.T) {
	for _, denied := range []bool{false, true} {
		t.Run(map[bool]string{false: "native_error", true: "denied"}[denied], func(t *testing.T) {
			reg, manager, w := nativeStartPlanFixture(t)
			path, observe := startRegistryEvidenceFixture(t)
			reads := 0
			w.plan.observeRegistry = func(ctx context.Context) integration.AgentStartRegistryEvidence {
				reads++
				return observe(ctx)
			}
			w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
				return reg.Workspace, errors.New("PRIVATE-native-error")
			}
			p := prepareNativeStart(t, manager, reg, func(_ context.Context, execute func() error) error {
				if denied {
					return errors.New("PRIVATE-denied")
				}
				return execute()
			})
			if p.Execute(context.Background()) == nil {
				t.Fatal("native failure/denied approval became success")
			}
			got := p.Observation()
			if denied {
				if got != (integration.AgentStartObservation{}) || reads != 0 {
					t.Fatal("denied approval acquired observations")
				}
			} else if got.Registry != integration.AgentStartRegistryFinalPresent || reads != 2 {
				t.Fatal("native error erased independent provider evidence", got)
			}
			copy, frozen := p, got
			got.Registry = "PRIVATE-mutation"
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			before := reads
			if copy.Execute(context.Background()) == nil || p.Observation() != frozen || copy.Observation() != frozen || reads != before {
				t.Fatal("inspection reread native data or restored admission")
			}
		})
	}
}
