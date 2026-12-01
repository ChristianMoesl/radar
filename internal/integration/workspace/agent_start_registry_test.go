package workspace

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

func TestAgentWorkspaceStartRegistryPreservesSetupTimeTargetDrift(t *testing.T) {
	for _, kind := range []string{"session", "member", "removed", "unrelated"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r, _ := startSetupFixture(t, []string{"printf original"})
			p := captureStartSetup(t, options, req, r)
			var expected []byte
			r.afterSetup = func() {
				if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
					switch kind {
					case "session":
						reg.Workspaces[0].SessionName = "concurrent-session"
					case "member":
						reg.Workspaces[0].Members[0].Branch = "concurrent-branch"
					case "removed":
						reg.Workspaces = nil
					case "unrelated":
						path := filepath.Join(options.WorkspaceRoot, "independent")
						workspacegroup.Put(reg, workspacegroup.Workspace{ID: workspacegroup.ID(path), Name: "independent", Path: path})
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				var err error
				expected, err = os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
				if err != nil {
					t.Fatal(err)
				}
			}
			completed := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if expected == nil || !reflect.DeepEqual(r.commands, []string{"printf original"}) {
				t.Fatal("fixture did not reach native setup")
			}
			if kind == "unrelated" {
				if err != nil || completed != 1 || binding != *req.Expected {
					t.Fatal("independent change blocked startup", err)
				}
				reg, loadErr := workspacegroup.Load(options.WorkspaceRoot)
				if loadErr != nil || len(reg.Workspaces) != 2 {
					t.Fatal("independent registration lost", loadErr)
				}
			} else {
				if err == nil || completed != 0 || binding != (protocol.AgentWorkspaceBinding{}) || err.Error() != agentWorkspaceStartUnavailable().Error() {
					t.Fatal("startup overwrote concurrent target drift", err)
				}
				actual, readErr := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
				if readErr != nil || !bytes.Equal(actual, expected) {
					t.Fatal("concurrent registry rewritten", readErr)
				}
			}
			before := len(r.commands)
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("registry conflict restored admission")
				return nil
			})
			if len(r.commands) != before {
				t.Fatal("setup replayed")
			}
		})
	}
}

func TestAgentWorkspaceStartRegistryPreservesRuntimeTimeTargetDrift(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
		reg.Workspaces[0].Sandbox.ReadyCommand = []string{"private-ready"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := mustWorkspaceStartPlan(t, options, req, r)
	var expected []byte
	r.beforeRun = func(args []string) {
		if len(args) != 5 || args[0] != "exec" || args[4] != "private-ready" {
			return
		}
		if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
			reg.Workspaces[0].SessionName = "concurrent-runtime-session"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var err error
		expected, err = os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
		if err != nil {
			t.Fatal(err)
		}
	}
	completed := 0
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
	actual, err := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
	if completed != 0 || expected == nil || err != nil || !bytes.Equal(expected, actual) {
		t.Fatal("runtime-time target drift overwritten", err)
	}
	before := len(r.calls)
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { t.Fatal("runtime replayed"); return nil })
	if len(r.calls) != before {
		t.Fatal("runtime effects replayed")
	}
}

func TestAgentWorkspaceStartRegistryNoteCheckpointPreservesConcurrentTarget(t *testing.T) {
	options, req, r := agentWorkspaceFixture(t)
	author := &startNoteAuthor{WorkspaceNoteAuthor: options.NoteAuthor, err: errors.New("fixture initial interruption")}
	options.NoteAuthor = author
	if _, _, err := prepareAgentWorkspace(context.Background(), r, options, req, true); err == nil {
		t.Fatal("fixture did not interrupt note preparation")
	}
	raw, err := os.ReadFile(filepath.Join(req.DataDir, "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	intent, err := decodeAgentWorkspaceIntent(raw)
	if err != nil {
		t.Fatal(err)
	}
	req.Path, req.Expected = intent.Binding.Path, &intent.Binding
	author.err = nil
	p := mustWorkspaceStartPlan(t, &options, req, r)
	var expected []byte
	author.after = func() {
		if err := workspacegroup.Update(options.WorkspaceRoot, func(reg *workspacegroup.Registry) error {
			reg.Workspaces[0].SessionName = "concurrent-note-session"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var err error
		expected, err = os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
		if err != nil {
			t.Fatal(err)
		}
	}
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
		t.Fatal("note conflict completed startup")
		return nil
	})
	actual, err := os.ReadFile(workspacegroup.Path(options.WorkspaceRoot))
	if expected == nil || err != nil || !bytes.Equal(expected, actual) {
		t.Fatal("note checkpoint overwrote target drift", err)
	}
	if _, err := os.Stat(intent.Note.Path); err != nil {
		t.Fatal("native partial canonical note was rolled back", err)
	}
	before := author.ensured
	requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
		t.Fatal("note checkpoint replayed")
		return nil
	})
	if author.ensured != before {
		t.Fatal("note effect replayed")
	}
}

func TestAgentWorkspaceStartRegistryUpdaterOwnProgressAndFailedSave(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "owned")
	g := workspacegroup.Workspace{ID: workspacegroup.ID(path), Name: "owned", Path: path, Members: []workspacegroup.Member{{Repository: filepath.Join(root, "repo"), Path: filepath.Join(path, "member"), Branch: "fixture"}}}
	if err := workspacegroup.Save(root, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{g}}); err != nil {
		t.Fatal(err)
	}
	p := ReconcileWorkspacePlan{root: root, WorkspaceID: g.ID, current: g, group: g, prepareOnly: true, registered: true, retainedAgentStartup: true}
	update, err := workspacePlanRegistryUpdater(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	// This is an accounting test of the local writer, not retrying a consumed
	// native startup plan: failed save must not adopt a never-persisted target.
	if err := update(func(reg *workspacegroup.Registry) error {
		reg.Workspaces[0].SessionName = "unpersisted"
		reg.Workspaces = append(reg.Workspaces, workspacegroup.Workspace{})
		return nil
	}); err == nil {
		t.Fatal("invalid registry save succeeded")
	}
	if err := update(func(reg *workspacegroup.Registry) error { reg.Workspaces[0].SessionName = "own-first"; return nil }); err != nil {
		t.Fatal("failed save advanced expectation", err)
	}
	// An original caller-owned member slice cannot silently advance expectation.
	p.current.Members[0].SetupScheduled = true
	if err := persistAddedNote(update, g.ID, filepath.Join(root, "note.md"), "fixture:note"); err != nil {
		t.Fatal("own note progress failed", err)
	}
	member := workspacegroup.Member{Repository: filepath.Join(root, "other-repo"), Path: filepath.Join(path, "additional"), Branch: "additional"}
	if err := persistAddedMember(update, g.ID, member); err != nil {
		t.Fatal("own member progress failed", err)
	}
	if err := persistRemovedMember(update, g.ID, member.Path); err != nil {
		t.Fatal("own removal progress failed", err)
	}
	if err := workspacegroup.Update(root, func(reg *workspacegroup.Registry) error { reg.Workspaces[0].SessionName = "concurrent"; return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(workspacegroup.Path(root))
	called := false
	if err := persistAddedMember(update, g.ID, member); err == nil {
		t.Fatal("member checkpoint admitted drift")
	}
	if err := update(func(*workspacegroup.Registry) error { called = true; return nil }); err == nil || called {
		t.Fatal("drift invoked native mutation")
	}
	after, _ := os.ReadFile(workspacegroup.Path(root))
	if !bytes.Equal(before, after) {
		t.Fatal("conflict rewrote registry")
	}
}

func TestAgentWorkspaceStartRegistryUpdaterEligibilityAndCancellation(t *testing.T) {
	for _, kind := range []string{"create", "not_prepared", "unregistered", "wrong_id", "wrong_path", "invalid_current", "cancelled", "absolute_expired", "cancel_during_update", "ordinary"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "owned")
			g := workspacegroup.Workspace{ID: workspacegroup.ID(path), Name: "owned", Path: path}
			if err := workspacegroup.Save(root, workspacegroup.Registry{Version: workspacegroup.Version, Workspaces: []workspacegroup.Workspace{g}}); err != nil {
				t.Fatal(err)
			}
			p := ReconcileWorkspacePlan{root: root, WorkspaceID: g.ID, current: g, group: g, prepareOnly: true, registered: true, retainedAgentStartup: true}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var input context.Context = ctx
			switch kind {
			case "create":
				p.create = true
			case "not_prepared":
				p.prepareOnly = false
			case "unregistered":
				p.registered = false
			case "wrong_id":
				p.WorkspaceID = "other"
			case "wrong_path":
				p.group.Path = filepath.Join(root, "other")
			case "invalid_current":
				p.current.Name = ""
			case "cancelled":
				cancel()
			case "absolute_expired":
				input = delayedRepositoryPolicyDeadline{Context: ctx, deadline: time.Now().Add(-time.Second)}
			case "ordinary":
				p.retainedAgentStartup = false
				cancel()
			}
			before, _ := os.ReadFile(workspacegroup.Path(root))
			update, err := workspacePlanRegistryUpdater(input, p)
			if kind != "cancel_during_update" && kind != "ordinary" {
				if err == nil || update != nil {
					t.Fatal("invalid retained writer admitted")
				}
				return
			}
			if err != nil || update == nil {
				t.Fatal("writer unavailable", err)
			}
			err = update(func(reg *workspacegroup.Registry) error { reg.Workspaces[0].SessionName = "own"; cancel(); return nil })
			after, _ := os.ReadFile(workspacegroup.Path(root))
			if kind == "ordinary" {
				if err != nil || bytes.Equal(before, after) {
					t.Fatal("ordinary native semantics changed", err)
				}
			} else if err == nil || !bytes.Equal(before, after) {
				t.Fatal("cancelled retained write persisted", err)
			}
		})
	}
}
