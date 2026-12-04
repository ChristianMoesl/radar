package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func (f *nativeActivationFixture) selectAgentWorkspace(entry, path string) {
	f.mode, f.activeView = "agent", "agents"
	f.rawTasks = append([]protocol.Task(nil), f.tasks...)
	f.agent = agentState{id: "fixture", status: protocol.AgentStatus{Running: true,
		Workspace: protocol.AgentWorkspaceBinding{ID: f.groups[1].ID, Path: path},
	}}
	if entry == "presented" {
		f.agent.status.Workspace.Path = f.groups[0].Path
		f.agent.status.Snapshot = &protocol.AgentSnapshot{Presentation: protocol.AgentPresentation{Workspaces: []protocol.AgentWorkspace{{Path: path, Label: "Other workspace"}}}}
		// Prove that a presented workspace absent from the cached task snapshot
		// retains its own stable feedback identity, not a global notification.
		f.rawTasks = nil
	}
	for i, choice := range f.agentChoices() {
		if choice.operation == "open" && choice.workspace == path {
			f.agent.cursor = i
			return
		}
	}
	panic("fixture workspace choice missing")
}

func TestAgentNativeActivationExplainsCanonicalAndSharedRuntimeConflicts(t *testing.T) {
	for _, target := range []string{"same-target", "path-alias", "shared-session"} {
		t.Run(target, func(t *testing.T) {
			// Cleanup through a physical alias must also reject the registered
			// path. Unregistered aliases themselves are already refused by open.
			f := newNativeActivationFixture(t, true, target == "path-alias")
			path := f.groups[0].Path
			if target == "shared-session" {
				f.groups[1].SessionName = f.groups[0].SessionName
				if err := workspacegroup.Save(f.root, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: f.groups}); err != nil {
					t.Fatal(err)
				}
				path = f.groups[1].Path
			}
			f.selectAgentWorkspace("associated", path)
			cleanup := f.cleanupOperation
			updated, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEnter})
			f.model = updated.(model)
			if cmd == nil || f.operation.kind != "session" {
				t.Fatal("agent UI guessed a conflict instead of asking canonical admission")
			}
			f.model = updateOperation(f.model, nativeReply(t, f.run(t, cmd)))
			if !reflect.DeepEqual(f.cleanupOperation, cleanup) || f.operation.kind != "" || len(f.taskFailures) != 1 || !strings.Contains(f.taskFailures[0].err.Error(), "in use") {
				t.Fatal("native conflict lost the cleanup request or target-local failure", f.taskFailures)
			}
			// A subsequent inspect poll must not clear the open error.
			status, _ := json.Marshal(f.agent.status)
			f.model = updateOperation(f.model, agentResultMsg{id: "fixture", operation: "inspect", data: status})
			if !strings.Contains(ansi.Strip(f.View()), "in use") || f.err != nil {
				t.Fatal("agent polling erased the native conflict")
			}
			calls, _ := os.ReadFile(filepath.Join(f.bin, "calls"))
			if strings.Contains(string(calls), "switch-client") || strings.Contains(string(calls), "new-session") {
				t.Fatal("conflicting activation reached a native effect", string(calls))
			}
			nativeFixtureFile(t, filepath.Join(f.bin, "resume-cleanup"))
			f.model = updateOperation(f.model, nativeReply(t, f.cleanup))
		})
	}
}
