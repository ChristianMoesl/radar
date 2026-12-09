package workspacegc

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/protocol"
	"radar/internal/state"
)

func TestRegisteredGCRejectsConflictingTaskLinks(t *testing.T) {
	now := time.Date(2026, 4, 14, 10, 0, 0, 0, time.UTC)
	root := t.TempDir()
	path := filepath.Join(root, "workspace")
	own := state.SourceRefRecord{TaskRecordID: "completed", Active: true, Snapshot: workspaceAnchorRef(path, "id")}
	neighbor := state.TaskRecord{ID: "other", NumericID: 2, State: "active"}
	for _, age := range []time.Duration{48 * time.Hour, 8 * 24 * time.Hour} {
		completed := state.TaskRecord{ID: own.TaskRecordID, NumericID: 1, State: "done", DoneAt: now.Add(-age).Format(time.RFC3339)}
		for _, tc := range []struct {
			name, task, path, metadataPath, workspace string
			active, conflict                          bool
		}{
			{"registered ID", neighbor.ID, "", "", "id", true, true},
			{"retained member path", neighbor.ID, filepath.Join(path, "member"), "", "", false, true},
			{"metadata path", neighbor.ID, "", path, "", true, true},
			{"unrelated sibling", neighbor.ID, path + "-sibling", "", "other", true, false},
			{"same task", completed.ID, path, path, "id", true, false},
		} {
			t.Run(age.String()+"/"+tc.name, func(t *testing.T) {
				other := state.SourceRefRecord{TaskRecordID: tc.task, Active: tc.active, Snapshot: protocol.SourceRef{ID: "related", WorkspaceID: tc.workspace, Path: tc.path, Metadata: map[string]string{"workspace_path": tc.metadataPath}}}
				plan, err := InspectPlan([]state.TaskRecord{completed, neighbor}, []state.SourceRefRecord{own, other}, now, Options{WorkspaceRoot: root})
				if err != nil {
					t.Fatal(err)
				}
				if tc.conflict {
					if len(plan.Candidates) != 0 || len(plan.Skipped) != 1 || plan.Skipped[0].Decision != "workspace_task_ownership_ambiguous" {
						t.Fatalf("conflicting workspace admitted: %+v", plan)
					}
				} else if len(plan.Candidates) != 1 || len(plan.Skipped) != 0 {
					t.Fatalf("unambiguous workspace denied: %+v", plan)
				}
			})
		}
	}
}

func TestRegisteredExpiryRevalidatesOtherTaskLinksBeforeDispatch(t *testing.T) {
	store, root, done, tasks := expiryFixture(t)
	now := done.Add(ExpiryRetention)
	options := Options{WorkspaceRoot: root}
	plan, err := BuildPlan(store, now, options)
	if err != nil || len(plan.Candidates) != 1 {
		t.Fatalf("fixture plan: %+v %v", plan, err)
	}
	candidate := plan.Candidates[0]
	var calls []cleanupCall
	service := cleanup.New([]integration.CleanupProvider{gcProvider{name: "workspace", calls: &calls}})
	expiry, err := PrepareExpiry(context.Background(), store, service, candidate, now, options)
	if err != nil {
		t.Fatal(err)
	}
	other := protocol.SourceRef{ID: "new-task", Source: "obsidian", Kind: "task", CanonicalKey: "new-task", Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkItem, Authority: protocol.SourceRefAuthorityPrimary,
		Metadata: map[string]string{"workspace_path": candidate.Path}}
	store.SetTasks(append(tasks, makeTask("in_progress", "active", other)))
	_, _, err = expiry.Execute(context.Background(), store, service)
	if err == nil || len(calls) != 0 {
		t.Fatalf("changed workspace scope executed: err=%v cleanup=%v", err, calls)
	}
}
