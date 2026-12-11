// Package agentruntime materializes the SDK embedded in this exact Radar binary.
// Installers and atomic binary updates therefore cannot mix CLI/SDK revisions.
package agentruntime

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

//go:embed payload
var payload embed.FS

// Ensure returns an immutable, content-addressed runner. Old runtime directories
// are deliberately retained: a running Node process may still import from them.
// No registration, checkpoint, credentials or user project is changed here.
func Ensure(agentRoot string) (string, error) {
	data, err := bundledPayload()
	if err != nil {
		return "", err
	}
	return materialize(agentRoot, data)
}

// RunnerPath discloses the exact content-addressed supplied runner selected by
// this binary. It reads only embedded bytes: no filesystem inspection, directory
// creation, runtime extraction or existence/readiness claim is made here.
func RunnerPath(agentRoot string) (string, error) {
	data, err := bundledPayload()
	if err != nil {
		return "", err
	}
	_, _, runner, _ := runtimePaths(agentRoot, data)
	return runner, nil
}

func bundledPayload() ([]byte, error) {
	data, err := payload.ReadFile("payload/runtime.zip")
	if err != nil {
		return nil, errors.New("agent runtime not bundled in this development binary; build Radar with make build")
	}
	return data, nil
}

func runtimePaths(agentRoot string, data []byte) (cache, final, runner, id string) {
	id = fmt.Sprintf("%x", sha256.Sum256(data))
	cache = filepath.Join(agentRoot, ".runtime")
	final = filepath.Join(cache, id)
	runner = filepath.Join(final, "dist", "src", "runner.js")
	return
}

func materialize(agentRoot string, data []byte) (string, error) {
	if err := os.MkdirAll(agentRoot, 0700); err != nil {
		return "", err
	}
	if err := safeDirectory(agentRoot, false); err != nil {
		return "", err
	}
	cache, final, runner, id := runtimePaths(agentRoot, data)
	if err := os.Mkdir(cache, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	if err := safeDirectory(cache, true); err != nil {
		return "", err
	}
	ready := func() error {
		// A regular runner leaf alone does not exclude symlinked parents.
		// These are point-in-time checks, not a reservation or content attestation.
		for _, directory := range []string{final, filepath.Join(final, "dist"), filepath.Join(final, "dist", "src")} {
			if err := safeDirectory(directory, true); err != nil {
				return err
			}
		}
		if !runtimeCompletionMarker(final, id) {
			return fmt.Errorf("incomplete supplied agent runtime %s; preserve agent state", final)
		}
		info, err := os.Lstat(runner)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("supplied agent runner missing at %s", runner)
		}
		return nil
	}
	if _, err := os.Lstat(final); err == nil {
		return runner, ready()
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	stage, err := os.MkdirTemp(cache, ".prepare-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err := extract(stage, data); err != nil {
		return "", fmt.Errorf("unpack supplied agent runtime: %w", err)
	}
	if info, err := os.Lstat(filepath.Join(stage, "dist", "src", "runner.js")); err != nil || !info.Mode().IsRegular() {
		return "", errors.New("supplied agent runtime has no runner")
	}
	if err := os.WriteFile(filepath.Join(stage, ".complete"), []byte(id), 0600); err != nil {
		return "", err
	}
	// A competing daemon may have prepared the same content. Never replace an
	// existing tree; verify the winner before returning it.
	if err := os.Rename(stage, final); err != nil {
		if check := ready(); check != nil {
			return "", fmt.Errorf("activate supplied runtime: %w (%v)", err, check)
		}
	}
	return runner, ready()
}

// Read only a fixed-size completion leaf under a pinned real runtime
// directory. Nonblocking/no-follow descriptors refuse FIFO/device/symlink leaves
// without waiting for a writer. This validates the marker, not runtime contents,
// ownership, all ancestors, an atomic snapshot or continuously fresh evidence.
func runtimeCompletionMarker(dir, id string) bool {
	const size = sha256.Size * 2
	if len(id) != size {
		return false
	}
	flags := unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC
	dirFD, err := unix.Open(dir, flags|unix.O_DIRECTORY, 0)
	if err != nil {
		return false
	}
	directory := os.NewFile(uintptr(dirFD), dir)
	defer directory.Close()
	originalDir, err := directory.Stat()
	if err != nil || !originalDir.IsDir() || originalDir.Mode()&0077 != 0 {
		return false
	}
	fd, err := unix.Openat(dirFD, ".complete", flags, 0)
	if err != nil {
		return false
	}
	file := os.NewFile(uintptr(fd), filepath.Join(dir, ".complete"))
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !sameRuntimeMarker(before, before) {
		return false
	}
	marker, readErr := io.ReadAll(io.LimitReader(file, size+1))
	after, statErr := file.Stat()
	named, namedErr := os.Lstat(filepath.Join(dir, ".complete"))
	currentDir, dirErr := os.Lstat(dir)
	return readErr == nil && statErr == nil && namedErr == nil && dirErr == nil &&
		string(marker) == id && sameRuntimeMarker(before, after) && sameRuntimeMarker(after, named) &&
		currentDir.IsDir() && os.SameFile(originalDir, currentDir) && originalDir.Mode() == currentDir.Mode()
}

func sameRuntimeMarker(a, b os.FileInfo) bool {
	const size = sha256.Size * 2
	return a != nil && b != nil && a.Mode().IsRegular() && b.Mode().IsRegular() &&
		a.Size() == size && b.Size() == size && os.SameFile(a, b) && a.Mode() == b.Mode() &&
		a.ModTime().Equal(b.ModTime())
}

func safeDirectory(dir string, private bool) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	mask := os.FileMode(0022)
	if private {
		mask = 0077
	}
	if !info.IsDir() || info.Mode()&mask != 0 {
		return fmt.Errorf("supplied agent runtime requires a non-symlink, non-shared directory: %s", dir)
	}
	return nil
}

func extract(dir string, data []byte) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	links := map[string]string{}
	seen := map[string]bool{}
	directories := map[string]bool{".": true}
	mkdir := func(name string) error {
		if directories[name] {
			return nil
		}
		if err := root.MkdirAll(name, 0700); err != nil {
			return err
		}
		directories[name] = true
		return nil
	}
	var total uint64
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if !filepath.IsLocal(name) || path.Clean(name) != name || strings.Contains(name, "\\") || seen[name] || name == ".complete" {
			return fmt.Errorf("invalid runtime member %q", f.Name)
		}
		seen[name] = true
		total += f.UncompressedSize64
		if total > 512<<20 || f.UncompressedSize64 > 128<<20 {
			return errors.New("supplied agent runtime exceeds size limit")
		}
		if f.FileInfo().IsDir() {
			if err := mkdir(name); err != nil {
				return err
			}
			continue
		}
		if err := mkdir(path.Dir(name)); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			target, readErr := io.ReadAll(io.LimitReader(r, 4097))
			r.Close()
			if readErr != nil || len(target) > 4096 || !filepath.IsLocal(path.Join(path.Dir(name), string(target))) || path.IsAbs(string(target)) || strings.Contains(string(target), "\\") {
				return fmt.Errorf("unsafe runtime symlink %q", name)
			}
			links[name] = string(target)
			continue
		}
		if !f.Mode().IsRegular() {
			r.Close()
			return fmt.Errorf("unsupported runtime member %q", name)
		}
		mode := os.FileMode(0600) | f.Mode().Perm()&0100
		w, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			r.Close()
			return err
		}
		_, copyErr := io.Copy(w, r)
		closeErr := w.Close()
		r.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return err
		}
	}
	// Files are all written before links: no archive member can write through a
	// link, even to another directory inside the cache. os.Root confines access.
	for name, target := range links {
		if err := root.Symlink(target, name); err != nil {
			return err
		}
	}
	for name := range links {
		if _, err := root.Stat(name); err != nil {
			return fmt.Errorf("unresolvable runtime link %s: %w", name, err)
		}
	}
	return nil
}
