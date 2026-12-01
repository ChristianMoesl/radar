package agentservice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Bind original native selectors, not file contents, inherited environment or
// loaded code. Empty override means the supplied runtime in this exact binary.
// Capture never materializes it, invokes Node or reads an override's contents.
func captureStartLaunchPolicy(ctx context.Context) (hostCommandSelection, error) {
	fail := func() (hostCommandSelection, error) { return hostCommandSelection{}, startPlanUnavailable() }
	if removalContextError(ctx) != nil {
		return fail()
	}
	selected, err := selectHostCommand()
	if err != nil || !validStartLaunchPath(selected.node) || selected.override != "" && !validStartLaunchPath(selected.override) || removalContextError(ctx) != nil {
		return fail()
	}
	return hostCommandSelection{node: strings.Clone(selected.node), override: strings.Clone(selected.override)}, nil
}

// The original native child inherits host cwd, independently of its registered
// workspace. Bind that path selection, not directory identity or script content.
func captureStartWorkingDirectory(ctx context.Context) (string, error) {
	if removalContextError(ctx) != nil {
		return "", startPlanUnavailable()
	}
	directory, err := os.Getwd()
	if err != nil || !validStartLaunchPath(directory) || removalContextError(ctx) != nil {
		return "", startPlanUnavailable()
	}
	// Some platforms can still return a cwd pathname after it was removed.
	// Require current path availability, not directory identity or reservation.
	info, err := os.Stat(directory)
	if err != nil || !info.IsDir() || removalContextError(ctx) != nil {
		return "", startPlanUnavailable()
	}
	return strings.Clone(directory), nil
}

func validStartLaunchPath(s string) bool {
	return s != "" && len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0 && filepath.IsAbs(s) && filepath.Clean(s) == s
}

func (c *startCapture) launchCurrent(ctx context.Context) bool {
	selected, err := captureStartLaunchPolicy(ctx)
	if err != nil || selected != c.launch {
		return false
	}
	directory, err := captureStartWorkingDirectory(ctx)
	return err == nil && directory == c.directory
}

func (p hostCommandSelection) retainedBytes() int {
	return 256 + 4*(len(p.node)+len(p.override))
}
