package agentservice

import (
	"context"
	"os"

	"radar/internal/integration"
)

// Independently observed metadata, not retained execution authority or proof of
// native creation. The immediate shared parent and workspace child must both be
// real directories with private permission bits. Do not list/read contents,
// follow either target symlink, chmod, ensure or repair anything.
type startSharedDirectoryFiles struct {
	parent, child os.FileInfo
}

func (c *startCapture) observeSharedDirectory(ctx context.Context) (startSharedDirectoryFiles, error) {
	fail := func() (startSharedDirectoryFiles, error) {
		return startSharedDirectoryFiles{}, startPlanUnavailable()
	}
	policy, ok := c.sharedDirectory.Directory()
	if !ok || !c.sharedDirectory.ValidFor(c.reg.Workspace) || policy.Effect != integration.AgentStartSharedDirectoryEnsurePrivate || removalContextError(ctx) != nil {
		return fail()
	}
	privateDirectory := func(info os.FileInfo, err error) bool {
		return err == nil && info.IsDir() && info.Mode().Perm() == 0700
	}
	parent, err := os.Lstat(policy.Parent)
	if !privateDirectory(parent, err) || removalContextError(ctx) != nil {
		return fail()
	}
	child, err := os.Lstat(policy.Path)
	if !privateDirectory(child, err) || removalContextError(ctx) != nil {
		return fail()
	}
	// Bracket this child lookup itself, independently of registration capture.
	// The two complete observations will also have to match across the probe.
	after, err := os.Lstat(policy.Parent)
	if !privateDirectory(after, err) || !os.SameFile(parent, after) || parent.Mode() != after.Mode() || removalContextError(ctx) != nil {
		return fail()
	}
	return startSharedDirectoryFiles{parent: parent, child: child}, nil
}

func sameStartSharedDirectory(a, b startSharedDirectoryFiles) bool {
	return a.parent != nil && b.parent != nil && a.child != nil && b.child != nil &&
		os.SameFile(a.parent, b.parent) && a.parent.Mode() == b.parent.Mode() &&
		os.SameFile(a.child, b.child) && a.child.Mode() == b.child.Mode()
}
