package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/integration/tmux"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// Exercise dashboard Enter -> production manager/native admission while an
// actual cleanup.Service -> tmux provider is paused in kill-session. Only the
// native transport is offline. Registry, files, notes and leases are real.
// Whole four-provider/SBX recovery coverage lives in workspace/bundle_overlap.
type nativeActivationFixture struct {
	model
	bin, root string
	groups    []workspacegroup.Workspace
	cleanup   <-chan tea.Msg
}

func nativeFixtureFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
}

func nativeCommandResult(cmd tea.Cmd) tea.Msg {
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, next := range batch {
			if result := nativeCommandResult(next); result != nil {
				return result
			}
		}
		return nil
	}
	if _, ok := msg.(operationTickMsg); ok {
		return nil
	}
	return msg
}

func (f *nativeActivationFixture) run(t *testing.T, cmd tea.Cmd) <-chan tea.Msg {
	t.Helper()
	finished, done := make(chan tea.Msg, 1), make(chan struct{})
	go func() {
		defer close(done)
		finished <- nativeCommandResult(cmd)
	}()
	t.Cleanup(func() {
		nativeFixtureFile(t, filepath.Join(f.bin, "resume-cleanup"))
		nativeFixtureFile(t, filepath.Join(f.bin, "resume-activation"))
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("native fixture command did not stop")
		}
	})
	return finished
}

func (f *nativeActivationFixture) awaitBoundary(t *testing.T, name string, finished <-chan tea.Msg) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(f.bin, name)); err == nil {
			return
		}
		select {
		case result := <-finished:
			t.Fatalf("native boundary %s not reached: %v", name, result.(operationResultMsg).result.(taskActionMsg).action.err)
		case <-deadline:
			t.Fatalf("native boundary %s not reached", name)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func nativeReply(t *testing.T, finished <-chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case result := <-finished:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("native frontend operation waited for unrelated cleanup")
		return nil
	}
}

func newNativeActivationFixture(t *testing.T, live bool, cleanupAlias ...bool) *nativeActivationFixture {
	t.Helper()
	home := t.TempDir()
	f := &nativeActivationFixture{model: operationFixture(), bin: filepath.Join(home, "bin"), root: filepath.Join(home, "workspaces")}
	for _, dir := range []string{f.bin, filepath.Join(home, "config", "radar"), filepath.Join(home, "notes")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for key, value := range map[string]string{"HOME": home, "XDG_CONFIG_HOME": filepath.Join(home, "config"), "RADAR_STATE": filepath.Join(home, "state.db"), "RADAR_AGENT_ROOT": filepath.Join(home, "agents"), "RADAR_SOCKET": filepath.Join(home, "run", "s"), "TMUX": "fixture-client", "PATH": f.bin + string(os.PathListSeparator) + os.Getenv("PATH")} {
		t.Setenv(key, value)
	}
	cfg := fmt.Sprintf("workspace: {root_dir: %q}\nsbx: {enabled: false}\n", f.root)
	if err := os.WriteFile(filepath.Join(home, "config", "radar", "config.yaml"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"cleanup", "other"} {
		path, note := filepath.Join(f.root, name), filepath.Join(home, "notes", name+".md")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(note, []byte("# "+name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(note, filepath.Join(path, "notes.md")); err != nil {
			t.Fatal(err)
		}
		group := workspacegroup.Workspace{ID: workspacegroup.ID(path), Name: name, Path: path, SessionName: name + "-session", NotePath: note, Members: []workspacegroup.Member{}}
		f.groups = append(f.groups, group)
		f.tasks[i].SourceRefs = []protocol.SourceRef{{ID: "workspace:" + group.ID, Source: "workspace", Kind: "workspace", Path: path, WorkspaceID: group.ID, WorkspaceEntry: true, ProvidesWorkspace: true}}
	}
	if err := workspacegroup.Save(f.root, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: append([]workspacegroup.Workspace(nil), f.groups...)}); err != nil {
		t.Fatal(err)
	}
	if live {
		nativeFixtureFile(t, filepath.Join(f.bin, "live"))
	}
	script := fmt.Sprintf(`#!/bin/sh
set -eu
fixture=%q
printf '%%s\n' "$*" >> "$fixture/calls"
case "$1" in
has-session)
 case "$3" in
 =cleanup-session) [ ! -e "$fixture/removed" ];;
 =other-session) [ -e "$fixture/live" ] || [ -e "$fixture/created" ];;
 *) exit 99;;
 esac;;
display-message)
 case "$4" in
 '=cleanup-session:'|'cleanup-session:'|'$7:') name=cleanup-session; id='$7'; [ ! -e "$fixture/removed" ] || id=;;
 '=other-session:'|'$9:') name=other-session; id='$9'; if [ ! -e "$fixture/live" ] && [ ! -e "$fixture/created" ]; then id=; fi;;
 *) exit 99;;
 esac
 case "$5" in
 '#{session_name}') printf '%%s\n' "$name";;
 '#{pid}:#{session_created}:#{session_id}') if [ -n "$id" ]; then printf '12:34:%%s\n' "$id"; else printf '12::\n'; fi;;
 *) exit 99;;
 esac;;
kill-session)
 [ "$3" = '$7' ] || exit 99
 touch "$fixture/cleanup-entered"
 while [ ! -e "$fixture/resume-cleanup" ]; do sleep 0.01; done
 [ ! -e "$fixture/fail-cleanup" ] || exit 23
 touch "$fixture/removed";;
new-session)
 touch "$fixture/created"
 printf '%%s\n' '12:34:$9 @1 %%1';;
new-window|split-window) printf '%%s\n' '@1 %%1';;
list-panes|select-window|select-pane|select-layout|set-option|wait-for) :;;
switch-client)
 [ "$3" = '$9' ] || exit 99
 touch "$fixture/activation-entered"
 while [ ! -e "$fixture/resume-activation" ]; do sleep 0.01; done
 [ ! -e "$fixture/fail-activation" ] || exit 24;;
*) exit 99;;
esac
`, f.bin)
	for name, body := range map[string]string{"tmux": script, "pi": "#!/bin/sh\nexit 99\n", "nvim": "#!/bin/sh\nexit 99\n"} {
		if err := os.WriteFile(filepath.Join(f.bin, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	owner := f.groups[0]
	cleanupPath := owner.Path
	if len(cleanupAlias) > 0 && cleanupAlias[0] {
		cleanupPath = filepath.Join(home, "cleanup-alias")
		if err := os.Symlink(owner.Path, cleanupPath); err != nil {
			t.Fatal(err)
		}
	}
	preview := protocol.CleanupPreview{TaskID: f.tasks[0].ID, Targets: []protocol.CleanupTarget{{Source: "tmux", Kind: "session", SourceRefID: "tmux:session:12:34:$7", ResourceID: "$7", Title: owner.SessionName, Path: cleanupPath, WorkspaceID: owner.ID}}}
	initial := f.startOperation(f.tasks[0], "cleanup", "Cleaning up…", "Cleanup failed", taskAction(func() tea.Msg {
		_, err := cleanup.New([]integration.CleanupProvider{tmux.Source{}}).Execute(context.Background(), preview, cleanup.ExecuteOptions{Mode: integration.CleanupConfirmed})
		return actionMsg{err: err, response: &protocol.Response{ResourceRefreshPending: true}}
	}))
	f.cleanup = f.run(t, initial)
	f.awaitBoundary(t, "cleanup-entered", f.cleanup)
	return f
}

func TestDashboardNativeActivationOverlapsCleanupInEitherDeliveryOrder(t *testing.T) {
	for _, scenario := range []struct {
		entry string
		live  bool
	}{
		{"dashboard", false}, {"dashboard", true},
		{"associated", false}, {"associated", true},
		{"presented", false}, {"presented", true},
	} {
		live := scenario.live
		for _, first := range []string{"cleanup", "session"} {
			for _, fail := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/live=%t/%s-first/fail=%t", scenario.entry, live, first, fail), func(t *testing.T) {
					f := newNativeActivationFixture(t, live)
					if fail {
						nativeFixtureFile(t, filepath.Join(f.bin, "fail-cleanup"))
						nativeFixtureFile(t, filepath.Join(f.bin, "fail-activation"))
					}
					f.cursor = 1
					if scenario.entry != "dashboard" {
						f.selectAgentWorkspace(scenario.entry, f.groups[1].Path)
					}
					cleanupID := f.cleanupOperation.id
					updated, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEnter})
					f.model = updated.(model)
					if cmd == nil || f.operation.kind != "session" || f.cleanupOperation.id != cleanupID {
						t.Fatal("dashboard Enter did not admit activation independently")
					}
					activation := f.run(t, cmd)
					f.awaitBoundary(t, "activation-entered", activation)
					if !live && first == "cleanup" {
						// Recovery still owns the reviewed note transaction through
						// its native switch. Do not demand cleanup's metadata recheck
						// bypass it: finish native recovery, park delivery, then deliver
						// cleanup first. Both UI requests must remain independent.
						nativeFixtureFile(t, filepath.Join(f.bin, "resume-activation"))
						delayed := make(chan tea.Msg, 1)
						delayed <- nativeReply(t, activation)
						activation = delayed
					}
					order := []string{first, "session"}
					if first == "session" {
						order[1] = "cleanup"
					}
					for i, kind := range order {
						remaining := f.operation
						finished := f.cleanup
						if kind == "session" {
							remaining, finished = f.cleanupOperation, activation
						}
						boundary := "activation"
						if kind == "cleanup" {
							boundary = "cleanup"
						}
						nativeFixtureFile(t, filepath.Join(f.bin, "resume-"+boundary))
						f.model = updateOperation(f.model, nativeReply(t, finished))
						if i == 0 {
							if got := f.operationByID(remaining.id); got == nil || !reflect.DeepEqual(*got, remaining) {
								t.Fatal("native completion changed the other request")
							}
						}
					}
					if f.hasActiveOperation() || len(f.taskFailures) != 2*boolInt(fail) || !f.resourceRefreshPending {
						t.Fatal("native completion lost independent state/error or pending publication")
					}
					calls, err := os.ReadFile(filepath.Join(f.bin, "calls"))
					if err != nil || strings.Contains(string(calls), "new-session") == live || !strings.Contains(string(calls), "switch-client -t $9") {
						t.Fatal("live and recreated paths were not independently exercised", string(calls), err)
					}
					for _, group := range f.groups {
						if _, err := os.Stat(group.NotePath); err != nil {
							t.Fatal("session cleanup/activation lost a canonical note", err)
						}
					}
				})
			}
		}
	}
}

func TestDashboardNativeActivationExplainsCanonicalAndSharedSessionConflicts(t *testing.T) {
	for _, target := range []string{"same-target", "path-alias", "session-incarnation", "session-name"} {
		t.Run(target, func(t *testing.T) {
			f := newNativeActivationFixture(t, true)
			ref := f.tasks[0].SourceRefs[0]
			if target == "path-alias" {
				alias := filepath.Join(filepath.Dir(f.root), "alias")
				if err := os.Symlink(f.groups[0].Path, alias); err != nil {
					t.Fatal(err)
				}
				ref = protocol.SourceRef{ID: "git:alias", Source: "git", Kind: "worktree", Path: alias, ProvidesWorkspace: true}
			}
			if strings.HasPrefix(target, "session-") {
				selector := "$7"
				if target == "session-name" {
					selector = "cleanup-session"
				}
				ref = protocol.SourceRef{ID: "tmux:session:12:34:$7", Source: "tmux", Kind: "session", Metadata: map[string]string{"switch_target": selector}}
			}
			f.tasks[1].SourceRefs, f.cursor = []protocol.SourceRef{ref}, 1
			cleanup := f.cleanupOperation
			updated, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEnter})
			f.model = updated.(model)
			if cmd == nil || f.operation.task.ID != 2 {
				t.Fatal("UI guessed a conflict from task identity instead of asking the backend")
			}
			f.model = updateOperation(f.model, nativeReply(t, f.run(t, cmd)))
			if !reflect.DeepEqual(f.cleanupOperation, cleanup) || f.operation.kind != "" || len(f.taskFailures) != 1 || !strings.Contains(f.taskFailures[0].err.Error(), "in use") || f.taskFailures[0].operation.task.ID != 2 {
				t.Fatal("backend conflict did not remain attached to its initiating task", f.operation, f.taskFailures[0].err)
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
