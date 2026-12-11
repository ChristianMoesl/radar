package agentruntime

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestSuppliedRuntimeRunnerDirectories(t *testing.T) {
	for _, component := range []string{"dist", "dist/src"} {
		for _, kind := range []string{"private", "private_read_only", "symlink_external", "symlink_internal", "dangling", "missing", "regular", "fifo", "group_access", "world_access", "shared_write"} {
			t.Run(component+"/"+kind, func(t *testing.T) {
				root := privateTemp(t)
				data := fixture(t, member{"dist/src/runner.js", "original runner", 0600})
				runner, err := materialize(root, data)
				if err != nil {
					t.Fatal(err)
				}
				cache, final, _, id := runtimePaths(root, data)
				directory := filepath.Join(final, component)
				originalRunner := runner
				valid := kind == "private" || kind == "private_read_only"
				var link string
				if !valid && kind != "group_access" && kind != "world_access" && kind != "shared_write" {
					retained := filepath.Join(privateTemp(t), "retained")
					if kind == "symlink_internal" {
						retained = directory + ".retained"
					}
					if err := os.Rename(directory, retained); err != nil {
						t.Fatal(err)
					}
					relative, err := filepath.Rel(directory, runner)
					if err != nil {
						t.Fatal(err)
					}
					originalRunner = filepath.Join(retained, relative)
					switch kind {
					case "symlink_external", "symlink_internal", "dangling":
						link = retained
						if kind == "dangling" {
							link += ".absent"
						}
						err = os.Symlink(link, directory)
					case "regular":
						err = os.WriteFile(directory, []byte("not a directory"), 0600)
					case "fifo":
						err = syscall.Mkfifo(directory, 0600)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				for name, mode := range map[string]os.FileMode{"private_read_only": 0500, "group_access": 0710, "world_access": 0704, "shared_write": 0720} {
					if kind == name {
						if err := os.Chmod(directory, mode); err != nil {
							t.Fatal(err)
						}
						if kind == "private_read_only" {
							t.Cleanup(func() {
								if err := os.Chmod(directory, 0700); err != nil {
									t.Error("restore fixture permissions for cleanup", err)
								}
							})
						}
					}
				}
				before, beforeErr := os.Lstat(directory)
				original, err := os.Lstat(originalRunner)
				if err != nil {
					t.Fatal(err)
				}
				got, reuseErr := materialize(root, data)
				if (reuseErr == nil) != valid || valid && got != runner {
					t.Fatal("unsafe or valid runner directory misclassified", reuseErr)
				}
				after, afterErr := os.Lstat(directory)
				if os.IsNotExist(beforeErr) {
					if !os.IsNotExist(afterErr) {
						t.Fatal("missing runner directory was repaired")
					}
				} else if beforeErr != nil || afterErr != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
					t.Fatal("runner directory was changed or replaced")
				}
				if link != "" {
					if target, err := os.Readlink(directory); err != nil || target != link {
						t.Fatal("runner directory link was changed", err)
					}
				}
				unchanged, err := os.Lstat(originalRunner)
				if err != nil || !os.SameFile(original, unchanged) || original.Mode() != unchanged.Mode() {
					t.Fatal("original runner was changed or replaced", err)
				}
				body, err := os.ReadFile(originalRunner)
				if err != nil || string(body) != "original runner" {
					t.Fatal("original runner contents changed", err)
				}
				marker, err := os.ReadFile(filepath.Join(final, ".complete"))
				if err != nil || string(marker) != id {
					t.Fatal("completion marker changed", err)
				}
				entries, err := os.ReadDir(cache)
				if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(final) {
					t.Fatal("refusal extracted or replaced runtime", err)
				}
			})
		}
	}
}
