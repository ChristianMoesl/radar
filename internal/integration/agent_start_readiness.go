package integration

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

// AgentStartReadinessPreview retains the original optional sandbox readiness
// invocation for explicit private approval. It is not a readiness observation,
// executable/environment attestation, consent or permission to retry. Zero is
// unknown, not known empty. No command, target or directory enters JSON.
type AgentStartReadinessPreview struct {
	Sandbox string        `json:"-"`
	Path    string        `json:"-"`
	Timeout time.Duration `json:"-"`
	known   bool
	data    *agentStartReadinessData
}
type agentStartReadinessData struct {
	sandbox, path string
	argv          []string
	timeout       time.Duration
	bytes         int
}

// NewAgentStartReadinessPreview copies exact argv, including empty arguments,
// whitespace, repetitions and string backing, without shell evaluation. Bounds
// are private admission limits, not changes to ordinary readiness semantics.
func NewAgentStartReadinessPreview(sandbox, path string, argv []string, timeout time.Duration) (AgentStartReadinessPreview, error) {
	fail := func() (AgentStartReadinessPreview, error) {
		return AgentStartReadinessPreview{}, errors.New("exact original startup readiness disclosure unavailable")
	}
	if len(argv) == 0 {
		if sandbox != "" || path != "" || timeout != 0 {
			return fail()
		}
		return AgentStartReadinessPreview{known: true}, nil
	}
	if !agentStartSandboxName.MatchString(sandbox) || len(path) > 4096 || !filepath.IsAbs(path) || filepath.Clean(path) != path || !utf8.ValidString(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 || timeout <= 0 || timeout > time.Minute || len(argv) > 4096 || strings.TrimSpace(argv[0]) == "" {
		return fail()
	}
	size := len(sandbox) + len(path)
	for _, arg := range argv {
		if len(arg) > 64*1024 || !utf8.ValidString(arg) || strings.IndexFunc(arg, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
			return fail()
		}
		size += 256 + len(arg)
		if size > 1024*1024 {
			return fail()
		}
	}
	args := make([]string, len(argv))
	for i, arg := range argv {
		args[i] = strings.Clone(arg)
	}
	d := &agentStartReadinessData{sandbox: strings.Clone(sandbox), path: strings.Clone(path), argv: args, timeout: timeout, bytes: 1024 + 4*size}
	return AgentStartReadinessPreview{Sandbox: d.sandbox, Path: d.path, Timeout: timeout, known: true, data: d}, nil
}
func (p AgentStartReadinessPreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	if !p.known {
		return false
	}
	if p.data == nil {
		return p.Sandbox == "" && p.Path == "" && p.Timeout == 0 && (binding.Mode == "local" && binding.Sandbox == "" || binding.Mode == "sbx" && agentStartSandboxName.MatchString(binding.Sandbox))
	}
	return binding.Mode == "sbx" && p.Sandbox == binding.Sandbox && p.Path == binding.Path && p.Sandbox == p.data.sandbox && p.Path == p.data.path && p.Timeout == p.data.timeout
}
func (p AgentStartReadinessPreview) Count() int {
	if p.data == nil {
		return 0
	}
	return len(p.data.argv)
}
func (p AgentStartReadinessPreview) Arg(index int) (string, bool) {
	if p.data == nil || index < 0 || index >= len(p.data.argv) {
		return "", false
	}
	return p.data.argv[index], true
}
func (p AgentStartReadinessPreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}
