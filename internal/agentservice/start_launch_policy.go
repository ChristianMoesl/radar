package agentservice

import (
	"context"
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
	path := func(s string) bool {
		return s != "" && len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0 && filepath.IsAbs(s) && filepath.Clean(s) == s
	}
	if err != nil || !path(selected.node) || selected.override != "" && !path(selected.override) || removalContextError(ctx) != nil {
		return fail()
	}
	return hostCommandSelection{node: strings.Clone(selected.node), override: strings.Clone(selected.override)}, nil
}

func (c *startCapture) launchCurrent(ctx context.Context) bool {
	selected, err := captureStartLaunchPolicy(ctx)
	return err == nil && selected == c.launch
}

func (p hostCommandSelection) retainedBytes() int {
	return 256 + 4*(len(p.node)+len(p.override))
}
