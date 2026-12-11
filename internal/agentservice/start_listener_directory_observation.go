package agentservice

import (
	"context"
	"os"
	"path/filepath"
)

// Metadata only, independently of native MkdirAll or its returned error. Do not
// create, list, open, chmod or follow the two immediate directory targets. Native
// preparation may retain existing permissions or symlinks; such a symlink is not
// a real-directory observation. This is not a private-permission or all-ancestor
// check, attribution to native creation, listener readiness or retry authority.
type startListenerDirectoryFiles struct{ parent, directory os.FileInfo }

func (c *startCapture) observeListenerDirectory(ctx context.Context) (startListenerDirectoryFiles, error) {
	fail := func() (startListenerDirectoryFiles, error) {
		return startListenerDirectoryFiles{}, startPlanUnavailable()
	}
	original, ok := c.runner.Declaration()
	if !ok || !c.runner.ValidFor(c.reg.ID, c.reg.Workspace) || original.ListenerSocket != c.files.socketPath || removalContextError(ctx) != nil {
		return fail()
	}
	directory := filepath.Dir(original.ListenerSocket)
	parent := filepath.Dir(directory)
	before, err := os.Lstat(parent)
	if err != nil || !before.IsDir() || removalContextError(ctx) != nil {
		return fail()
	}
	leaf, err := os.Lstat(directory)
	if err != nil || !leaf.IsDir() || removalContextError(ctx) != nil {
		return fail()
	}
	after, err := os.Lstat(parent)
	if err != nil || !after.IsDir() || !os.SameFile(before, after) || before.Mode() != after.Mode() || removalContextError(ctx) != nil {
		return fail()
	}
	return startListenerDirectoryFiles{parent: before, directory: leaf}, nil
}

func sameStartListenerDirectory(a, b startListenerDirectoryFiles) bool {
	return a.parent != nil && b.parent != nil && a.directory != nil && b.directory != nil &&
		os.SameFile(a.parent, b.parent) && a.parent.Mode() == b.parent.Mode() &&
		os.SameFile(a.directory, b.directory) && a.directory.Mode() == b.directory.Mode()
}
