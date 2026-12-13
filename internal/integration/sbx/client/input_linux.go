package client

import (
	"path/filepath"
	"strings"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// Both Radar create paths emit create --name NAME [--kit PATH] [--env-file PATH]
// AGENT MOUNT... . Only positional mounts are eligible, never kit or env paths.
func createMounts(args []string) []string {
	if len(args) < 5 || args[0] != "create" || args[1] != "--name" {
		return nil
	}
	args = args[3:]
	for len(args) >= 2 && (args[0] == "--kit" || args[0] == "--env-file") {
		args = args[2:]
	}
	if len(args) < 2 || strings.HasPrefix(args[0], "-") {
		return nil
	}
	return args[1:]
}

func drivePromptForCreate(args []string) (*DrivePrompt, error) {
	var mounts []string
	for _, mount := range createMounts(args) {
		path, _ := splitReadOnly(mount)
		if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n") {
			continue
		}
		// WSL2 exposes Windows drives via 9p, not necessarily under /mnt/c.
		var fs unix.Statfs_t
		if unix.Statfs(path, &fs) == nil && fs.Type == unix.V9FS_MAGIC {
			mounts = append(mounts, path)
		}
	}
	if len(mounts) == 0 {
		return nil, nil
	}
	return openDrivePrompt(mounts)
}

func openDrivePrompt(mounts []string) (*DrivePrompt, error) {
	master, slave, err := pty.Open()
	if err != nil {
		return nil, err
	}
	p := &DrivePrompt{Stdin: slave, master: master, mounts: mounts}
	// Bound *reads*, not provisioning: any unknown prompt gets EOF after a
	// second, even if SBX never writes a newline or the caller has no deadline.
	term, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err == nil {
		term.Lflag &^= unix.ICANON | unix.ECHO
		term.Cc[unix.VMIN], term.Cc[unix.VTIME] = 0, 10
		err = unix.IoctlSetTermios(int(slave.Fd()), unix.TCSETS, term)
	}
	if err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}
