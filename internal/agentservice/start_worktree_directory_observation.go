package agentservice

import (
	"context"
	"os"
)

// A real anchor and every original EnsureWorktree destination, not Git checkout,
// branch, repository, copy-file, setup, ownership or sandbox-access attestation.
// Never run Git, list/read contents, follow target symlinks, create or repair.
// Known empty is not evidence that any resource is present or absent.
type startWorktreeDirectoryFiles struct {
	anchor      os.FileInfo
	directories []os.FileInfo
}

func (c *startCapture) observeWorktreeDirectories(ctx context.Context) (startWorktreeDirectoryFiles, error) {
	fail := func() (startWorktreeDirectoryFiles, error) {
		return startWorktreeDirectoryFiles{}, startPlanUnavailable()
	}
	if !c.worktrees.ValidFor(c.reg.Workspace) || c.worktrees.Count() == 0 || removalContextError(ctx) != nil {
		return fail()
	}
	before, err := os.Lstat(c.reg.Workspace.Path)
	if err != nil || !before.IsDir() || removalContextError(ctx) != nil {
		return fail()
	}
	files := startWorktreeDirectoryFiles{anchor: before, directories: make([]os.FileInfo, c.worktrees.Count())}
	for i := range files.directories {
		target, ok := c.worktrees.Worktree(i)
		if !ok || removalContextError(ctx) != nil {
			return fail()
		}
		info, err := os.Lstat(target.Path)
		if err != nil || !info.IsDir() || removalContextError(ctx) != nil {
			return fail()
		}
		files.directories[i] = info
	}
	after, err := os.Lstat(c.reg.Workspace.Path)
	if err != nil || !after.IsDir() || !sameStopFile(before, after) || removalContextError(ctx) != nil {
		return fail()
	}
	return files, nil
}

func sameStartWorktreeDirectories(a, b startWorktreeDirectoryFiles) bool {
	if a.anchor == nil || b.anchor == nil || !sameStopFile(a.anchor, b.anchor) || len(a.directories) == 0 || len(a.directories) != len(b.directories) {
		return false
	}
	for i, info := range a.directories {
		if info == nil || b.directories[i] == nil || !sameStopFile(info, b.directories[i]) {
			return false
		}
	}
	return true
}
