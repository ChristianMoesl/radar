package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"radar/internal/integration"
)

func TestSessionHandoffRejectsEarlierPhaseAndKeepsCleanup(t *testing.T) {
	t.Setenv("TMUX", "fixture-client")
	for _, first := range []string{"cleanup", "handoff"} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s-first/fail=%t", first, fail), func(t *testing.T) {
				m := overlappingOperationFixture()
				cleanup, session := m.cleanupOperation, m.operation
				handoff := operationResultMsg{id: session.id, result: sessionHandoffMsg{}}
				assertOperationResultIgnored(t, m, handoff)
				opening := operationResultMsg{id: session.id, result: taskActionMsg{action: actionMsg{session: "fixture-session"}}}
				updated, cmd := m.Update(opening)
				m = updated.(model)
				if cmd == nil || !m.operation.handoff || m.operation.id != session.id || !reflect.DeepEqual(m.cleanupOperation, cleanup) {
					t.Fatal("target publication finished the request before native handoff")
				}
				assertOperationResultIgnored(t, m, opening)
				assertOperationResultIgnored(t, m, operationResultMsg{id: session.id, result: taskActionMsg{action: actionMsg{quit: true}}})
				var problem error
				if fail {
					problem = errors.New("native attach failed")
				}
				handoff.result = sessionHandoffMsg{action: actionMsg{err: problem}}
				cleanupReply := operationResultMsg{id: cleanup.id, result: taskActionMsg{action: actionMsg{err: errors.New("cleanup failed")}}}
				order := []operationResultMsg{cleanupReply, handoff}
				if first == "handoff" {
					order[0], order[1] = order[1], order[0]
				}
				m.cursor = 1
				for i, result := range order {
					m = updateOperation(m, result)
					if i == 0 && m.operationByID(order[1].id) == nil {
						t.Fatal("completion finished the other request")
					}
				}
				if m.hasActiveOperation() || len(m.taskFailures) != 1+boolInt(fail) {
					t.Fatal("handoff completion lost an independent error or request")
				}
				assertOperationResultIgnored(t, m, handoff)
			})
		}
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

type operationForegroundModel struct {
	model
	initial tea.Cmd
}

func (m operationForegroundModel) Init() tea.Cmd { return m.initial }
func (m operationForegroundModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.model.Update(msg)
	m.model = next.(model)
	if result, ok := msg.(operationResultMsg); ok {
		if _, ok := result.result.(sessionHandoffMsg); ok {
			return m, tea.Quit
		}
	}
	return m, cmd
}

func TestForegroundHandoffCallbackRetainsRequestAndReleasesAdmission(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("fail=%t", fail), func(t *testing.T) {
			m := overlappingOperationFixture()
			m.operation.handoff = true
			cleanup, session := m.cleanupOperation, m.operation
			script := "exit 0"
			if fail {
				script = "exit 7"
			}
			process := exec.Command("sh", "-c", script)
			releases := 0
			attachment := integration.SessionAttachment{Command: process, Validate: func() error { return nil }, Release: func() {
				releases++
				if process.ProcessState == nil {
					t.Error("released admission before native foreground exit")
				}
			}}
			initial := attachSession(attachment, func(action actionMsg) tea.Msg {
				return operationResultMsg{id: session.id, result: sessionHandoffMsg{action: action}}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			program := tea.NewProgram(operationForegroundModel{model: m, initial: initial}, tea.WithContext(ctx), tea.WithInput(strings.NewReader("")), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
			final, err := program.Run()
			if err != nil {
				t.Fatal(err)
			}
			m = final.(operationForegroundModel).model
			if releases != 1 || m.operation.kind != "" || !reflect.DeepEqual(m.cleanupOperation, cleanup) || len(m.taskFailures) != boolInt(fail) {
				t.Fatal("foreground callback lost its request, error, lease or cleanup context")
			}
			if fail && m.taskFailures[0].operation.task.ID != session.task.ID {
				t.Fatal("handoff failure attached to selection/cleanup instead of activation")
			}
		})
	}
}
