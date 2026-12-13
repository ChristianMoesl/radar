package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCapturedInputAtExecutableBoundary(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"sbx", "sbx.exe", "wslpath"} {
		script := `#!/bin/sh
[ ! -t 0 ] || exit 42
printf '%s\n' "$@"
`
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"sbx", []string{"version", "--json"}},
		{"sbx.exe", []string{"ls", "--json"}},
		{"sbx", []string{"create", "--name", "fixture", "shell", dir}},
		{"sbx", []string{"exec", "--workdir", dir, "fixture", "sh", "-c", "echo --no-input"}},
		{"wslpath", []string{"-u", `C:\Users\Public`}},
	} {
		want := strings.Join(tc.args, "\n")
		if tc.name != "wslpath" {
			want = "--no-input\n" + want
		}
		got, err := (ExecRunner{}).Run(t.Context(), dir, tc.name, tc.args...)
		if err != nil || got != want {
			t.Errorf("%s %q: got %q, %v; want %q", tc.name, tc.args, got, err, want)
		}
	}
}
