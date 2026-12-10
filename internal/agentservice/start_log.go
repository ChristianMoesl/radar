package agentservice

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Only target identity/mode, never log contents, size or timestamps. A stopped
// runner's existing log may still grow; that is not new replacement authority.
func captureStartLog(ctx context.Context, id string) (os.FileInfo, error) {
	if removalContextError(ctx) != nil {
		return nil, startPlanUnavailable()
	}
	dir, err := instanceDir(id)
	if err != nil {
		return nil, startPlanUnavailable()
	}
	info, err := os.Lstat(filepath.Join(dir, "runner.log"))
	if os.IsNotExist(err) && removalContextError(ctx) == nil {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || removalContextError(ctx) != nil {
		return nil, startPlanUnavailable()
	}
	return info, nil
}

// Log leaves (including absence or a hard-linked original inode) do not bind
// their parents. Independently bracket each observation read with the ORIGINAL
// root/instance identities and modes, not only the earlier registration reads.
// A log-only directory failure withholds the log fact, not earlier independent
// registration/listener observations. No contents are read; no repair or
// admission is performed.
func (c *startCapture) observeLog(ctx context.Context) (os.FileInfo, error) {
	originalDirectories := func() bool {
		dir, err := instanceDir(c.reg.ID)
		if err != nil || filepath.Dir(dir) != c.files.rootPath {
			return false
		}
		root, rootErr := os.Lstat(c.files.rootPath)
		instance, instanceErr := os.Lstat(dir)
		return rootErr == nil && instanceErr == nil && sameStopFile(c.files.root, root) && sameStopFile(c.files.instance, instance)
	}
	if removalContextError(ctx) != nil || !originalDirectories() {
		return nil, startPlanUnavailable()
	}
	info, err := captureStartLog(ctx, c.reg.ID)
	if err != nil || !originalDirectories() || removalContextError(ctx) != nil {
		return nil, startPlanUnavailable()
	}
	return info, nil
}

func sameStartLog(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Mode().IsRegular() && b.Mode().IsRegular() && os.SameFile(a, b) && a.Mode() == b.Mode()
}

func (c *startCapture) logCurrent(ctx context.Context) bool {
	info, err := captureStartLog(ctx, c.reg.ID)
	return err == nil && sameStartLog(c.log, info)
}

// Open only the original append target, or exclusively create an originally
// absent leaf in the original instance directory. Pin the directory descriptor,
// refuse symlink/FIFO substitutions without blocking, and verify both descriptor
// and named leaf before advancing continuity to our own accepted creation.
// This does not reserve pathnames or prevent later external writes/replacement.
func (c *startCapture) openLog(ctx context.Context) (*os.File, error) {
	fail := func() (*os.File, error) { return nil, startPlanUnavailable() }
	if !c.ownerCurrent(ctx) {
		return fail()
	}
	dir, err := instanceDir(c.reg.ID)
	if err != nil {
		return fail()
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return fail()
	}
	parent := os.NewFile(uintptr(fd), dir)
	defer parent.Close()
	info, err := parent.Stat()
	if err != nil || !os.SameFile(info, c.files.instance) || removalContextError(ctx) != nil {
		return fail()
	}
	flags := unix.O_WRONLY | unix.O_APPEND | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC
	if c.log == nil {
		flags |= unix.O_CREAT | unix.O_EXCL
	}
	leaf, err := unix.Openat(fd, "runner.log", flags, 0600)
	if err != nil {
		return fail()
	}
	file := os.NewFile(uintptr(leaf), filepath.Join(dir, "runner.log"))
	accepted := false
	defer func() {
		if !accepted {
			file.Close()
		}
	}()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || c.log != nil && !sameStartLog(c.log, opened) {
		return fail()
	}
	if c.log == nil && opened.Mode().Perm()&0077 != 0 {
		return fail()
	}
	named, err := captureStartLog(ctx, c.reg.ID)
	if err != nil || !sameStartLog(opened, named) || removalContextError(ctx) != nil || !time.Now().Before(c.expires) {
		return fail()
	}
	// This is our accepted target, never a freshly adopted pre-existing leaf.
	c.log = opened
	if !c.ownerCurrent(ctx) {
		return fail()
	}
	accepted = true
	return file, nil
}
