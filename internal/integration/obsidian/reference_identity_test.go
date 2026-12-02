package obsidian

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	workspacegroup "radar/internal/integration/workspace/group"
	"radar/internal/taskdb"
)

// A path-only association is intentional: a workspace may originate from a
// remote task without carrying this note's stable identity as its linking key.
func registerReferencePath(t *testing.T, root, path string) {
	t.Helper()
	anchor := filepath.Join(root, "workspace")
	if err := os.MkdirAll(anchor, 0755); err != nil {
		t.Fatal(err)
	}
	if err := workspacegroup.WithNoteLock(root, func() error {
		return workspacegroup.Save(root, workspacegroup.Registry{Workspaces: []workspacegroup.Workspace{{
			ID: workspacegroup.ID(anchor), Name: "workspace", Path: anchor,
			TaskLinkingKey: "jira:issue:ABC-123", NotePath: path,
		}}})
	}); err != nil {
		t.Fatal(err)
	}
}

func referenceAlias(t *testing.T, source Source, path, kind string) string {
	t.Helper()
	alias := filepath.Join(t.TempDir(), "reference")
	target := path
	if kind == "vault" {
		target = source.vaultPath
	}
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	if kind == "vault" {
		relative, err := filepath.Rel(source.vaultPath, path)
		if err != nil {
			t.Fatal(err)
		}
		alias = filepath.Join(alias, relative)
	}
	return alias
}

func markReferenceTaskDone(t *testing.T, path string) {
	t.Helper()
	current, err := readNote(path)
	if err != nil {
		t.Fatal(err)
	}
	current.State = "done"
	if err := taskdb.Put(&current.Task); err != nil {
		t.Fatal(err)
	}
}

func TestNoteRelocationRetainsCanonicalWorkspaceReferences(t *testing.T) {
	for _, action := range []string{"complete", "archive-after-cleanup", "restore", "preview-delete", "delete-after-preview"} {
		for _, alias := range []string{"vault", "note-link"} {
			t.Run(action+"/"+alias, func(t *testing.T) {
				source, ref, root := createArchiveTask(t)
				if action == "restore" {
					if _, err := source.SetLifecycle(context.Background(), ref, "done", nil); err != nil {
						t.Fatal(err)
					}
					ref = collectedArchiveRef(t, source)
				}
				path := ref.Metadata["note_path"]
				if action == "archive-after-cleanup" {
					markReferenceTaskDone(t, path)
				}
				before, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				preview, err := source.PreviewDelete(context.Background(), ref)
				if err != nil {
					t.Fatal(err)
				}
				view := referenceAlias(t, source, path, alias)
				registerReferencePath(t, root, view)
				switch action {
				case "complete":
					_, err = source.SetLifecycle(context.Background(), ref, "done", nil)
				case "archive-after-cleanup":
					err = source.ArchiveCompletedNote(root, path, ref.ID)
				case "restore":
					_, err = source.SetLifecycle(context.Background(), ref, "open", nil)
				case "preview-delete":
					_, err = source.PreviewDelete(context.Background(), ref)
				case "delete-after-preview":
					_, err = source.Delete(context.Background(), ref, preview)
				}
				if action == "complete" || action == "archive-after-cleanup" {
					if err != nil {
						t.Fatal(err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "workspace") {
					t.Fatalf("referenced relocation was not refused: %v", err)
				}
				for _, name := range []string{path, view} {
					if got, e := os.ReadFile(name); e != nil || string(got) != string(before) {
						t.Fatalf("canonical reference was moved or changed: %s: %q, %v", name, got, e)
					}
				}
				current, err := taskdb.Find(strings.TrimPrefix(ref.ID, "obsidian:task:"))
				if err != nil || current.Path != path {
					t.Fatalf("association changed: %+v, %v", current, err)
				}
				wantState := "open"
				if action == "complete" || action == "archive-after-cleanup" || action == "restore" {
					wantState = "done"
				}
				if current.State != wantState {
					t.Fatalf("state = %s, want %s", current.State, wantState)
				}
				if _, err := os.Lstat(preview.TrashDirectory); !os.IsNotExist(err) {
					t.Fatalf("refusal created trash: %v", err)
				}
			})
		}
	}
}

func TestNoteRelocationRefusesUnresolvedReferenceIdentity(t *testing.T) {
	for _, action := range []string{"complete", "restore", "delete"} {
		for _, kind := range []string{"dangling", "loop"} {
			t.Run(action+"/"+kind, func(t *testing.T) {
				source, ref, root := createArchiveTask(t)
				if action == "restore" {
					if _, err := source.SetLifecycle(context.Background(), ref, "done", nil); err != nil {
						t.Fatal(err)
					}
					ref = collectedArchiveRef(t, source)
				}
				path := ref.Metadata["note_path"]
				before, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				preview, err := source.PreviewDelete(context.Background(), ref)
				if err != nil {
					t.Fatal(err)
				}
				alias := filepath.Join(t.TempDir(), "unresolved")
				target := alias
				if kind == "dangling" {
					target = alias + "-missing"
				}
				if err := os.Symlink(target, alias); err != nil {
					t.Fatal(err)
				}
				registerReferencePath(t, root, alias)
				switch action {
				case "complete":
					_, err = source.SetLifecycle(context.Background(), ref, "done", nil)
				case "restore":
					_, err = source.SetLifecycle(context.Background(), ref, "open", nil)
				case "delete":
					_, err = source.Delete(context.Background(), ref, preview)
				}
				if err == nil || !strings.Contains(err.Error(), "resolve workspace note reference") {
					t.Fatalf("unknown reference identity did not fail closed: %v", err)
				}
				if got, err := os.ReadFile(path); err != nil || string(got) != string(before) {
					t.Fatalf("note moved or changed: %q, %v", got, err)
				}
				current, err := taskdb.Find(strings.TrimPrefix(ref.ID, "obsidian:task:"))
				if err != nil || current.Path != path {
					t.Fatalf("association changed: %+v, %v", current, err)
				}
				// Completion may persist Done before an archive failure. Restore
				// must not persist Open when its move is refused.
				if action != "delete" && current.State != "done" {
					t.Fatalf("lifecycle outcome = %s", current.State)
				}
			})
		}
	}
}

func TestNoteRelocationAllowsUnrelatedCanonicalReferences(t *testing.T) {
	for _, action := range []string{"complete", "restore", "delete"} {
		for _, kind := range []string{"missing", "alias"} {
			t.Run(action+"/"+kind, func(t *testing.T) {
				source, ref, root := createArchiveTask(t)
				if action == "restore" {
					if _, err := source.SetLifecycle(context.Background(), ref, "done", nil); err != nil {
						t.Fatal(err)
					}
					ref = collectedArchiveRef(t, source)
				}
				other := filepath.Join(t.TempDir(), "other.md")
				view := other
				if kind == "alias" {
					if err := os.WriteFile(other, []byte("unrelated\n"), 0600); err != nil {
						t.Fatal(err)
					}
					view = referenceAlias(t, source, other, "note-link")
				}
				registerReferencePath(t, root, view)
				switch action {
				case "complete":
					_, err := source.SetLifecycle(context.Background(), ref, "done", nil)
					if err != nil {
						t.Fatal(err)
					}
				case "restore":
					_, err := source.SetLifecycle(context.Background(), ref, "open", nil)
					if err != nil {
						t.Fatal(err)
					}
				case "delete":
					preview, err := source.PreviewDelete(context.Background(), ref)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := source.Delete(context.Background(), ref, preview); err != nil {
						t.Fatal(err)
					}
				}
				if kind == "alias" {
					if got, err := os.ReadFile(view); err != nil || string(got) != "unrelated\n" {
						t.Fatalf("unrelated reference changed: %q, %v", got, err)
					}
				}
			})
		}
	}
}

// A fresh association published by the transaction ahead of a queued lifecycle
// call must win over the old preview/caller metadata. The wait is only a lock
// ordering assertion, not a responsiveness measurement or provider stall.
func TestNoteRelocationRechecksReferenceAfterNoteWait(t *testing.T) {
	for _, action := range []string{"archive", "restore", "delete"} {
		t.Run(action, func(t *testing.T) {
			source, ref, root := createArchiveTask(t)
			if action == "restore" {
				if _, err := source.SetLifecycle(context.Background(), ref, "done", nil); err != nil {
					t.Fatal(err)
				}
				ref = collectedArchiveRef(t, source)
			}
			path := ref.Metadata["note_path"]
			if action == "archive" {
				markReferenceTaskDone(t, path)
			}
			preview, err := source.PreviewDelete(context.Background(), ref)
			if err != nil {
				t.Fatal(err)
			}
			view := referenceAlias(t, source, path, "vault")
			started, done := make(chan struct{}), make(chan error, 1)
			err = workspacegroup.WithNoteLock(root, func() error {
				go func() {
					close(started)
					var err error
					switch action {
					case "archive":
						err = source.ArchiveCompletedNote(root, path, ref.ID)
					case "restore":
						_, err = source.SetLifecycle(context.Background(), ref, "open", nil)
					case "delete":
						_, err = source.Delete(context.Background(), ref, preview)
					}
					done <- err
				}()
				<-started
				select {
				case err := <-done:
					return fmt.Errorf("relocation bypassed held note transaction: %v", err)
				case <-time.After(30 * time.Millisecond):
				}
				anchor := filepath.Join(root, "workspace")
				return workspacegroup.Save(root, workspacegroup.Registry{Workspaces: []workspacegroup.Workspace{{
					ID: workspacegroup.ID(anchor), Name: "workspace", Path: anchor,
					TaskLinkingKey: "jira:issue:ABC-123", NotePath: view,
				}}})
			})
			if err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if action == "archive" {
					if err != nil {
						t.Fatal(err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "workspace") {
					t.Fatalf("late reference did not refuse relocation: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("relocation did not resume after note transaction")
			}
			if _, err := os.ReadFile(view); err != nil {
				t.Fatal("late canonical reference was broken", err)
			}
			current, err := taskdb.Find(strings.TrimPrefix(ref.ID, "obsidian:task:"))
			if err != nil || current.Path != path {
				t.Fatalf("late reference association changed: %+v, %v", current, err)
			}
		})
	}
}
