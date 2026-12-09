package state

import (
	"testing"
	"time"

	"radar/internal/protocol"
)

func TestWorkspaceTerminalKeepsIndependentTaskState(t *testing.T) {
	const pathKey = "workspace:/work/example"
	workspace := protocol.SourceRef{ID: "workspace:example", Source: "workspace", Kind: "workspace", WorkspaceID: "example", ProvidesWorkspace: true, CanonicalKey: pathKey, LinkingKeys: []string{pathKey, "shared"}, Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkspace}
	terminal := protocol.SourceRef{ID: "tmux:session:10:20:$0", Source: "tmux", Kind: "session", LinkingKeys: []string{pathKey}, Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleResource}
	noteA, noteB := authoredLinkRef("one", "shared"), authoredLinkRef("two", "shared")
	now := time.Now()
	for _, tc := range []struct {
		name   string
		change func(*TaskRecord)
	}{
		{"acknowledgement", func(record *TaskRecord) { record.Ack.Cursor = now.Format(time.RFC3339) }},
		{"manual lifecycle", func(record *TaskRecord) { record.ManualLifecycle = &manualLifecycle{DoneAt: now.Format(time.RFC3339)} }},
		{"pending review", func(record *TaskRecord) { record.AgentReviewPending = true }},
		{"authored history", func(record *TaskRecord) {
			record.Snapshot.SourceRefs = append(record.Snapshot.SourceRefs, authoredLinkRef("previous"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tasks := []protocol.Task{makeTask("in_progress", "Terminal", terminal), makeTask("in_progress", "Workspace", workspace), makeTask("done", "First", noteA), makeTask("done", "Second", noteB)}
			before := reconcileState(persistedState{}, tasks, now)
			owner := ""
			for _, ref := range before.SourceRefs {
				if ref.ID == terminal.ID {
					owner = ref.TaskRecordID
				}
			}
			if owner == "" || len(before.Records) != 4 {
				t.Fatal("expected separate terminal and workspace before attribution")
			}
			for i := range before.Records {
				if before.Records[i].ID == owner {
					tc.change(&before.Records[i])
				}
			}
			managedTerminal := terminal
			managedTerminal.WorkspaceID = "example"
			tasks[0] = makeTask("in_progress", "Terminal", managedTerminal)
			after := before
			for refresh := 1; refresh <= 2; refresh++ {
				after = reconcileState(after, tasks, now.Add(time.Duration(refresh)*time.Second))
				found := false
				for _, ref := range after.SourceRefs {
					if ref.ID == terminal.ID {
						found = true
						if ref.TaskRecordID != owner || ref.Snapshot.WorkspaceID != "" || !ref.Active {
							t.Fatalf("moved terminal with %s: %+v", tc.name, ref)
						}
					}
				}
				if !found {
					t.Fatal("terminal reference disappeared")
				}
			}
		})
	}
}
