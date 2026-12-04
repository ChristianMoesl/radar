package state

import (
	"testing"
	"time"

	"radar/internal/linking"
	"radar/internal/protocol"
)

func TestRemovedRegisteredMemberCannotInferRemoteTaskOwnership(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	anchor := protocol.SourceRef{ID: "workspace:one", EntityID: "workspace:one", Source: "workspace", Kind: "workspace",
		Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkspace, Authority: protocol.SourceRefAuthorityNone,
		WorkspaceID: "one", ProvidesWorkspace: true, Path: "/work/one", CanonicalKey: "workspace:/work/one",
		LinkingKeys: []string{"workspace:/work/one", "workspace-group:one", "mark:ABC-1"}}
	// Retain an old observation's branch hint to qualify the historical path,
	// not just freshly collected members with the new source policy.
	member := testGitWorktreeRef("git:worktree:/work/one/member", "/work/one/member", "acme/app", "feature/no-ticket")
	member.WorkspaceID, member.ProvidesWorkspace = "one", false
	member.LinkingKeys = linking.Keys(append(member.LinkingKeys, "workspace-group:one")...)
	state := reconcileState(persistedState{Version: stateVersion}, []protocol.Task{
		makeTask("in_progress", "owner", testJiraIssueRef("jira:issue:ABC-1", "Owner")),
		makeTask("in_progress", "workspace", anchor), makeTask("in_progress", "member", member),
	}, now)
	state = reconcileStateForSources(state, nil, now.Add(time.Hour), map[string]bool{"git": true})
	pr := testGitHubPRRef("github:pr:acme/app:7", "acme/app", "feature/no-ticket")
	pr.LinkingKeys = append(pr.LinkingKeys, "mark:ABC-2")
	state = reconcileStateForSources(state, []protocol.Task{
		makeTask("in_progress", "owner", testJiraIssueRef("jira:issue:ABC-1", "Owner")),
		makeTask("in_progress", "other issue", testJiraIssueRef("jira:issue:ABC-2", "Other")),
		makeTask("in_progress", "PR", pr),
	}, now.Add(2*time.Hour), map[string]bool{"jira": true, "github": true})
	tasks := projectTasks(state)
	if len(tasks) != 2 {
		t.Fatalf("historical member merged separate issue ownership: %+v", tasks)
	}
	for _, task := range tasks {
		hasPR, hasWorkspace := false, false
		for _, ref := range task.SourceRefs {
			hasPR = hasPR || ref.ID == pr.ID
			hasWorkspace = hasWorkspace || ref.ID == anchor.ID
		}
		if hasPR && hasWorkspace {
			t.Fatalf("historical member assigned other issue to workspace: %+v", task)
		}
	}
}
