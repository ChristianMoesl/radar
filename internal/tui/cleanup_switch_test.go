package tui

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"radar/internal/protocol"
)

func existingActivationRefs(kind string) []protocol.SourceRef {
	switch kind {
	case "registered":
		return []protocol.SourceRef{{ID: "workspace:other", Source: "workspace", Kind: "workspace", Path: "/work/other", WorkspaceEntry: true, ProvidesWorkspace: true}}
	case "worktree":
		return []protocol.SourceRef{{ID: "git:other", Source: "git", Kind: "worktree", Path: "/work/other/repo", ProvidesWorkspace: true}}
	default:
		return []protocol.SourceRef{{ID: "tmux:session:12:34:$9", Source: "tmux", Kind: "session", Metadata: map[string]string{"switch_target": "$9"}}}
	}
}

func TestCleanupEnterAdmitsExistingTargets(t *testing.T) {
	for _, kind := range []string{"cleanup", "cleanup-check"} {
		for _, target := range []string{"registered", "worktree", "session"} {
			for _, cursor := range []int{0, 1} {
				for _, width := range []int{40, 120} {
					t.Run(fmt.Sprintf("%s/%s/row=%d/width=%d", kind, target, cursor, width), func(t *testing.T) {
						m := operationFixture()
						m.width, m.cursor = width, cursor
						m.tasks[cursor].SourceRefs = existingActivationRefs(target)
						m.startOperation(m.tasks[0], kind, "Cleaning up…", "Cleanup failed", nil)
						cleanup := m.cleanupOperation
						if !m.mainHintAvailable("enter", m.tasks[cursor], true) {
							t.Fatal("existing activation is hidden from the key hints")
						}
						updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
						m = updated.(model)
						if cmd == nil || !reflect.DeepEqual(m.cleanupOperation, cleanup) || m.operation.kind != "session" || m.operation.task.ID != m.tasks[cursor].ID || m.operation.id == cleanup.id || m.cursor != cursor {
							t.Fatal("Enter failed to start independent activation or changed cleanup/selection")
						}
						if strings.Contains(ansi.Strip(m.View()), "Retry Enter when finished") {
							t.Fatal("admitted activation still advertises a blanket cleanup restriction")
						}
						assertNoWideLines(t, m.View(), width)
					})
				}
			}
		}
	}
}

func TestCleanupDoesNotAdmitNewCreationOrOtherMutations(t *testing.T) {
	m := operationFixture()
	m.startOperation(m.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", nil)
	m.cursor = 1 // No existing target: normal Enter would start the draft editor.
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, runeKey('w'), runeKey('x'), runeKey('c'), runeKey('D'), runeKey('d'), runeKey('n'), runeKey('X')} {
		generation := m.operationGeneration
		updated, cmd := m.Update(key)
		m = updated.(model)
		if cmd != nil || m.operationGeneration != generation || m.mode != "" || m.editor.active {
			t.Fatalf("%s admitted another mutation or a creation draft", key.String())
		}
	}
	if m.mainHintAvailable("enter", m.tasks[1], true) || !strings.Contains(m.message, "No existing workspace to open") {
		t.Fatal("creation restriction is silent or the hints disagree")
	}
}

func TestCleanupCompletionDoesNotFinishActivation(t *testing.T) {
	for _, outcome := range []string{"success", "daemon error", "transport error", "initiating task removed"} {
		t.Run(outcome, func(t *testing.T) {
			m := operationFixture()
			m.tasks[1].SourceRefs = existingActivationRefs("registered")
			m.startOperation(m.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", nil)
			cleanupID := m.cleanupOperation.id
			m = updateOperation(m, tea.KeyMsg{Type: tea.KeyDown})
			m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEnter})
			activation := m.operation
			response := protocol.Response{Tasks: m.tasks, ResourceRefreshPending: true}
			action := actionMsg{response: &response}
			switch outcome {
			case "daemon error":
				action.err = errors.New("sandbox removal failed")
			case "transport error":
				action.response = nil
				action.err = errors.New("daemon disconnected")
			case "initiating task removed":
				response.Tasks = m.tasks[1:]
			}
			m = updateOperation(m, operationResultMsg{id: cleanupID, result: taskActionMsg{action: action}})
			if m.cleanupOperation.kind != "" || !reflect.DeepEqual(m.operation, activation) || m.message != "" {
				t.Fatal("cleanup completion finished/replayed/changed activation")
			}
			if action.err != nil && (len(m.taskFailures) != 1 || m.taskFailures[0].operation.task.ID != 1 || m.taskFailures[0].err != action.err) {
				t.Fatal("cleanup failure was not retained on its initiating task")
			}
			updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if cmd != nil || updated.(model).operation.id != activation.id {
				t.Fatal("occupied primary slot accepted another activation")
			}
			m = updateOperation(m, operationResultMsg{id: activation.id, result: taskActionMsg{}})
			if m.hasActiveOperation() || (action.response != nil && !m.resourceRefreshPending) {
				t.Fatal("finishing activation retained a slot or falsely refreshed resource state")
			}
		})
	}
}

func TestCleanupEnterRemainsModal(t *testing.T) {
	for _, mode := range []string{"search", "detail", "cleanup_confirm", "workspace_confirm", "task_delete_confirm", "agent"} {
		t.Run(mode, func(t *testing.T) {
			m := operationFixture()
			m.tasks[1].SourceRefs = existingActivationRefs("registered")
			m.startOperation(m.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", nil)
			m.mode, m.searchQuery = mode, "ABC"
			updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			m = updated.(model)
			if cmd != nil || m.message != "" || m.cleanupOperation.kind != "cleanup" || m.operation.kind != "" {
				t.Fatal("modal Enter submitted activation or accepted a confirmation")
			}
			if mode == "search" && (m.mode != "" || m.searchQuery != "ABC") {
				t.Fatal("Enter no longer applies search independently of cleanup")
			}
		})
	}
	m := sectionFixture()
	m.startOperation(m.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", nil)
	m.selectEntry(visibleEntry{section: "done"})
	m = pressSectionKey(t, m, "enter")
	if !m.sectionExpanded("done") || m.message != "" || m.cleanupOperation.kind != "cleanup" {
		t.Fatal("section-header Enter was mistaken for activation")
	}
}

func TestCleanupAllowsChosenWorktreeButNotAnotherPrimaryOperation(t *testing.T) {
	m := operationFixture()
	m.tasks[1].SourceRefs = append(existingActivationRefs("worktree"), protocol.SourceRef{ID: "git:second", Source: "git", Kind: "worktree", Path: "/work/second", ProvidesWorkspace: true})
	m.startOperation(m.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", nil)
	m.cursor = 1
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != "worktree_session" || len(m.worktrees) != 2 || m.operation.kind != "" {
		t.Fatal("Enter did not preserve the multiple-worktree choice")
	}
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyDown})
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if cmd == nil || m.mode != "" || m.operation.task.ID != 2 || m.operation.kind != "session" || m.cleanupOperation.kind != "cleanup" {
		t.Fatal("chosen worktree did not enter independent protected activation")
	}
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, runeKey('w'), runeKey('x')} {
		updated, cmd = m.Update(key)
		if cmd != nil || updated.(model).operationGeneration != m.operationGeneration {
			t.Fatal("occupied primary slot admitted another operation")
		}
	}
}

func TestCleanupPreviewDuringActivationStillRequiresConfirmation(t *testing.T) {
	m := operationFixture()
	m.tasks[1].SourceRefs = existingActivationRefs("registered")
	m.startOperation(m.tasks[0], "cleanup-check", "Checking…", "Check failed", nil)
	checkID := m.cleanupOperation.id
	m.cursor = 1
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEnter})
	activation := m.operation
	m = updateOperation(m, operationResultMsg{id: checkID, result: cleanupPreviewMsg{preview: cleanupFixture()}})
	if m.mode != "cleanup_confirm" || m.cleanupTask.ID != 1 || !reflect.DeepEqual(m.operation, activation) {
		t.Fatal("late preview lost its identity or replaced activation")
	}
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, runeKey('y')} {
		updated, cmd := m.Update(key)
		if cmd != nil || updated.(model).operationGeneration != m.operationGeneration {
			t.Fatal("pending activation accepted cleanup confirmation")
		}
	}
	m = updateOperation(m, operationResultMsg{id: activation.id, result: taskActionMsg{}})
	m = updateOperation(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != "cleanup_confirm" || m.hasActiveOperation() {
		t.Fatal("Enter fell through the cleanup modal")
	}
	updated, cmd := m.Update(runeKey('y'))
	if cmd == nil || updated.(model).cleanupOperation.task.ID != 1 || updated.(model).mode != "" {
		t.Fatal("explicit confirmation after activation did not retain the checked task")
	}
}
