package integration

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"radar/internal/protocol"
)

func TestAgentStartSetupPreviewRefusesCountsWithoutCommands(t *testing.T) {
	for _, tc := range []struct {
		name    string
		preview AgentStartSetupPreview
		valid   bool
	}{
		{"unknown", AgentStartSetupPreview{}, false},
		{"none", AgentStartSetupPreview{Location: AgentStartSetupNone}, true},
		{"host", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 2, Commands: 3}, false},
		{"sandbox", AgentStartSetupPreview{Location: AgentStartSetupSandbox, Members: 1, Commands: 2}, false},
		{"bound", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 1, Commands: 1024 * 1024}, false},
		{"private", AgentStartSetupPreview{Location: "private-path-or-command", Members: 1, Commands: 1}, false},
		{"negative", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: -1, Commands: 1}, false},
		{"none_count", AgentStartSetupPreview{Location: AgentStartSetupNone, Members: 1, Commands: 1}, false},
		{"empty_host", AgentStartSetupPreview{Location: AgentStartSetupHost}, false},
		{"missing_member", AgentStartSetupPreview{Location: AgentStartSetupSandbox, Commands: 1}, false},
		{"too_few_commands", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 2, Commands: 1}, false},
		{"oversized", AgentStartSetupPreview{Location: AgentStartSetupHost, Members: 1, Commands: 1024*1024 + 1}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.preview.Valid() != tc.valid {
				t.Fatal("invalid finite setup projection", tc.preview)
			}
		})
	}
}

func TestAgentStartSetupCommandsOriginalImmutableAndPrivate(t *testing.T) {
	commands := []AgentStartSetupCommand{{"/private/repository-a", "/private/worktree-a", "printf first\n\tprintf second"}, {"/private/repository-a", "/private/worktree-a", "printf first"}, {"/private/repository-b", "/private/worktree-b", "printf last"}}
	for _, location := range []AgentStartSetupLocation{AgentStartSetupHost, AgentStartSetupSandbox} {
		p, err := NewAgentStartSetupPreview(location, commands)
		if err != nil || !p.Valid() || p.Members != 2 || p.Commands != 3 || p.RetainedBytes() < 1024+4*(3*256) {
			t.Fatal("missing/unbudgeted original command disclosure", err)
		}
		want := commands[0]
		copy := append([]AgentStartSetupCommand(nil), commands...)
		copy[0].Command = "private-mutation"
		q, err := NewAgentStartSetupPreview(location, copy)
		if err != nil {
			t.Fatal(err)
		}
		copy[0] = AgentStartSetupCommand{Repository: "/later", Path: "/later", Command: "later-mutation"}
		if got, _ := q.Command(0); got.Command != "private-mutation" || got.Repository != commands[0].Repository || got.Path != commands[0].Path {
			t.Fatal("retained caller slice")
		}
		var wg sync.WaitGroup
		for n := 0; n < 8; n++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 100; i++ {
					got, ok := p.Command(0)
					if !ok || got != want {
						t.Error("mutable original command/order")
					}
					got.Command = "private-replacement"
				}
			}()
		}
		wg.Wait()
		for _, i := range []int{-1, 3, 999} {
			if c, ok := p.Command(i); ok || c != (AgentStartSetupCommand{}) {
				t.Fatal("unbounded indexed inspection")
			}
		}
		if p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) != (location == AgentStartSetupHost) || p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture"}) != (location == AgentStartSetupSandbox) || p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "unknown"}) {
			t.Fatal("location rebound to different execution environment")
		}
		raw, _ := json.Marshal(p)
		var decoded AgentStartSetupPreview
		if json.Unmarshal(raw, &decoded) != nil || decoded.Valid() {
			t.Fatal("JSON counts reconstituted private setup authority")
		}
		if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "printf") || strings.Contains(string(raw), "data") {
			t.Fatal("private setup serialized", string(raw))
		}
		for _, mutate := range []func(*AgentStartSetupPreview){func(q *AgentStartSetupPreview) { q.Commands++ }, func(q *AgentStartSetupPreview) { q.Members++ }, func(q *AgentStartSetupPreview) { q.Location = AgentStartSetupNone }, func(q *AgentStartSetupPreview) {
			if location == AgentStartSetupHost {
				q.Location = AgentStartSetupSandbox
			} else {
				q.Location = AgentStartSetupHost
			}
		}} {
			q := p
			mutate(&q)
			if q.Valid() {
				t.Fatal("counts/location became command authority")
			}
		}
	}
	none, err := NewAgentStartSetupPreview(AgentStartSetupNone, nil)
	if err != nil || !none.Valid() || none.RetainedBytes() != 0 || none.Commands != 0 {
		t.Fatal("known none confused", err)
	}
	if (AgentStartSetupPreview{}).Valid() {
		t.Fatal("missing evidence became none")
	}
}
func TestAgentStartSetupCommandsRefuseUnsafeIncompleteAndOversizedEvidence(t *testing.T) {
	valid := AgentStartSetupCommand{"/repository", "/worktree", "printf original"}
	for _, kind := range []string{"relative_repository", "relative_directory", "unclean_directory", "control_path", "invalid_utf8_path", "empty_command", "nul_command", "escape_command", "invalid_utf8_command", "large_command", "conflicting_repository", "interleaved_member", "count", "bytes"} {
		t.Run(kind, func(t *testing.T) {
			commands := []AgentStartSetupCommand{valid}
			switch kind {
			case "relative_repository":
				commands[0].Repository = "repository"
			case "relative_directory":
				commands[0].Path = "worktree"
			case "unclean_directory":
				commands[0].Path = "/worktree/../other"
			case "control_path":
				commands[0].Path = "/private\npath"
			case "invalid_utf8_path":
				commands[0].Repository = "/\xff"
			case "empty_command":
				commands[0].Command = " \n\t"
			case "nul_command":
				commands[0].Command = "printf private\x00"
			case "escape_command":
				commands[0].Command = "printf private\x1b"
			case "invalid_utf8_command":
				commands[0].Command = "printf \xff"
			case "large_command":
				commands[0].Command = strings.Repeat("a", 64*1024+1)
			case "conflicting_repository":
				commands = append(commands, valid)
				commands[1].Repository = "/other"
			case "interleaved_member":
				commands = append(commands, AgentStartSetupCommand{"/repository-b", "/worktree-b", "printf b"}, valid)
			case "count":
				commands = make([]AgentStartSetupCommand, 4097)
			case "bytes":
				commands = make([]AgentStartSetupCommand, 32)
				for i := range commands {
					commands[i] = valid
					commands[i].Command = strings.Repeat("a", 64*1024)
				}
			}
			p, err := NewAgentStartSetupPreview(AgentStartSetupHost, commands)
			if err == nil || p.Valid() || p.RetainedBytes() != 0 {
				t.Fatal("invalid setup disclosed authority")
			}
		})
	}
	for _, location := range []AgentStartSetupLocation{"", "private", AgentStartSetupNone} {
		if _, err := NewAgentStartSetupPreview(location, []AgentStartSetupCommand{valid}); err == nil {
			t.Fatal("unknown/none with commands admitted")
		}
	}
	if _, err := NewAgentStartSetupPreview(AgentStartSetupHost, nil); err == nil {
		t.Fatal("host count without original commands admitted")
	}
	valid.Command = strings.Repeat("a", 64*1024)
	if _, err := NewAgentStartSetupPreview(AgentStartSetupHost, []AgentStartSetupCommand{valid}); err != nil {
		t.Fatal("bounded original command refused", err)
	}
}
