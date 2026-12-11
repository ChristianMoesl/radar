package agentruntime

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSuppliedRuntimeCompletionMarkerLeaves(t *testing.T) {
	for _, kind := range []string{"regular", "wrong", "empty", "oversized", "missing", "directory", "symlink", "fifo"} {
		t.Run(kind, func(t *testing.T) {
			root := privateTemp(t)
			data := fixture(t, member{"dist/src/runner.js", "fixture runner", 0600})
			runner, err := materialize(root, data)
			if err != nil {
				t.Fatal(err)
			}
			cache, final, _, id := runtimePaths(root, data)
			marker := filepath.Join(final, ".complete")
			outside := filepath.Join(privateTemp(t), "unrelated-marker")
			if err := os.WriteFile(outside, []byte(id), 0600); err != nil {
				t.Fatal(err)
			}
			if kind != "regular" {
				if err := os.Remove(marker); err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "wrong", "empty", "oversized":
				body := strings.Repeat("x", len(id))
				if kind == "empty" {
					body = ""
				}
				if kind == "oversized" {
					body = id + strings.Repeat("x", 1<<20)
				}
				err = os.WriteFile(marker, []byte(body), 0600)
			case "directory":
				err = os.Mkdir(marker, 0700)
			case "symlink":
				err = os.Symlink(outside, marker)
			case "fifo":
				err = syscall.Mkfifo(marker, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, beforeErr := os.Lstat(marker)
			// Isolate the original unbounded FIFO read: a regression is killed and
			// reaped, never left as a stuck test goroutine or background worker.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRuntimeCompletionMarkerFixtureProcess$")
			cmd.Env = append(os.Environ(), "RADAR_TEST_RUNTIME_MARKER_ROOT="+root)
			output, runErr := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatal("completion-marker read blocked on a non-regular leaf")
			}
			if runErr != nil {
				t.Fatalf("fixture process failed: %v\n%s", runErr, output)
			}
			want := "MARKER_REFUSED\n"
			if kind == "regular" {
				want = "MARKER_ACCEPTED\n"
			}
			if !bytes.Contains(output, []byte(want)) {
				t.Fatalf("unsafe or valid completion marker misclassified: %s", output)
			}
			after, afterErr := os.Lstat(marker)
			if os.IsNotExist(beforeErr) {
				if !os.IsNotExist(afterErr) {
					t.Fatal("missing marker was repaired")
				}
			} else if beforeErr != nil || afterErr != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("marker inspection modified or replaced its leaf")
			}
			for path, want := range map[string]string{runner: "fixture runner", outside: id} {
				got, err := os.ReadFile(path)
				if err != nil || string(got) != want {
					t.Fatal("refusal altered runtime or unrelated marker", err)
				}
			}
			entries, err := os.ReadDir(cache)
			if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(final) {
				t.Fatal("refusal extracted or replaced runtime", err)
			}
		})
	}
}

func TestRuntimeCompletionMarkerFixtureProcess(t *testing.T) {
	root := os.Getenv("RADAR_TEST_RUNTIME_MARKER_ROOT")
	if root == "" {
		return
	}
	data := fixture(t, member{"dist/src/runner.js", "fixture runner", 0600})
	if _, err := materialize(root, data); err != nil {
		fmt.Println("MARKER_REFUSED")
	} else {
		fmt.Println("MARKER_ACCEPTED")
	}
}

func TestRuntimeCompletionMarkerMetadataContinuity(t *testing.T) {
	for _, kind := range []string{"unchanged", "nil", "replacement", "mode", "size", "mtime", "directory"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(privateTemp(t), ".complete")
			if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 64), 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "replacement", "directory":
				if err := os.Rename(path, path+".retained"); err != nil {
					t.Fatal(err)
				}
				if kind == "replacement" {
					err = os.WriteFile(path, bytes.Repeat([]byte("x"), 64), 0600)
				} else {
					err = os.Mkdir(path, 0700)
				}
			case "mode":
				err = os.Chmod(path, 0640)
			case "size":
				err = os.WriteFile(path, bytes.Repeat([]byte("x"), 65), 0600)
			case "mtime":
				at := before.ModTime().Add(time.Second)
				err = os.Chtimes(path, at, at)
			}
			if err != nil {
				t.Fatal(err)
			}
			after, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "nil" {
				after = nil
			}
			if got := sameRuntimeMarker(before, after); got != (kind == "unchanged") {
				t.Fatal("marker metadata continuity misclassified", kind)
			}
			if sameRuntimeMarker(nil, nil) {
				t.Fatal("unknown marker became evidence")
			}
		})
	}
}
