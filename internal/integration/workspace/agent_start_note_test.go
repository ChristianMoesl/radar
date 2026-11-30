package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"radar/internal/integration"
	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

type startNoteAuthor struct {
	integration.WorkspaceNoteAuthor
	err     error
	ensured int
	after   func()
}

func (a *startNoteAuthor) EnsureWorkspaceNote(ctx context.Context, note DesiredWorkspaceNote) error {
	a.ensured++
	if a.err != nil {
		return a.err
	}
	if err := a.WorkspaceNoteAuthor.EnsureWorkspaceNote(ctx, note); err != nil {
		return err
	}
	if a.after != nil {
		a.after()
	}
	return nil
}

func TestAgentWorkspaceStartNoteOriginalPartialPreparation(t *testing.T) {
	for _, kind := range []string{"create_attach", "attach", "ensure_failure", "partial_link_failure", "intent_title_drift"} {
		t.Run(kind, func(t *testing.T) {
			options, req, r := agentWorkspaceFixture(t)
			author := &startNoteAuthor{WorkspaceNoteAuthor: options.NoteAuthor, err: errors.New("private initial interruption")}
			options.NoteAuthor = author
			if _, _, err := prepareAgentWorkspace(context.Background(), r, options, req, true); err == nil {
				t.Fatal("fixture did not retain interrupted note")
			}
			intentPath := filepath.Join(req.DataDir, "workspace.json")
			data, err := os.ReadFile(intentPath)
			if err != nil {
				t.Fatal(err)
			}
			intent, err := decodeAgentWorkspaceIntent(data)
			if err != nil {
				t.Fatal(err)
			}
			author.err = nil
			author.ensured = 0
			if kind == "attach" {
				if err := author.WorkspaceNoteAuthor.EnsureWorkspaceNote(context.Background(), *intent.Note); err != nil {
					t.Fatal(err)
				}
				intent.Note.Create = false
				intent.Note.Title = ""
				data, _ = json.Marshal(intent)
				if err := os.WriteFile(intentPath, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			req.Path, req.Expected = intent.Binding.Path, &intent.Binding
			p := mustWorkspaceStartPlan(t, &options, req, r)
			view := p.NotePreview()
			got, ok := view.Note()
			effect := integration.AgentStartNoteCreateAttach
			if kind == "attach" {
				effect = integration.AgentStartNoteAttach
			}
			if !ok || !view.ValidFor(*req.Expected) || got.Effect != effect || got.Path != intent.Note.Path || got.LinkPath != filepath.Join(req.Path, "notes.md") || got.LinkingKey != intent.Note.LinkingKey || got.Title != intent.Note.Title || author.ensured != 0 {
				t.Fatal("lost/effectful original note policy", got)
			}
			raw, _ := json.Marshal(view)
			if string(raw) != "{}" {
				t.Fatal("private note policy serialized")
			}
			if kind == "ensure_failure" {
				author.err = errors.New("private late note failure")
			}
			if kind == "partial_link_failure" {
				author.after = func() {
					if err := os.WriteFile(got.LinkPath, []byte("private conflicting file"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if kind == "intent_title_drift" {
				intent.Note.Title = "private changed title"
				data, _ := json.Marshal(intent)
				if err := os.WriteFile(intentPath, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			completed := 0
			binding, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil })
			if kind == "create_attach" || kind == "attach" {
				if err != nil || completed != 1 || binding != *req.Expected {
					t.Fatal("original native note preparation failed", err)
				}
				target, err := os.Readlink(got.LinkPath)
				if err != nil || target != got.Path {
					t.Fatal("original note not attached", err)
				}
				registry, err := workspacegroup.Load(options.WorkspaceRoot)
				if err != nil || registry.Workspaces[0].NotePath != got.Path || registry.Workspaces[0].NoteKey() != got.LinkingKey {
					t.Fatal("original association not persisted", err)
				}
			} else {
				if err == nil || completed != 0 || binding != (protocol.AgentWorkspaceBinding{}) {
					t.Fatal("failed note preparation completed startup")
				}
				if kind == "partial_link_failure" {
					if _, err := os.Stat(got.Path); err != nil {
						t.Fatal("expected native partial canonical note absent", err)
					}
				}
				if kind == "intent_title_drift" && author.ensured != 0 {
					t.Fatal("changed intent authored a note")
				}
			}
			wantEnsures := 1
			if kind == "attach" || kind == "intent_title_drift" {
				wantEnsures = 0
			}
			if author.ensured != wantEnsures {
				t.Fatal("native note creation method differs from disclosed effect")
			}
			if p.NotePreview() != view {
				t.Fatal("execution refreshed original note")
			}
			before := author.ensured
			requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
				t.Fatal("note replay completed")
				return nil
			})
			if author.ensured != before {
				t.Fatal("note effect replayed")
			}
		})
	}
}

func TestAgentWorkspaceStartNoteRetainDoesNotPromiseLinkRepair(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	link := filepath.Join(req.Path, "notes.md")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	p := mustWorkspaceStartPlan(t, options, req, r)
	view := p.NotePreview()
	got, ok := view.Note()
	if !ok || got.Effect != integration.AgentStartNoteRetain || got.LinkPath != link || got.Title != "" || !view.ValidFor(*req.Expected) || p.RetainedBytes() < view.RetainedBytes() {
		t.Fatal("retention became note repair")
	}
	completed := 0
	if _, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { completed++; return nil }); err != nil || completed != 1 {
		t.Fatal("unchanged native retention failed", err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("retention unexpectedly repaired link")
	}
	if p.NotePreview() != view {
		t.Fatal("retention refreshed original")
	}
}

func TestAgentWorkspaceStartNotePrivatePlanNotGenericChanges(t *testing.T) {
	options, req, r := workspaceStartPlanFixture(t)
	p := mustWorkspaceStartPlan(t, options, req, r)
	plan := p.capture.native.plan
	want, _ := p.NotePreview().Note()
	calls := len(r.calls)
	plan.Changes = []WorkspaceChange{{Action: "add", Resource: "note", Path: "/private/replacement"}}
	plan.Note.Title = "private display mutation"
	got, _ := workspaceStartNotePreview(plan).Note()
	if got != want || len(r.calls) != calls {
		t.Fatal("display changes became note authority")
	}
	plan.noteAdded = true
	plan.Note = nil
	if workspaceStartNotePreview(plan).ValidFor(*req.Expected) {
		t.Fatal("missing addition request admitted")
	}
	plan.Note = &DesiredWorkspaceNote{Path: "/private/other", LinkingKey: "fixture:other"}
	if workspaceStartNotePreview(plan).ValidFor(*req.Expected) {
		t.Fatal("wrong addition request admitted")
	}
	plan.group.NotePath = ""
	if workspaceStartNotePreview(plan).ValidFor(*req.Expected) {
		t.Fatal("missing addition target admitted")
	}
	var zero agentWorkspaceStartPlan
	if zero.NotePreview().ValidFor(*req.Expected) {
		t.Fatal("zero plan claimed known policy")
	}
}
