package agentruntime

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSuppliedRunnerPathDisclosesWithoutFilesystemEffects(t *testing.T) {
	for _, kind := range []string{"absent", "non_directory", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			root := filepath.Join(privateTemp(t), "unavailable")
			switch kind {
			case "non_directory":
				if err := os.WriteFile(root, []byte("not a directory"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink(filepath.Join(privateTemp(t), "absent"), root); err != nil {
					t.Fatal(err)
				}
			}
			before, beforeErr := os.Lstat(root)
			data, bundledErr := bundledPayload()
			runner, err := RunnerPath(root)
			if bundledErr != nil {
				if err == nil || runner != "" {
					t.Fatal("missing bundle became runtime authority")
				}
				return
			}
			after, afterErr := os.Lstat(root)
			if os.IsNotExist(beforeErr) {
				if !os.IsNotExist(afterErr) {
					t.Fatal("disclosure created its root")
				}
			} else if beforeErr != nil || afterErr != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
				t.Fatal("disclosure changed its root")
			}
			_, _, want, _ := runtimePaths(root, data)
			if err != nil || runner != want {
				t.Fatal("disclosure inspected unavailable target", err)
			}
			if _, err := os.Lstat(filepath.Join(root, ".runtime")); err == nil {
				t.Fatal("disclosure materialized runtime")
			}
		})
	}
}

func TestRuntimePathDeclarationMatchesNativeActivation(t *testing.T) {
	root := privateTemp(t)
	for _, body := range []string{"first", "second"} {
		data := fixture(t, member{"dist/src/runner.js", body, 0600})
		_, _, declared, _ := runtimePaths(root, data)
		runner, err := materialize(root, data)
		if err != nil || runner != declared {
			t.Fatal("activation changed original runtime target", err)
		}
	}
}
