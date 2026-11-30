package integration

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"radar/internal/protocol"
)

// AgentStartSetupCommand discloses one original effective shell command. The
// native executor runs sh -lc Command in Path, on the host or in the disclosed
// sandbox according to Location. Repository identifies its policy source, not
// attestation of referenced scripts, executables, environment or command effects.
type AgentStartSetupCommand struct{ Repository, Path, Command string }

// AgentStartSetupPreview retains original ordered unscheduled shell commands
// for private trusted approval, never a provider, callback or executor. Public
// JSON still contains only finite counts/location; command/path data stays private.
// Members counts only members with a command. None is known empty, not missing.
// Copies share immutable data; indexed values cannot mutate original evidence.
// Snapshot equality is not content equivalence, consent or execution authority.
type AgentStartSetupPreview struct {
	Members, Commands int
	Location          AgentStartSetupLocation
	data              *agentStartSetupData
}
type agentStartSetupData struct {
	commands       []AgentStartSetupCommand
	location       AgentStartSetupLocation
	members, bytes int
}
type AgentStartSetupLocation string

const (
	AgentStartSetupNone    AgentStartSetupLocation = "none"
	AgentStartSetupHost    AgentStartSetupLocation = "host"
	AgentStartSetupSandbox AgentStartSetupLocation = "sandbox"
)

// NewAgentStartSetupPreview copies bounded original command content/order and
// execution directories without rereading, normalizing or evaluating commands.
// These are private admission limits, not changes to native/persisted semantics.
func NewAgentStartSetupPreview(location AgentStartSetupLocation, commands []AgentStartSetupCommand) (AgentStartSetupPreview, error) {
	fail := func() (AgentStartSetupPreview, error) {
		return AgentStartSetupPreview{}, errors.New("exact original startup setup disclosure unavailable")
	}
	if location == AgentStartSetupNone {
		if len(commands) != 0 {
			return fail()
		}
		return AgentStartSetupPreview{Location: location}, nil
	}
	if (location != AgentStartSetupHost && location != AgentStartSetupSandbox) || len(commands) == 0 || len(commands) > 4096 {
		return fail()
	}
	pathValid := func(path string) bool {
		return len(path) <= 4096 && filepath.IsAbs(path) && filepath.Clean(path) == path && utf8.ValidString(path) && strings.IndexFunc(path, unicode.IsControl) < 0
	}
	seen := map[string]bool{}
	previous, repository := "", ""
	members, size := 0, 0
	for _, c := range commands {
		if !pathValid(c.Repository) || !pathValid(c.Path) || len(c.Command) > 64*1024 || strings.TrimSpace(c.Command) == "" || !utf8.ValidString(c.Command) || strings.IndexFunc(c.Command, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
			return fail()
		}
		if c.Path != previous {
			if seen[c.Path] {
				return fail()
			}
			seen[c.Path] = true
			members++
			previous, repository = c.Path, c.Repository
		} else if c.Repository != repository {
			return fail()
		}
		size += 256 + len(c.Repository) + len(c.Path) + len(c.Command)
		if size > 1024*1024 {
			return fail()
		}
	}
	copied := make([]AgentStartSetupCommand, len(commands))
	for i, c := range commands {
		copied[i] = AgentStartSetupCommand{strings.Clone(c.Repository), strings.Clone(c.Path), strings.Clone(c.Command)}
	}
	return AgentStartSetupPreview{Members: members, Commands: len(copied), Location: location, data: &agentStartSetupData{commands: copied, location: location, members: members, bytes: 1024 + 4*size}}, nil
}
func (p AgentStartSetupPreview) Valid() bool {
	if p.Location == AgentStartSetupNone {
		return p.Members == 0 && p.Commands == 0 && p.data == nil
	}
	return p.data != nil && p.Location == p.data.location && p.Members == p.data.members && p.Commands == len(p.data.commands)
}
func (p AgentStartSetupPreview) ValidFor(binding protocol.AgentWorkspaceBinding) bool {
	if !p.Valid() {
		return false
	}
	switch binding.Mode {
	case "local":
		return binding.Sandbox == "" && (p.Location == AgentStartSetupNone || p.Location == AgentStartSetupHost)
	case "sbx":
		return agentStartSandboxName.MatchString(binding.Sandbox) && (p.Location == AgentStartSetupNone || p.Location == AgentStartSetupSandbox)
	}
	return false
}
func (p AgentStartSetupPreview) RetainedBytes() int {
	if p.data == nil {
		return 0
	}
	return p.data.bytes
}
func (p AgentStartSetupPreview) Command(index int) (AgentStartSetupCommand, bool) {
	if p.data == nil || index < 0 || index >= len(p.data.commands) {
		return AgentStartSetupCommand{}, false
	}
	return p.data.commands[index], true
}
