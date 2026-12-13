package client

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"radar/internal/command"
)

func TestCreateMountsExcludeKitAndEnv(t *testing.T) {
	args := []string{"create", "--name", "fixture", "--kit", "/mnt/c/kit", "--env-file", "/mnt/c/env", "/mnt/c/agent", "/anchor", "/mnt/c/my notes:ro"}
	if got := createMounts(args); !slices.Equal(got, args[8:]) {
		t.Fatalf("unexpected mounts: %q", got)
	}
	for _, bad := range [][]string{args[:7], {"create", "--name", "fixture", "--other", "/mnt/c/option", "shell", "/anchor"}} {
		if got := createMounts(bad); len(got) != 0 {
			t.Fatalf("unexpected mounts for %q: %q", bad, got)
		}
	}
}

const windowsPrompt = "warning: /mnt/c/my notes is on a Windows drive mounted into WSL, so file access from sbx is slow and some Linux file operations can fail. Use sbx.exe, the Windows build, for this directory, or move the directory into the WSL file system\nCreate the sandbox anyway? (y/N) "

func TestDrivePromptPrivateInput(t *testing.T) {
	for _, tc := range []struct {
		name, prompt, want string
	}{
		{"matched once", windowsPrompt, "y"},
		{"other mount", strings.Replace(windowsPrompt, "my notes", "other", 1), ""},
		{"generic question", "Create the sandbox anyway? (y/N) ", ""},
		{"different warning", strings.Replace(windowsPrompt, "slow", "different", 1), ""},
		{"intervening text", strings.Replace(windowsPrompt, "\n", "\nother warning\n", 1), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, err := openDrivePrompt([]string{"/mnt/c/my notes"})
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			// A repeated or unrelated prompt must see EOF, not another yes.
			cmd := command.CommandContext(ctx, "/bin/sh", "-c", `
[ -t 0 ] && [ ! -t 1 ] && [ ! -t 2 ] || exit 1
printf '%s' "$1" >&2
if IFS= read -r answer; then
	printf '%s' "$answer"
	printf '\n%s' "$1" >&2
	if IFS= read -r again; then exit 2; fi
fi
`, "fixture", tc.prompt)
			cmd.Stdin, cmd.Stderr = p.Stdin, p
			got, err := cmd.Output()
			if err != nil || string(got) != tc.want {
				t.Fatalf("answer=%q err=%v", got, err)
			}
		})
	}
}

func TestDrivePromptSplitOutput(t *testing.T) {
	p, err := openDrivePrompt([]string{"/mnt/c/my notes"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.Write([]byte(strings.Repeat("x", 128<<10) + "\n")); err != nil || len(p.tail) > 64<<10 {
		t.Fatal("unbounded diagnostic")
	}
	for _, b := range []byte(windowsPrompt) {
		if _, err := p.Write([]byte{b}); err != nil {
			t.Fatal(err)
		}
	}
	var answer [8]byte
	n, err := p.Stdin.Read(answer[:])
	if err != nil || string(answer[:n]) != "y\n" || len(p.tail) != 0 {
		t.Fatalf("answer=%q err=%v tail=%d", answer[:n], err, len(p.tail))
	}
}
