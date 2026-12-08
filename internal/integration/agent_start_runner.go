package integration

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

// AgentStartRunnerDeclaration is the original native launch selection and exact
// registered entrypoint argument, not executable/script contents or resolution.
// Empty HostOverride selects the supplied runtime in the same Radar binary.
// Entrypoint may be relative: it is disclosed as declared, never resolved here.
// WorkingDirectory is the original host cwd path, not directory identity.
// LogPath is the original append/create target for both stdout and stderr;
// LogExists distinguishes append-to-original from exclusive-create-if-absent.
// DaemonSocket and RadarBinary are the original injected native control paths;
// RadarBinaryOverride records explicit selection versus this same executable.
// This discloses selectors, never contents or an independently verified effect.
// Workspace is the runner's original registered binding, not host process cwd.
type AgentStartRunnerDeclaration struct {
	ID                                                        string
	Workspace                                                 protocol.AgentWorkspaceBinding
	LogExists, RadarBinaryOverride                            bool
	DaemonSocket, RadarBinary                                 string
	Node, HostOverride, Entrypoint, WorkingDirectory, LogPath string
}

// AgentStartRunnerPreview carries private immutable data for trusted effect
// approval. It serializes as {}, has no executor and cannot be reconstituted
// from JSON. Missing evidence is unknown, never an empty/no-launch policy.
type AgentStartRunnerPreview struct{ data *agentStartRunnerData }
type agentStartRunnerData struct {
	declaration AgentStartRunnerDeclaration
	bytes       int
}

var agentStartRunnerID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func NewAgentStartRunnerPreview(d AgentStartRunnerDeclaration) (AgentStartRunnerPreview, error) {
	fail := func() (AgentStartRunnerPreview, error) {
		return AgentStartRunnerPreview{}, errors.New("exact original startup runner disclosure unavailable")
	}
	text := func(s string) bool {
		return s != "" && len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
	}
	path := func(s string) bool { return text(s) && filepath.IsAbs(s) && filepath.Clean(s) == s }
	b := d.Workspace
	if !agentStartRunnerID.MatchString(d.ID) || !text(b.ID) || !path(b.Path) || !path(d.Node) || !path(d.WorkingDirectory) || !path(d.DaemonSocket) || !path(d.RadarBinary) || !path(d.LogPath) || filepath.Base(d.LogPath) != "runner.log" || filepath.Base(filepath.Dir(d.LogPath)) != d.ID || d.HostOverride != "" && !path(d.HostOverride) || !text(d.Entrypoint) || strings.TrimSpace(d.Entrypoint) == "" {
		return fail()
	}
	if b.Mode != "local" && b.Mode != "sbx" || b.Mode == "local" && b.Sandbox != "" || b.Mode == "sbx" && !agentStartSandboxName.MatchString(b.Sandbox) {
		return fail()
	}
	d.ID, d.Node, d.HostOverride, d.Entrypoint = strings.Clone(d.ID), strings.Clone(d.Node), strings.Clone(d.HostOverride), strings.Clone(d.Entrypoint)
	d.WorkingDirectory, d.LogPath = strings.Clone(d.WorkingDirectory), strings.Clone(d.LogPath)
	d.DaemonSocket, d.RadarBinary = strings.Clone(d.DaemonSocket), strings.Clone(d.RadarBinary)
	d.Workspace = protocol.AgentWorkspaceBinding{ID: strings.Clone(b.ID), Path: strings.Clone(b.Path), Mode: strings.Clone(b.Mode), Sandbox: strings.Clone(b.Sandbox)}
	size := len(d.ID) + len(b.ID) + len(b.Path) + len(b.Mode) + len(b.Sandbox) + len(d.Node) + len(d.HostOverride) + len(d.Entrypoint) + len(d.WorkingDirectory) + len(d.LogPath) + len(d.DaemonSocket) + len(d.RadarBinary)
	return AgentStartRunnerPreview{data: &agentStartRunnerData{declaration: d, bytes: 1024 + 4*size}}, nil
}

func (p AgentStartRunnerPreview) ValidFor(id string, binding protocol.AgentWorkspaceBinding) bool {
	return p.data != nil && p.data.declaration.ID == id && p.data.declaration.Workspace == binding
}
func (p AgentStartRunnerPreview) Declaration() (AgentStartRunnerDeclaration, bool) {
	if p.data == nil {
		return AgentStartRunnerDeclaration{}, false
	}
	return p.data.declaration, true
}
func (p AgentStartRunnerPreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}
