package state

import (
	"slices"

	"radar/internal/protocol"
)

func isWorkspaceTerminal(task protocol.Task) bool {
	if len(task.SourceRefs) != 1 {
		return false
	}
	ref := task.SourceRefs[0]
	return ref.Source == "tmux" && ref.Kind == "session" && ref.ID != "" && ref.WorkspaceID != "" &&
		ref.Lifecycle == protocol.SourceRefLifecycleResource && authoritativeRef(ref) && !ref.Authored
}

// Process anchors before their own terminals regardless of collector ordering.
func workspaceTerminalsLast(tasks []protocol.Task) []protocol.Task {
	first := slices.IndexFunc(tasks, isWorkspaceTerminal)
	if first < 0 {
		return tasks
	}
	ordered := make([]protocol.Task, 0, len(tasks))
	ordered = append(ordered, tasks[:first]...)
	for _, task := range tasks[first:] {
		if !isWorkspaceTerminal(task) {
			ordered = append(ordered, task)
		}
	}
	for _, task := range tasks[first:] {
		if isWorkspaceTerminal(task) {
			ordered = append(ordered, task)
		}
	}
	return ordered
}

// A confirmed terminal is a resource, not another task to merge. Select the
// exact registered anchor, without merging task lifecycles or assigning notes.
func attachWorkspaceTerminal(ref *protocol.SourceRef, refs []SourceRefRecord, byRef map[string]int, byID, byKey map[string]*TaskRecord, owners map[string][]string) *TaskRecord {
	i, ok := byRef["workspace:"+ref.WorkspaceID]
	if !ok || !refs[i].Active || refs[i].Source != "workspace" || !refs[i].Snapshot.ProvidesWorkspace || refs[i].Snapshot.WorkspaceID != ref.WorkspaceID {
		// No confirmed anchor: retain standalone behavior.
		ref.WorkspaceID = ""
		return nil
	}
	anchor := byID[refs[i].TaskRecordID]
	if anchor == nil {
		ref.WorkspaceID = ""
		return nil
	}
	// Never let this association also bridge inferred task ownership.
	ref.LinkingKeys = nil
	i, ok = byRef[ref.ID]
	if !ok || refs[i].TaskRecordID == anchor.ID {
		return anchor
	}
	old := byID[refs[i].TaskRecordID]
	if !reusableTerminalRecord(old, ref.ID, owners) {
		// Keep independent task-level decisions and note ownership intact.
		ref.WorkspaceID = ""
		return old
	}
	// Keep the old task history; transfer only this live resource.
	old.SourceRefIDs = nil
	if byKey[old.CanonicalKey] == old {
		delete(byKey, old.CanonicalKey)
	}
	old.CanonicalKey = ""
	return anchor
}

func reusableTerminalRecord(record *TaskRecord, refID string, owners map[string][]string) bool {
	return record != nil && len(record.SourceRefIDs) == 1 && record.SourceRefIDs[0] == refID &&
		len(owners[record.ID]) == 0 && record.Ack.Cursor == "" && !record.AgentReviewPending && record.ManualLifecycle == nil
}
