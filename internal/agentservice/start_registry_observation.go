package agentservice

import (
	"context"
	"os"
	"path/filepath"

	"radar/internal/integration"
)

// Only observed equality to the original planned final normalized target record,
// never attribution to a writer, checkpoint completion, or resource ownership.
// Records are read transiently through the existing bounded no-follow reader;
// neither their contents nor the file/directory identities escape observation.
// There is no native registry lock, coordination-file creation or repair.
type startRegistryFiles struct {
	root, file os.FileInfo
}

func (c *startCapture) observeRegistry(ctx context.Context) (startRegistryFiles, error) {
	fail := func() (startRegistryFiles, error) { return startRegistryFiles{}, startPlanUnavailable() }
	observer, observerOK := c.manager.workspace.(integration.AgentWorkspaceStartRegistryObserver)
	target, ok := c.registry.Target()
	final, finalOK := c.registry.Write(c.registry.Count() - 1)
	if !observerOK || !ok || !finalOK || final.Phase != integration.AgentStartRegistryAfterSetup || !c.registry.ValidFor(c.reg.Workspace) ||
		removalContextError(ctx) != nil {
		return fail()
	}
	root := filepath.Dir(target.Path)
	capture := func() (startRegistryFiles, error) {
		dir, dirErr := os.Lstat(root)
		file, fileErr := os.Lstat(target.Path)
		if dirErr != nil || fileErr != nil || !dir.IsDir() || !file.Mode().IsRegular() || removalContextError(ctx) != nil {
			return fail()
		}
		return startRegistryFiles{root: dir, file: file}, nil
	}
	before, err := capture()
	if err != nil {
		return fail()
	}
	raw, err := observer.ObserveAgentStartRegistryRecord(ctx, target.Path, target.WorkspaceID, c.reg.Workspace.Path)
	if err != nil || raw != final.Record || removalContextError(ctx) != nil {
		return fail()
	}
	after, err := capture()
	if err != nil || !sameStartRegistry(before, after) || removalContextError(ctx) != nil {
		return fail()
	}
	return after, nil
}

func sameStartRegistry(a, b startRegistryFiles) bool {
	return a.root != nil && b.root != nil && a.file != nil && b.file != nil &&
		os.SameFile(a.root, b.root) && a.root.Mode() == b.root.Mode() &&
		os.SameFile(a.file, b.file) && a.file.Mode() == b.file.Mode() &&
		a.file.Size() == b.file.Size() && a.file.ModTime().Equal(b.file.ModTime())
}
