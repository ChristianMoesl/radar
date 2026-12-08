package agentservice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/socket"
)

// Bind original native selectors, not file contents, inherited environment or
// loaded code. Empty override means the supplied runtime in this exact binary.
// Capture never materializes it, invokes Node or reads an override's contents.
// Node bootstrap/options and module-search overrides are not disclosed by this
// admission: refuse them rather than retain their values or silently approve code.
func captureStartLaunchPolicy(ctx context.Context) (hostCommandSelection, error) {
	fail := func() (hostCommandSelection, error) { return hostCommandSelection{}, startPlanUnavailable() }
	if removalContextError(ctx) != nil || os.Getenv("NODE_OPTIONS") != "" || os.Getenv("NODE_PATH") != "" {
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

// Only these two native control selectors, never the inherited environment or
// provider credential values. Empty RADAR_BINARY selects this same executable.
// This resolves paths without connecting to a daemon or executing/reading code.
type startControlEnvironment struct {
	socket, binary string
	binaryOverride bool
}

func captureStartControlEnvironment(ctx context.Context) (startControlEnvironment, error) {
	fail := func() (startControlEnvironment, error) { return startControlEnvironment{}, startPlanUnavailable() }
	if removalContextError(ctx) != nil {
		return fail()
	}
	daemonSocket, err := socket.Path()
	if err != nil || !validStartLaunchPath(daemonSocket) {
		return fail()
	}
	binary := os.Getenv("RADAR_BINARY")
	override := binary != ""
	if !override {
		binary, err = os.Executable()
	}
	if err != nil || !validStartLaunchPath(binary) || removalContextError(ctx) != nil {
		return fail()
	}
	return startControlEnvironment{socket: strings.Clone(daemonSocket), binary: strings.Clone(binary), binaryOverride: override}, nil
}

func (e startControlEnvironment) retainedBytes() int {
	return 256 + 4*(len(e.socket)+len(e.binary))
}

// Pin the retained runner's admitted lack of Node bootstrap/search overrides,
// even if ambient values change around admission and environment capture.
// These trailing entries also override inherited duplicates at exec. Other
// inherited values remain ordinary native inputs, not captured/attested policy.
func (e startControlEnvironment) retainedEnvironment() []string {
	return append(os.Environ(), "NODE_OPTIONS=", "NODE_PATH=", "RADAR_SOCKET="+e.socket, "RADAR_BINARY="+e.binary)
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
	if err != nil || directory != c.directory {
		return false
	}
	control, err := captureStartControlEnvironment(ctx)
	return err == nil && control == c.control
}

func (p hostCommandSelection) retainedBytes() int {
	return 256 + 4*(len(p.node)+len(p.override))
}
