package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"radar/internal/integration"
	"radar/internal/integration/workspace"
	workspacegroup "radar/internal/integration/workspace/group"
)

// Capture only after the creator's note transaction has ended and no member
// exists. Use the linked checkout itself as the Git path binding, not an
// invented registered repository/branch. The complete owner must remain equal
// throughout I/O, so a newly published member can never enter this fallback.
func newPendingCleanupRemoval(root string, owner workspacegroup.Workspace, path string) (*cleanupRemoval, error) {
	for _, member := range owner.Members {
		if filepath.Clean(member.Path) == filepath.Clean(path) {
			return nil, fmt.Errorf("managed worktree registration changed; preview cleanup again")
		}
	}
	return newCleanupRemoval(root, owner, workspacegroup.Member{Path: path, Repository: path}, nil, nil)
}

func (p *cleanupRemoval) executePending(ctx context.Context, mode integration.CleanupMode) error {
	if mode != integration.CleanupSafe && mode != integration.CleanupConfirmed {
		return fmt.Errorf("unregistered worktree cleanup requires safe or confirmed mode")
	}
	// Qualify actual linked-checkout identity without requiring a branch: an
	// unregistered detached checkout is removable too, but its refs are kept.
	reads := cleanupRemovalRunner{Runner: cleanupValidationRunner{}, binding: p}
	top, err := reads.Run(ctx, p.member.Path, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	dir, err := reads.Run(ctx, p.member.Path, "git", "rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return err
	}
	backlink := strings.TrimSpace(string(p.pointers[filepath.Join(p.gitDir, "gitdir")]))
	if !filepath.IsAbs(backlink) {
		backlink = filepath.Join(p.gitDir, backlink)
	}
	if cleanPhysicalPath(top) != cleanPhysicalPath(p.member.Path) || cleanPhysicalPath(dir) != cleanPhysicalPath(p.gitDir) || cleanPhysicalPath(backlink) != cleanPhysicalPath(filepath.Join(p.member.Path, ".git")) {
		return fmt.Errorf("unregistered worktree identity changed; preview cleanup again")
	}
	runner := cleanupRemovalRunner{Runner: workspace.ExecRunner{}, binding: p}
	if _, err := workspace.RemoveWorktree(ctx, runner, p.member.Path, mode); err != nil {
		return err
	}
	// The runner independently checks checkout absence after a successful native
	// exit. Require the originally pinned linked administration to be absent too;
	// never report an ignored/partial removal as complete or retry its effects.
	if _, err := os.Lstat(p.gitDir); !os.IsNotExist(err) {
		if err != nil {
			return fmt.Errorf("unregistered Git administration removal could not be observed: %w", err)
		}
		return fmt.Errorf("unregistered Git administration remains or was replaced after removal; inspect before retrying")
	}
	// Nothing was registered: validate fresh authority, but publish no metadata.
	return p.refresh(ctx)
}
