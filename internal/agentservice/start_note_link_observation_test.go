package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func noteLinkStartFixture(t *testing.T) (Registration, *Manager, *nativeStartWorkspaceFixture, integration.AgentStartNote) {
	t.Helper()
	reg, manager, w := nativeStartPlanFixture(t)
	note := integration.AgentStartNote{Effect: integration.AgentStartNoteRetain, Path: filepath.Join(t.TempDir(), "note.md"), LinkPath: filepath.Join(reg.Workspace.Path, "notes.md"), LinkingKey: "fixture:note"}
	if err := os.MkdirAll(reg.Workspace.Path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note.Path, []byte("PRIVATE note contents, not attested"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(note.Path, note.LinkPath); err != nil {
		t.Fatal(err)
	}
	var err error
	w.plan.note, err = integration.NewAgentStartNotePreview(reg.Workspace.Path, note)
	if err != nil {
		t.Fatal(err)
	}
	return reg, manager, w, note
}

func TestNativeStartNoteLinkObservationPresent(t *testing.T) {
	reg, manager, _, _ := noteLinkStartFixture(t)
	p := prepareNativeStart(t, manager, reg, allowStartGuard)
	got := p.capture.observeStart(context.Background(), captureStopFiles, observeRunner)
	if got.NoteLink != integration.AgentStartNoteLinkPresent || got.ObservedAt.IsZero() {
		t.Fatal("independent note-link metadata fact missing", got)
	}
}

func mutateStartNoteLink(t *testing.T, note integration.AgentStartNote, target, change string) {
	t.Helper()
	path := note.Path
	switch target {
	case "link":
		path = note.LinkPath
	case "anchor":
		path = filepath.Dir(note.LinkPath)
	case "parent":
		path = filepath.Dir(note.Path)
	}
	var err error
	switch change {
	case "mode":
		var info os.FileInfo
		info, err = os.Lstat(path)
		if err == nil {
			// Change one permission bit relative to the actual fixture mode,
			// independent of testing.TempDir's inherited host umask.
			err = os.Chmod(path, info.Mode().Perm()^0010)
		}
	case "contents":
		err = os.WriteFile(path, []byte("PRIVATE changed body without a task identity"), 0600)
	case "replacement", "symlink":
		err = os.Rename(path, path+".retained")
		if err == nil {
			switch {
			case change == "symlink":
				err = os.Symlink(path+".retained", path)
			case target == "note":
				err = os.WriteFile(path, []byte("PRIVATE replacement"), 0600)
			case target == "link":
				err = os.Symlink(note.Path, path)
			default:
				err = os.Mkdir(path, 0700)
				if err == nil && target == "parent" {
					err = os.Link(filepath.Join(path+".retained", filepath.Base(note.Path)), note.Path)
				}
				if err == nil && target == "anchor" {
					err = os.Symlink(note.Path, note.LinkPath)
				}
			}
		}
	case "missing", "file", "fifo", "directory", "wrong", "relative", "unclean":
		err = os.RemoveAll(path)
		if err == nil {
			switch change {
			case "file":
				err = os.WriteFile(path, []byte("PRIVATE occupied path"), 0600)
			case "fifo":
				err = syscall.Mkfifo(path, 0600)
			case "directory":
				err = os.Mkdir(path, 0700)
			case "wrong":
				err = os.Symlink(note.Path+".other", path)
			case "relative":
				relative, e := filepath.Rel(filepath.Dir(note.LinkPath), note.Path)
				if e != nil {
					t.Fatal(e)
				}
				err = os.Symlink(relative, path)
			case "unclean":
				err = os.Symlink(filepath.Dir(note.Path)+"/./"+filepath.Base(note.Path), path)
			}
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestNativeStartNoteLinkObservationRejectsUnsafeAndIntervalDrift(t *testing.T) {
	for _, kind := range []string{"present", "note_contents", "link_unclean", "external_created", "note_missing", "note_fifo", "note_directory", "note_symlink", "link_missing", "link_file", "link_fifo", "link_wrong", "link_relative", "anchor_symlink", "parent_symlink", "note_replacement_during_probe", "link_replacement_during_probe", "anchor_replacement_during_probe", "parent_replacement_during_probe", "note_contents_during_probe", "note_mode_during_probe", "anchor_mode_during_probe", "parent_mode_during_probe", "link_wrong_during_probe", "late_note_replacement", "late_link_replacement", "late_parent_mode", "late_anchor_mode", "runner_unknown", "log_drift", "missing_policy", "none_policy", "cancel_before", "cancel_during_probe", "expired_before", "expired_during_probe"} {
		t.Run(kind, func(t *testing.T) {
			reg, manager, w, note := noteLinkStartFixture(t)
			p := prepareNativeStart(t, manager, reg, allowStartGuard)
			preview := p.Preview()
			if kind == "missing_policy" {
				p.capture.note = integration.AgentStartNotePreview{}
			} else if kind == "none_policy" {
				p.capture.note, _ = integration.NewAgentStartNotePreview(reg.Workspace.Path, integration.AgentStartNote{Effect: integration.AgentStartNoteNone})
			} else if kind == "external_created" {
				mutateStartNoteLink(t, note, "link", "replacement")
			} else if !strings.HasSuffix(kind, "_during_probe") && !strings.HasPrefix(kind, "late_") {
				target, change, _ := strings.Cut(kind, "_")
				if target == "note" || target == "link" || target == "anchor" || target == "parent" {
					mutateStartNoteLink(t, note, target, change)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancel_before" {
				cancel()
			}
			if kind == "expired_before" {
				p.capture.expires = time.Now().Add(-time.Second)
			}
			captures, probes := 0, 0
			capture := func(id string) (stopFiles, Registration, error) {
				files, r, err := captureStopFiles(id)
				captures++
				if captures == 2 && strings.HasPrefix(kind, "late_") {
					target, change, _ := strings.Cut(strings.TrimPrefix(kind, "late_"), "_")
					mutateStartNoteLink(t, note, target, change)
				}
				return files, r, err
			}
			got := p.capture.observeStart(ctx, capture, func(ctx context.Context, r Registration) (protocol.AgentStatus, error) {
				probes++
				status, err := observeRunner(ctx, r)
				if strings.HasSuffix(kind, "_during_probe") && !strings.HasPrefix(kind, "cancel_") && !strings.HasPrefix(kind, "expired_") {
					target, change, _ := strings.Cut(strings.TrimSuffix(kind, "_during_probe"), "_")
					mutateStartNoteLink(t, note, target, change)
				}
				switch kind {
				case "cancel_during_probe":
					cancel()
				case "expired_during_probe":
					p.capture.expires = time.Now().Add(-time.Second)
				case "runner_unknown":
					return status, errors.New("PRIVATE runner failure")
				case "log_drift":
					dir, _ := instanceDir(reg.ID)
					if err := os.Symlink(filepath.Join(dir, "config.json"), filepath.Join(dir, "runner.log")); err != nil {
						t.Fatal(err)
					}
				}
				return status, err
			})
			cancelled := strings.HasPrefix(kind, "cancel_") || strings.HasPrefix(kind, "expired_")
			if cancelled {
				if got != (integration.AgentStartObservation{}) {
					t.Fatal("cancelled/expired reads retained facts", got)
				}
			} else {
				want := integration.AgentStartNoteLinkUnknown
				switch kind {
				case "present", "note_contents", "note_contents_during_probe", "external_created", "runner_unknown", "log_drift":
					want = integration.AgentStartNoteLinkPresent
				}
				if got.NoteLink != want || got.Registration != integration.AgentStartRegistrationOriginal || got.ObservedAt.IsZero() {
					t.Fatal("note-link drift fabricated evidence or erased independent facts", got, want)
				}
				if kind == "runner_unknown" && got.Runner != integration.AgentStartRunnerUnknown {
					t.Fatal("note metadata fabricated readiness")
				}
				if kind == "log_drift" && got.RunnerLog != integration.AgentStartRunnerLogUnknown {
					t.Fatal("note metadata fabricated a log outcome")
				}
			}
			if (kind == "cancel_before" || kind == "expired_before") && (captures != 0 || probes != 0) {
				t.Fatal("expired observation did I/O")
			}
			if (kind != "missing_policy" && kind != "none_policy" && p.Preview() != preview) || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("observation executed/replanned or refreshed disclosure")
			}
			raw, _ := json.Marshal(got)
			for _, private := range []string{"PRIVATE", note.Path, note.LinkPath, note.LinkingKey} {
				if strings.Contains(string(raw), private) {
					t.Fatal("private note evidence escaped")
				}
			}
			if kind == "link_missing" {
				if _, err := os.Lstat(note.LinkPath); !os.IsNotExist(err) {
					t.Fatal("retain observation repaired missing link", err)
				}
			}
		})
	}
	if sameStartNoteLink(startNoteLinkFiles{}, startNoteLinkFiles{}) {
		t.Fatal("unknown matched unknown")
	}
}

func TestNativeStartNoteLinkObservationAfterPartialFailureIsImmutable(t *testing.T) {
	for _, effect := range []integration.AgentStartNoteEffect{integration.AgentStartNoteRetain, integration.AgentStartNoteAttach, integration.AgentStartNoteCreateAttach} {
		for _, kind := range []string{"present", "missing", "created_then_error", "denied"} {
			t.Run(string(effect)+"/"+kind, func(t *testing.T) {
				reg, manager, w, note := noteLinkStartFixture(t)
				note.Effect = effect
				if effect == integration.AgentStartNoteCreateAttach {
					note.Title = "PRIVATE requested title"
				}
				var err error
				w.plan.note, err = integration.NewAgentStartNotePreview(reg.Workspace.Path, note)
				if err != nil {
					t.Fatal(err)
				}
				if kind == "missing" || kind == "created_then_error" {
					if err := os.Remove(note.LinkPath); err != nil {
						t.Fatal(err)
					}
				}
				p := prepareNativeStart(t, manager, reg, func(_ context.Context, execute func() error) error {
					if kind == "denied" {
						return errors.New("PRIVATE denied")
					}
					return execute()
				})
				w.plan.execute = func(context.Context, func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
					if kind == "created_then_error" {
						if err := os.Symlink(note.Path, note.LinkPath); err != nil {
							t.Fatal(err)
						}
					}
					return reg.Workspace, errors.New("PRIVATE native error")
				}
				if p.Execute(context.Background()) == nil {
					t.Fatal("partial failure/denial became success")
				}
				got := p.Observation()
				want := integration.AgentStartNoteLinkUnknown
				if kind == "present" || kind == "created_then_error" {
					want = integration.AgentStartNoteLinkPresent
				}
				if got.NoteLink != want || kind == "denied" && got != (integration.AgentStartObservation{}) || kind != "denied" && got.Registration != integration.AgentStartRegistrationOriginal {
					t.Fatal("handler status or approval became note-link proof", got)
				}
				copy, frozen := p, got
				got.NoteLink = "PRIVATE mutation"
				if err := os.RemoveAll(filepath.Dir(note.Path)); err != nil {
					t.Fatal(err)
				}
				calls := w.plan.calls.Load()
				if copy.Execute(context.Background()) == nil || p.Observation() != frozen || copy.Observation() != frozen || w.plan.calls.Load() != calls {
					t.Fatal("inspection reread filesystem or renewed authority")
				}
			})
		}
	}
}

// testing.TempDir creates its numbered directory with 0777 before umask. A
// fixed chmod target can therefore already be the current mode on another host.
func TestNativeStartNoteLinkModeMutationActuallyChangesPermissions(t *testing.T) {
	for _, mode := range []os.FileMode{0700, 0755, 0777} {
		for _, target := range []string{"parent", "anchor", "note"} {
			t.Run(fmt.Sprintf("%04o/%s", mode, target), func(t *testing.T) {
				_, _, _, note := noteLinkStartFixture(t)
				path := note.Path
				if target == "parent" {
					path = filepath.Dir(note.Path)
				} else if target == "anchor" {
					path = filepath.Dir(note.LinkPath)
				}
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
				before, err := os.Lstat(path)
				if err != nil {
					t.Fatal(err)
				}
				mutateStartNoteLink(t, note, target, "mode")
				after, err := os.Lstat(path)
				if err != nil {
					t.Fatal(err)
				}
				if before.Mode() == after.Mode() || sameStopFile(before, after) {
					t.Fatal("permission-drift fixture did not change the existing mode")
				}
			})
		}
	}
}

func TestNativeStartNoteLinkObservationRejectsCleanedTargetWithDifferentResolution(t *testing.T) {
	reg, manager, _, note := noteLinkStartFixture(t)
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, "inner"), 0700); err != nil {
		t.Fatal(err)
	}
	const unrelated = "PRIVATE unrelated note, not the declared canonical target"
	if err := os.WriteFile(filepath.Join(other, "note.md"), []byte(unrelated), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(filepath.Dir(note.Path), "alias")
	if err := os.Symlink(filepath.Join(other, "inner"), alias); err != nil {
		t.Fatal(err)
	}
	target := alias + "/../" + filepath.Base(note.Path)
	if filepath.Clean(target) != note.Path {
		t.Fatal("fixture did not have equal lexical normalization")
	}
	if err := os.Remove(note.LinkPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, note.LinkPath); err != nil {
		t.Fatal(err)
	}
	// The fixture proves lexical equality is not kernel pathname resolution.
	// Production observation must not open either note to check this relation.
	body, err := os.ReadFile(note.LinkPath)
	if err != nil || string(body) != unrelated {
		t.Fatal("fixture did not resolve to the unrelated target", err)
	}
	p := prepareNativeStart(t, manager, reg, allowStartGuard)
	got := p.capture.observeStart(context.Background(), captureStopFiles, observeRunner)
	if got.NoteLink != integration.AgentStartNoteLinkUnknown || got.Registration != integration.AgentStartRegistrationOriginal || got.ObservedAt.IsZero() {
		t.Fatal("lexically equal link to another file fabricated canonical graph evidence", got)
	}
	retained, err := os.Readlink(note.LinkPath)
	if err != nil || retained != target {
		t.Fatal("observation repaired or rewrote native link", err)
	}
}
