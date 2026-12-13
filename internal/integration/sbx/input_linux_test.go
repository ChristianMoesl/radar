package sbx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	sbxclient "radar/internal/integration/sbx/client"
	"radar/internal/setup"
)

// Use a real Windows filesystem for mount detection, but only run our fixture.
// The script never reads the mount and never talks to a real daemon.
func TestNativeWSLDriveCreate(t *testing.T) {
	var fs unix.Statfs_t
	if !sbxclient.IsWSL() || unix.Statfs("/mnt/c", &fs) != nil || fs.Type != unix.V9FS_MAGIC {
		t.Skip("requires native WSL2 with a Windows drive at /mnt/c")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = create ] && [ -t 0 ] || exit 1
printf 'warning: /mnt/c is on a Windows drive mounted into WSL, so file access from sbx is slow and some Linux file operations can fail. Use sbx.exe, the Windows build, for this directory, or move the directory into the WSL file system\nCreate the sandbox anyway? (y/N) ' >&2
IFS= read -r answer && [ "$answer" = y ] || exit 2
if [ "$3" = workspace ]; then echo 'later failure' >&2; exit 3; fi
echo created
`
	if err := os.WriteFile(filepath.Join(dir, "sbx"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := (sbxclient.ExecRunner{}).Run(ctx, dir, "sbx", "create", "--name", "workspace", "--env-file", "/mnt/c/env", "shell", dir, "/mnt/c:ro")
	if err == nil || !strings.HasSuffix(err.Error(), "failed: later failure") {
		t.Fatalf("unexpected diagnostic: %v", err)
	}
	out, err := (setupRunner{setup.RealSystem{}}).Run(ctx, dir, "sbx", "create", "--name", "probe", "shell", dir, "/mnt/c")
	if err != nil || out != "created\n" {
		t.Fatalf("setup: %q, %v", out, err)
	}
}
