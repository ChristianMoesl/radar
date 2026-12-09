package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/integration/obsidian"
	"radar/internal/integration/tmux"
	"radar/internal/integration/tmux/sessionlease"
	"radar/internal/integration/workspace"
	"radar/internal/integration/workspace/group"
	"radar/internal/protocol"
	"radar/internal/state"
	"radar/internal/taskservice"
)

// Run the registered workspace launcher, real tmux discovery, author collection,
// SQLite reconciliation and the task snapshot consumed by the dashboard.
func TestWorkspaceTerminalTaskPublicationE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("starts an isolated tmux server")
	}
	tmuxBinary, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux is not installed")
	}
	for _, hasOldRecord := range []bool{false, true} {
		t.Run(fmt.Sprintf("old-terminal-record=%t", hasOldRecord), func(t *testing.T) {
			home, err := os.MkdirTemp("", "radar-terminal-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(home) })
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			bin, root := filepath.Join(home, "bin"), filepath.Join(home, "workspaces")
			config, vault := filepath.Join(home, "config"), filepath.Join(home, "vault")
			for _, dir := range []string{bin, filepath.Join(config, "radar"), filepath.Join(vault, ".obsidian")} {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", config)
			t.Setenv("RADAR_STATE", filepath.Join(home, "state.db"))
			t.Setenv("TMUX", "")
			t.Setenv("TMUX_PANE", "")
			t.Setenv("SHELL", "/bin/sh")
			wrapper := "#!/bin/sh\nexec " + quoteReopenE2E(tmuxBinary) + " -S " + quoteReopenE2E(filepath.Join(home, "tmux.sock")) + " -f /dev/null \"$@\"\n"
			for path, contents := range map[string]string{
				filepath.Join(config, "radar", "config.yaml"): fmt.Sprintf("workspace:\n  root_dir: %q\nsbx:\n  enabled: false\n", root),
				filepath.Join(bin, "tmux"):                    wrapper,
				filepath.Join(bin, "pi"):                      "#!/bin/sh\nexec sleep 60\n",
			} {
				if err := os.WriteFile(path, []byte(contents), 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			runTmux := func(args ...string) string {
				t.Helper()
				output, err := exec.CommandContext(ctx, "tmux", args...).CombinedOutput()
				if err != nil {
					t.Fatalf("tmux %v: %v\n%s", args, err, output)
				}
				return strings.TrimSpace(string(output))
			}
			t.Cleanup(func() { _ = exec.Command(filepath.Join(bin, "tmux"), "kill-server").Run() })
			standaloneID := runTmux("new-session", "-d", "-s", "standalone", "-c", home, "-P", "-F", "#{session_id}", "sleep 60")
			author := obsidian.NewSourceAt(vault)
			original, err := author.Create(ctx, "Original authored task")
			if err != nil {
				t.Fatal(err)
			}
			created, err := workspace.Create(ctx, workspace.ExecRunner{}, workspace.CreateOptions{
				Name: "Conflicted workspace", WorkspaceRoot: root, NoteAuthor: author, TaskLinkingKey: original.SourceRefID,
			})
			if err != nil {
				t.Fatal(err)
			}
			registry, err := workspacegroup.Load(root)
			if err != nil || len(registry.Workspaces) != 1 {
				t.Fatalf("workspace registry: %+v, %v", registry, err)
			}
			group := registry.Workspaces[0]
			if group.NoteKey() == "" || group.NoteKey() == original.SourceRefID {
				t.Fatal("fixture did not produce two distinct authored identities")
			}
			managedID := runTmux("display-message", "-p", "-t", "="+created.SessionName+":", "#{session_id}")
			if !strings.HasPrefix(managedID, "$") {
				t.Fatalf("could not find created session identity: %q", managedID)
			}
			runTmux("set-option", "-p", "-t", managedID+":", "@radar_activity", "busy")
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			store, err := state.NewStore(logger)
			if err != nil {
				t.Fatal(err)
			}
			service := taskservice.New(store, logger, integration.NewRegistry(tmux.NewSource(), workspace.NewSource(author), author))
			findTask := func(tasks []protocol.Task, match func(protocol.SourceRef) bool) protocol.Task {
				t.Helper()
				var found protocol.Task
				for _, task := range tasks {
					for _, ref := range task.SourceRefs {
						if match(ref) {
							if found.ID != 0 {
								t.Fatalf("ref projected more than once, on tasks %d and %d", found.ID, task.ID)
							}
							found = task
						}
					}
				}
				if found.ID == 0 {
					t.Fatalf("ref missing from %d published tasks", len(tasks))
				}
				return found
			}
			refID := func(id string) func(protocol.SourceRef) bool {
				return func(ref protocol.SourceRef) bool { return ref.ID == id }
			}
			terminal := func(id string) func(protocol.SourceRef) bool {
				return func(ref protocol.SourceRef) bool { return ref.Source == "tmux" && ref.Metadata["session_id"] == id }
			}
			var oldID int
			if hasOldRecord {
				// Temporarily present the same runtime without its marker, as
				// earlier versions did. Only the disposable fixture is changed.
				runTmux("set-environment", "-u", "-t", managedID, sessionlease.WorkspaceEnv)
				service.Refresh(ctx, true)
				tasks := store.Tasks()
				oldID = findTask(tasks, terminal(managedID)).ID
				if oldID == findTask(tasks, refID("workspace:"+group.ID)).ID {
					t.Fatal("fixture did not reproduce a terminal-only task")
				}
				runTmux("set-environment", "-t", managedID, sessionlease.WorkspaceEnv, group.ID)
			}
			service.Refresh(ctx, true)
			tasks := store.Tasks()
			workspaceTask := findTask(tasks, refID("workspace:"+group.ID))
			if got := findTask(tasks, terminal(managedID)); got.ID != workspaceTask.ID || got.Activity != protocol.ActivityBusy || tmux.SessionTarget(got) != managedID {
				t.Fatalf("managed session did not enrich its workspace task: workspace=%d, terminal=%+v", workspaceTask.ID, got)
			}
			firstNote := findTask(tasks, refID(original.SourceRefID))
			secondNote := findTask(tasks, refID(group.NoteKey()))
			if firstNote.ID == secondNote.ID || firstNote.ID == workspaceTask.ID || secondNote.ID == workspaceTask.ID {
				t.Fatal("terminal adoption bypassed the authored-note guard")
			}
			standaloneTask := findTask(tasks, terminal(standaloneID))
			if standaloneTask.ID == workspaceTask.ID || len(standaloneTask.SourceRefs) != 1 || len(tasks) != 4 {
				t.Fatalf("standalone or managed tasks were misclassified: %+v", tasks)
			}
			if !hasOldRecord && len(store.Records()) != len(tasks) {
				t.Fatal("an unnecessary terminal task record was allocated")
			}
			if oldID != 0 {
				for _, task := range tasks {
					if task.ID == oldID {
						t.Fatal("obsolete terminal-only task still visible")
					}
				}
				retained := false
				for _, record := range store.Records() {
					retained = retained || record.NumericID == oldID
				}
				if !retained {
					t.Fatal("terminal task history was deleted")
				}
			}
			// Reopen SQLite, collect again, then reuse both the name and directory
			// with an unrelated runtime. Inherited server env is not ownership.
			store, err = state.NewStore(logger)
			if err != nil {
				t.Fatal(err)
			}
			service = taskservice.New(store, logger, integration.NewRegistry(tmux.NewSource(), workspace.NewSource(author), author))
			service.Refresh(ctx, true)
			if findTask(store.Tasks(), terminal(managedID)).ID != workspaceTask.ID || findTask(store.Tasks(), terminal(standaloneID)).ID != standaloneTask.ID {
				t.Fatal("task owners changed after reopening state")
			}
			runTmux("kill-session", "-t", managedID)
			runTmux("set-environment", "-g", sessionlease.WorkspaceEnv, group.ID)
			replacementID := runTmux("new-session", "-d", "-s", created.SessionName, "-c", created.Path, "-P", "-F", "#{session_id}", "sleep 60")
			service.Refresh(ctx, true)
			tasks = store.Tasks()
			if replaced := findTask(tasks, terminal(replacementID)); replaced.ID == workspaceTask.ID || len(replaced.SourceRefs) != 1 || len(tasks) != 5 {
				t.Fatalf("same-name replacement inherited workspace ownership (replacement %s): %+v", replacementID, tasks)
			}
			runTmux("kill-session", "-t", replacementID)
			runTmux("set-environment", "-g", "-u", sessionlease.WorkspaceEnv)
			if _, err := workspace.OpenRegisteredWorkspace(ctx, workspace.ExecRunner{}, created.Path, false); err != nil {
				t.Fatal(err)
			}
			reopenedID := runTmux("display-message", "-p", "-t", "="+created.SessionName+":", "#{session_id}")
			service.Refresh(ctx, true)
			if reopened := findTask(store.Tasks(), terminal(reopenedID)); reopened.ID != workspaceTask.ID || reopenedID == managedID || reopenedID == replacementID || len(store.Tasks()) != 4 {
				t.Fatalf("Radar recovery did not attach the new terminal to the stable workspace task: %d", reopened.ID)
			}
		})
	}
}
