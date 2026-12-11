package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// Only observed equality to the original planned final normalized target record,
// never attribution to a writer, checkpoint completion, or resource ownership.
// Records are read transiently through the existing bounded no-follow reader;
// only opaque metadata snapshots leave this provider for core observation.
// There is no native registry lock, coordination-file creation or repair.
func (p agentWorkspaceStartPlan) ObserveRegistry(ctx context.Context) integration.AgentStartRegistryEvidence {
	if p.capture == nil {
		return integration.AgentStartRegistryEvidence{}
	}
	c := p.capture
	if !c.mu.TryLock() {
		return integration.AgentStartRegistryEvidence{}
	}
	ready := c.consumed && c.registryObservationReady
	c.mu.Unlock()
	if !ready {
		return integration.AgentStartRegistryEvidence{}
	}
	return observeWorkspaceStartRegistry(ctx, c.binding, c.registry, c.expires)
}

func observeWorkspaceStartRegistry(ctx context.Context, binding protocol.AgentWorkspaceBinding, preview integration.AgentStartRegistryPreview, expires time.Time) integration.AgentStartRegistryEvidence {
	fail := func() integration.AgentStartRegistryEvidence { return integration.AgentStartRegistryEvidence{} }
	live := func() bool { return !workspaceStartExpired(ctx) && time.Now().Before(expires) }
	target, ok := preview.Target()
	final, finalOK := preview.Write(preview.Count() - 1)
	if !ok || !finalOK || final.Phase != integration.AgentStartRegistryAfterSetup || !preview.ValidFor(binding) ||
		target.Path != workspacegroup.Path(filepath.Dir(target.Path)) || !live() {
		return fail()
	}
	root := filepath.Dir(target.Path)
	capture := func() integration.AgentStartRegistryEvidence {
		dir, dirErr := os.Lstat(root)
		file, fileErr := os.Lstat(target.Path)
		if dirErr != nil || fileErr != nil || !dir.IsDir() || !file.Mode().IsRegular() || !live() {
			return fail()
		}
		return integration.NewAgentStartRegistryEvidence(dir, file)
	}
	before := capture()
	if !before.Same(before) {
		return fail()
	}
	registry, err := workspacegroup.DiagnosticLoad(root)
	if err != nil || !live() {
		return fail()
	}
	actual, found := workspacegroup.FindByID(registry, target.WorkspaceID)
	if !found || actual.Path != binding.Path {
		return fail()
	}
	// DiagnosticLoad already applies the shared native schema/normalization.
	// The retained native final record uses this same persisted representation.
	raw, err := json.Marshal(actual)
	if err != nil || string(raw) != final.Record {
		return fail()
	}
	after := capture()
	if !before.Same(after) || !live() {
		return fail()
	}
	return after
}
