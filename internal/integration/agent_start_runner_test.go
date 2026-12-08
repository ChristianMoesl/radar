package integration

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"radar/internal/protocol"
)

func runnerDeclarationFixture() AgentStartRunnerDeclaration {
	return AgentStartRunnerDeclaration{ID: "worker", Workspace: protocol.AgentWorkspaceBinding{ID: "workspace", Path: "/PRIVATE/workspace", Mode: "local"}, Node: "/PRIVATE/bin/node", HostOverride: "/PRIVATE/runner.js", Entrypoint: "relative/original entry.ts", WorkingDirectory: "/PRIVATE/original host cwd", LogPath: "/PRIVATE/worker/runner.log", DaemonSocket: "/PRIVATE/daemon.sock", RadarBinary: "/PRIVATE/bin/radar"}
}

func TestAgentStartRunnerOriginalDeclarationImmutablePrivateAndBudgeted(t *testing.T) {
	for _, kind := range []string{"override", "supplied", "sandbox", "absolute_entrypoint", "maximum_entrypoint", "maximum_directory", "maximum_log", "existing_log", "binary_override", "maximum_socket", "maximum_binary"} {
		t.Run(kind, func(t *testing.T) {
			d := runnerDeclarationFixture()
			switch kind {
			case "binary_override":
				d.RadarBinaryOverride = true
			case "maximum_socket":
				d.DaemonSocket = "/" + strings.Repeat("a", 4095)
			case "maximum_binary":
				d.RadarBinary = "/" + strings.Repeat("a", 4095)
			case "existing_log":
				d.LogExists = true
			case "supplied":
				d.HostOverride = ""
			case "sandbox":
				d.Workspace.Mode, d.Workspace.Sandbox = "sbx", "original-sandbox"
			case "absolute_entrypoint":
				d.Entrypoint = "/PRIVATE/original.ts"
			case "maximum_entrypoint":
				d.Entrypoint = strings.Repeat("a", 4096)
			case "maximum_log":
				d.LogPath = "/" + strings.Repeat("a", 4096-len("/worker/runner.log")-1) + "/worker/runner.log"
			case "maximum_directory":
				d.WorkingDirectory = "/" + strings.Repeat("a", 4095)
			}
			want := d
			p, err := NewAgentStartRunnerPreview(d)
			if err != nil || !p.ValidFor(d.ID, d.Workspace) || p.RetainedBytes() < 1024+4*(len(d.Node)+len(d.HostOverride)+len(d.Entrypoint)+len(d.WorkingDirectory)+len(d.LogPath)+len(d.DaemonSocket)+len(d.RadarBinary)) {
				t.Fatal("missing/unbudgeted original declaration", err)
			}
			d.Entrypoint, d.Node, d.Workspace.Path, d.WorkingDirectory, d.LogPath = "mutation", "/mutation", "/mutation", "/mutation", "/mutation"
			d.LogExists = !d.LogExists
			d.DaemonSocket, d.RadarBinary, d.RadarBinaryOverride = "/mutation", "/mutation", !d.RadarBinaryOverride
			var wg sync.WaitGroup
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for j := 0; j < 50; j++ {
						got, ok := p.Declaration()
						if !ok || got != want {
							t.Error("original declaration mutated")
						}
						got.Node, got.HostOverride, got.Entrypoint, got.Workspace.Path, got.WorkingDirectory, got.LogPath = "private mutation", "private mutation", "private mutation", "private mutation", "private mutation", "private mutation"
						got.LogExists = !got.LogExists
						got.DaemonSocket, got.RadarBinary, got.RadarBinaryOverride = "/mutation", "/mutation", !got.RadarBinaryOverride
					}
				}()
			}
			wg.Wait()
			other := want.Workspace
			other.Path = "/different"
			if p.ValidFor("other", want.Workspace) || p.ValidFor(want.ID, other) {
				t.Fatal("runner rebound to another exact target")
			}
			for _, v := range []any{p, AgentStartPreview{Runner: p}} {
				raw, err := json.Marshal(v)
				if err != nil || strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "original") || strings.Contains(string(raw), "declaration") {
					t.Fatal("private runner declaration serialized", err)
				}
			}
			raw, _ := json.Marshal(p)
			if string(raw) != "{}" {
				t.Fatal("runner disclosure is not private")
			}
			var decoded AgentStartRunnerPreview
			if json.Unmarshal(raw, &decoded) != nil || decoded.ValidFor(want.ID, want.Workspace) || decoded.RetainedBytes() != 0 {
				t.Fatal("JSON restored private original declaration")
			}
			if got, ok := decoded.Declaration(); ok || got != (AgentStartRunnerDeclaration{}) {
				t.Fatal("unknown declaration became empty policy")
			}
		})
	}
}

func TestAgentStartRunnerRefusesUnsafeMissingAndOversizedDeclaration(t *testing.T) {
	for _, kind := range []string{"agent", "agent_case", "agent_length", "workspace", "workspace_path", "workspace_mode", "sandbox_missing", "local_sandbox", "node_missing", "node_relative", "node_unclean", "host_relative", "host_unclean", "entry_missing", "entry_blank", "entry_control", "entry_utf8", "entry_length", "node_control", "host_length", "directory_missing", "directory_relative", "directory_unclean", "directory_control", "directory_utf8", "directory_length", "log_missing", "log_relative", "log_unclean", "log_control", "log_utf8", "log_length", "log_wrong_agent", "log_wrong_leaf"} {
		t.Run(kind, func(t *testing.T) {
			d := runnerDeclarationFixture()
			switch kind {
			case "agent":
				d.ID = "../worker"
			case "agent_case":
				d.ID = "Worker"
			case "agent_length":
				d.ID = strings.Repeat("a", 65)
			case "workspace":
				d.Workspace.ID = ""
			case "workspace_path":
				d.Workspace.Path = "relative"
			case "workspace_mode":
				d.Workspace.Mode = "unknown"
			case "sandbox_missing":
				d.Workspace.Mode = "sbx"
			case "local_sandbox":
				d.Workspace.Sandbox = "wrong"
			case "node_missing":
				d.Node = ""
			case "node_relative":
				d.Node = "node"
			case "node_unclean":
				d.Node = "/bin/../node"
			case "host_relative":
				d.HostOverride = "runner.js"
			case "host_unclean":
				d.HostOverride = "/runner/../runner.js"
			case "entry_missing":
				d.Entrypoint = ""
			case "entry_blank":
				d.Entrypoint = "  "
			case "entry_control":
				d.Entrypoint = "private\nentry"
			case "entry_utf8":
				d.Entrypoint = "private\xff"
			case "entry_length":
				d.Entrypoint = strings.Repeat("a", 4097)
			case "node_control":
				d.Node = "/private\x1bnode"
			case "host_length":
				d.HostOverride = "/" + strings.Repeat("a", 4096)
			case "log_missing":
				d.LogPath = ""
			case "log_relative":
				d.LogPath = "worker/runner.log"
			case "log_unclean":
				d.LogPath = "/private/../worker/runner.log"
			case "log_control":
				d.LogPath = "/private\n/worker/runner.log"
			case "log_utf8":
				d.LogPath = "/private\xff/worker/runner.log"
			case "log_length":
				d.LogPath = "/" + strings.Repeat("a", 4096) + "/worker/runner.log"
			case "log_wrong_agent":
				d.LogPath = "/private/other/runner.log"
			case "log_wrong_leaf":
				d.LogPath = "/private/worker/config.json"
			case "directory_missing":
				d.WorkingDirectory = ""
			case "directory_relative":
				d.WorkingDirectory = "relative"
			case "directory_unclean":
				d.WorkingDirectory = "/private/../cwd"
			case "directory_control":
				d.WorkingDirectory = "/private\ncwd"
			case "directory_utf8":
				d.WorkingDirectory = "/private\xffcwd"
			case "directory_length":
				d.WorkingDirectory = "/" + strings.Repeat("a", 4096)
			}
			p, err := NewAgentStartRunnerPreview(d)
			if err == nil || strings.Contains(err.Error(), "private") || p.ValidFor(d.ID, d.Workspace) || p.RetainedBytes() != 0 {
				t.Fatal("unsafe declaration retained or disclosed", err)
			}
		})
	}
}

func TestAgentStartRunnerRefusesUnsafeControlPaths(t *testing.T) {
	for _, field := range []string{"socket", "binary"} {
		for _, kind := range []string{"missing", "relative", "unclean", "control", "utf8", "oversized"} {
			t.Run(field+"/"+kind, func(t *testing.T) {
				d := runnerDeclarationFixture()
				value := ""
				switch kind {
				case "relative":
					value = "relative/private"
				case "unclean":
					value = "/PRIVATE/../path"
				case "control":
					value = "/PRIVATE/unsafe\npath"
				case "utf8":
					value = "/PRIVATE/\xffpath"
				case "oversized":
					value = "/" + strings.Repeat("a", 4096)
				}
				if field == "socket" {
					d.DaemonSocket = value
				} else {
					d.RadarBinary = value
				}
				p, err := NewAgentStartRunnerPreview(d)
				if err == nil || strings.Contains(err.Error(), "PRIVATE") || p.ValidFor(d.ID, d.Workspace) || p.RetainedBytes() != 0 {
					t.Fatal("unsafe control path retained or exposed", err)
				}
			})
		}
	}
}
