package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"radar/internal/protocol"
)

func agentOperationFixture() model {
	m := operationFixture()
	m.rawTasks = append([]protocol.Task(nil), m.tasks...)
	m.rawTasks[1].SourceRefs = []protocol.SourceRef{{ID: "workspace:other", Source: "workspace", Kind: "workspace", WorkspaceID: "other", Path: "/work/other"}}
	m.agent = agentState{id: "fixture", status: protocol.AgentStatus{
		Workspace: protocol.AgentWorkspaceBinding{ID: "other", Path: "/work/other"}, Running: true,
		Snapshot: &protocol.AgentSnapshot{Presentation: protocol.AgentPresentation{
			Actions: []protocol.AgentAction{{ID: "respond", Label: "Respond"}}, Message: true,
			Conversations: []protocol.AgentConversation{{ID: 7, Label: "Review"}},
			Workspaces:    []protocol.AgentWorkspace{{Path: "/work/presented", Label: "Presented"}},
		}}, Schedules: []protocol.AgentScheduleStatus{{}},
	}}
	m.agents.rows = []protocol.SourceRef{{ID: "agent:fixture", Source: "agent", Kind: "agent", AgentID: "fixture", Title: "Fixture"}}
	m.agents.selected = "fixture"
	m.mode, m.activeView = "agent", "agents"
	m.startOperation(m.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", nil)
	return m
}

func TestAgentChoicesDuringCleanupOnlyAdmitExistingActivationAndReads(t *testing.T) {
	for _, occupied := range []bool{false, true} {
		m := agentOperationFixture()
		if occupied {
			m.startOperation(m.tasks[1], "session", "Opening…", "Open failed", nil)
		}
		for i, choice := range m.agentChoices() {
			t.Run(fmt.Sprintf("occupied=%t/%s/%d", occupied, choice.operation, i), func(t *testing.T) {
				m.agent.cursor = i
				want := choice.operation == "inspect_workspace" || choice.operation == "conversation" || choice.operation == "logs" || choice.operation == "schedules" || (choice.operation == "open" && !occupied)
				if m.operationKeyAllowed("enter") != want {
					t.Fatalf("%s admission disagrees with read/activation policy", choice.operation)
				}
				before := m
				updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				got := updated.(model)
				if !want {
					if cmd != nil || !reflect.DeepEqual(got, before) {
						t.Fatal("serialized agent action changed state or launched a command")
					}
					if strings.Contains(ansi.Strip(got.View()), "enter select") {
						t.Fatal("help advertises a blocked selection")
					}
					return
				}
				if got.cleanupOperation.id != before.cleanupOperation.id {
					t.Fatal("agent read or activation replaced cleanup")
				}
				switch choice.operation {
				case "open":
					if cmd == nil || got.operation.kind != "session" || len(got.operation.task.SourceRefs) == 0 {
						t.Fatal("activation lost its initiating workspace identity")
					}
				case "inspect_workspace":
					if cmd != nil || got.mode != "detail" || got.detailReturn != "agent" || got.detail.task.ID != 2 {
						t.Fatal("workspace inspection did not remain read-only")
					}
				case "schedules":
					if cmd != nil || !strings.Contains(got.agent.detail, "Calendar schedules") {
						t.Fatal("schedule inspection failed")
					}
				default:
					if cmd == nil || !got.agent.busy {
						t.Fatal("read-only agent call was not admitted")
					}
				}
			})
		}
	}
	m := agentOperationFixture()
	m.agent.status.Running = false
	for i, choice := range m.agentChoices() {
		if choice.operation == "start" {
			m.agent.cursor = i
			if m.operationKeyAllowed("enter") {
				t.Fatal("start agent admitted during cleanup")
			}
		}
	}
	for _, state := range []string{"input", "busy", "detail", "unavailable"} {
		m = agentOperationFixture()
		m.agent.input, m.agent.busy, m.agent.unavailable = state == "input", state == "busy", state == "unavailable"
		if state == "detail" {
			m.agent.detail = "Read-only summary"
		}
		before := m
		updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if cmd != nil || !reflect.DeepEqual(updated.(model), before) {
			t.Fatalf("Enter escaped %s into activation/interaction", state)
		}
	}
}

func TestAgentsNavigationRemainsAvailableWithBothOperationSlotsOccupied(t *testing.T) {
	m := agentOperationFixture()
	m.mode, m.activeView = "", ""
	m.startOperation(m.tasks[1], "session", "Opening…", "Open failed", nil)
	cleanup, session := m.cleanupOperation, m.operation
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.activeView != "agents" || strings.Contains(ansi.Strip(m.agentOverviewHelp(120)), "new task") {
		t.Fatal("cannot navigate to Agents, or help advertises serialized creation")
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || m.mode != "agent" || m.agent.id != "fixture" {
		t.Fatal("Agents Enter did not open read-only inspection")
	}
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEsc})
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.activeView != "" || !reflect.DeepEqual(m.cleanupOperation, cleanup) || !reflect.DeepEqual(m.operation, session) {
		t.Fatal("view navigation replaced/finished a request")
	}
}

func TestAgentWorkspaceFeedbackSurvivesPollingNavigationAndReversedResults(t *testing.T) {
	for _, presented := range []bool{false, true} {
		for _, first := range []string{"cleanup", "session"} {
			t.Run(fmt.Sprintf("presented=%t/%s-first", presented, first), func(t *testing.T) {
				m := agentOperationFixture()
				path := "/work/other"
				if presented {
					path = "/work/presented"
				}
				for i, choice := range m.agentChoices() {
					if choice.operation == "open" && choice.workspace == path {
						m.agent.cursor = i
					}
				}
				m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEnter})
				order := []taskOperation{m.cleanupOperation, m.operation}
				if first == "session" {
					order[0], order[1] = order[1], order[0]
				}
				for i, op := range order {
					m = updateOperation(m, operationResultMsg{id: op.id, result: taskActionMsg{action: actionMsg{err: errors.New(op.kind + " native conflict")}}})
					status, _ := json.Marshal(m.agent.status)
					m = updateOperation(m, agentResultMsg{id: "fixture", operation: "inspect", data: status})
					if !strings.Contains(ansi.Strip(m.View()), op.kind+" native conflict") {
						t.Fatal("polling hid a completed request's error")
					}
					if i == 0 && m.operationByID(order[1].id) == nil {
						t.Fatal("first completion stopped the other request")
					}
				}
				if m.err != nil || len(m.taskFailures) != 2 {
					t.Fatal("workspace error was stored as a polling-cleared notification")
				}
				m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEsc})
				view := ansi.Strip(m.View())
				for _, want := range []string{"cleanup native conflict", "session native conflict", m.agentWorkspaceTask(path).Title} {
					if want == "" || !strings.Contains(view, ansi.Strip(want)) {
						t.Fatalf("Agents overview lost initiating workspace feedback %q", want)
					}
				}
				// A successful retry clears only this workspace/session's failure.
				m.startOperation(m.agentWorkspaceTask(path), "session", "Retrying…", "Workspace open failed", nil)
				m = updateOperation(m, operationResultMsg{id: m.operation.id, result: taskActionMsg{}})
				if len(m.taskFailures) != 1 || m.taskFailures[0].operation.kind != "cleanup" {
					t.Fatal("workspace retry erased unrelated cleanup failure")
				}
			})
		}
	}
}

func TestAgentWorkspaceRetryKeepsIdentityWhenWorkspaceBecomesCollected(t *testing.T) {
	m := agentOperationFixture()
	path := "/work/presented"
	m.startOperation(m.agentWorkspaceTask(path), "session", "Opening…", "Workspace open failed", nil)
	m = updateOperation(m, operationResultMsg{id: m.operation.id, result: taskActionMsg{action: actionMsg{err: errors.New("runtime unavailable")}}})
	// The next authoritative snapshot supplies a real task and registration.
	m.rawTasks = append(m.rawTasks, protocol.Task{ID: 8, Title: "Newly collected workspace", SourceRefs: []protocol.SourceRef{{ID: "workspace:presented", Source: "workspace", Kind: "workspace", WorkspaceID: "presented", Path: path}}})
	before, _ := json.Marshal(m.rawTasks)
	task := m.agentWorkspaceTask(path)
	if task.ID != 8 || !sameTask(task, m.taskFailures[0].operation.task) {
		t.Fatal("collection lost the earlier path-scoped request identity")
	}
	m.startOperation(task, "session", "Retrying…", "Workspace open failed", nil)
	m = updateOperation(m, operationResultMsg{id: m.operation.id, result: taskActionMsg{}})
	after, _ := json.Marshal(m.rawTasks)
	if len(m.taskFailures) != 0 || string(before) != string(after) {
		t.Fatal("retry retained a resolved failure or mutated collected source facts")
	}
}
