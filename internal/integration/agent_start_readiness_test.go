package integration

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"radar/internal/protocol"
)

func TestAgentStartReadinessOriginalArgvBindingAndPrivacy(t *testing.T) {
	b := protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture-sandbox", Path: "/private/workspace"}
	args := []string{"private-executable", "", " spaced argument ", "line\nnext\tvalue", "repeat", "repeat", "--flag", "$(not evaluated)"}
	p, err := NewAgentStartReadinessPreview(b.Sandbox, b.Path, args, time.Minute)
	if err != nil || !p.ValidFor(b) || p.Count() != len(args) || p.Timeout != time.Minute || p.RetainedBytes() < 4*len(strings.Join(args, "")) {
		t.Fatal("missing original bounded readiness", err)
	}
	for i, want := range args {
		if got, ok := p.Arg(i); !ok || got != want {
			t.Fatal("argv normalized, split, deduplicated or evaluated")
		}
	}
	args[0] = "private replacement"
	if got, _ := p.Arg(0); got != "private-executable" {
		t.Fatal("caller changed original argv")
	}
	for _, index := range []int{-1, p.Count(), p.Count() + 1} {
		if got, ok := p.Arg(index); ok || got != "" {
			t.Fatal("unsafe indexed inspection")
		}
	}
	for _, kind := range []string{"target", "path", "timeout", "local", "binding_path", "binding_target"} {
		copy, binding := p, b
		switch kind {
		case "target":
			copy.Sandbox = "other"
		case "path":
			copy.Path = "/other"
		case "timeout":
			copy.Timeout--
		case "local":
			binding.Mode, binding.Sandbox = "local", ""
		case "binding_path":
			binding.Path = "/other"
		case "binding_target":
			binding.Sandbox = "other"
		}
		if copy.ValidFor(binding) || !p.ValidFor(b) {
			t.Fatal("mutable or mismatched readiness accepted", kind)
		}
	}
	raw, err := json.Marshal(p)
	if err != nil || string(raw) != "{}" {
		t.Fatal("private readiness exposed in JSON", string(raw), err)
	}
}

func TestAgentStartReadinessKnownNoneAndUnsafeEvidence(t *testing.T) {
	none, err := NewAgentStartReadinessPreview("", "", nil, 0)
	local := protocol.AgentWorkspaceBinding{Mode: "local", Path: "/workspace"}
	sbx := protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture", Path: "/workspace"}
	if err != nil || !none.ValidFor(local) || !none.ValidFor(sbx) || none.Count() != 0 || none.RetainedBytes() != 0 || (AgentStartReadinessPreview{}).ValidFor(local) || none.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local", Sandbox: "unexpected"}) || none.ValidFor(protocol.AgentWorkspaceBinding{Mode: "unknown"}) {
		t.Fatal("missing and known empty readiness confused")
	}
	for _, kind := range []string{"empty_executable", "blank_executable", "nul", "control", "invalid_utf8", "large_arg", "many_args", "large_total", "relative", "unclean", "path_control", "path_utf8", "large_path", "unsafe_target", "zero_timeout", "negative_timeout", "large_timeout", "empty_with_target", "empty_with_path", "empty_with_timeout"} {
		t.Run(kind, func(t *testing.T) {
			name, path, argv, timeout := "fixture", "/private/workspace", []string{"ready", ""}, time.Minute
			switch kind {
			case "empty_executable":
				argv[0] = ""
			case "blank_executable":
				argv[0] = " \t"
			case "nul":
				argv[1] = "private\x00value"
			case "control":
				argv[1] = "private\rvalue"
			case "invalid_utf8":
				argv[1] = string([]byte{0xff})
			case "large_arg":
				argv[1] = strings.Repeat("x", 64*1024+1)
			case "many_args":
				argv = make([]string, 4097)
				argv[0] = "ready"
			case "large_total":
				for i := 0; i < 20; i++ {
					argv = append(argv, strings.Repeat("x", 64*1024))
				}
			case "relative":
				path = "private/workspace"
			case "unclean":
				path = "/private/../workspace"
			case "path_control":
				path = "/private\nworkspace"
			case "path_utf8":
				path = "/" + string([]byte{0xff})
			case "large_path":
				path = "/" + strings.Repeat("x", 4096)
			case "unsafe_target":
				name = "--private"
			case "zero_timeout":
				timeout = 0
			case "negative_timeout":
				timeout = -1
			case "large_timeout":
				timeout = time.Minute + 1
			case "empty_with_target":
				argv, path, timeout = nil, "", 0
			case "empty_with_path":
				argv, name, timeout = nil, "", 0
			case "empty_with_timeout":
				argv, name, path = nil, "", ""
			}
			p, err := NewAgentStartReadinessPreview(name, path, argv, timeout)
			if err == nil || p.ValidFor(sbx) || strings.Contains(err.Error(), "private") {
				t.Fatal("unsafe evidence accepted or leaked")
			}
		})
	}
}
