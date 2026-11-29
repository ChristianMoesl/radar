package workspace

import (
	"context"
	"strings"

	sbxclient "radar/internal/integration/sbx/client"
)

// Original native planning observation, deliberately absent from public JSON
// and digests. Retained startup compares and budgets it with the full private
// plan. Presence/absence and stable lifetime identity are not interchangeable;
// a reusable name, matching mounts or unchanged public changes are insufficient.
// This is not runtime ownership, a reservation or executable attestation.
type workspaceStartSandboxEvidence struct {
	Present    bool
	ID, Status string
}

func workspaceStartSandboxCurrent(ctx context.Context, runner Runner, plan ReconcileWorkspacePlan) bool {
	if workspaceStartExpired(ctx) {
		return false
	}
	expected := plan.startupSandbox
	if plan.group.Sandbox == nil {
		return expected == (workspaceStartSandboxEvidence{})
	}
	if expected.Present {
		if strings.TrimSpace(expected.ID) == "" || len(expected.ID) > 4096 || (expected.Status != "running" && expected.Status != "stopped") {
			return false
		}
	} else if expected.ID != "" || expected.Status != "" {
		return false
	}
	// Reuse the native identity-bound complete-list reader. Duplicate, missing,
	// malformed and renamed identities are unavailable, never proven absence.
	probeCtx, cancel := context.WithTimeout(ctx, sandboxObservationTimeout)
	defer cancel()
	client := sbxclient.New(runner)
	var actual *sbxclient.Runtime
	var err error
	if expected.Present {
		actual, err = client.FindRuntimeIdentity(probeCtx, plan.group.Sandbox.Name, expected.ID)
	} else {
		actual, err = client.FindRuntime(probeCtx, plan.group.Sandbox.Name)
	}
	if err != nil || workspaceStartExpired(probeCtx) {
		return false
	}
	if !expected.Present {
		return actual == nil
	}
	return actual != nil && actual.ID == expected.ID && actual.Status == expected.Status
}
