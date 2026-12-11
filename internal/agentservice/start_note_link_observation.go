package agentservice

import (
	"context"
	"os"
	"path/filepath"

	"radar/internal/integration"
)

// Observe the declared link graph, never note contents or linking-key authority.
// Lstat refuses symlinked immediate directories and nonregular canonical targets;
// Readlink inspects only the expected managed symlink without following it. This
// neither invokes the note author nor repairs a missing/occupied link, including
// when original native policy is retain. No all-ancestor identity is promised.
type startNoteLinkFiles struct{ anchor, parent, target, link os.FileInfo }

func (c *startCapture) observeNoteLink(ctx context.Context) (startNoteLinkFiles, error) {
	fail := func() (startNoteLinkFiles, error) { return startNoteLinkFiles{}, startPlanUnavailable() }
	note, ok := c.note.Note()
	if !ok || !c.note.ValidFor(c.reg.Workspace) || note.Effect == integration.AgentStartNoteNone || removalContextError(ctx) != nil {
		return fail()
	}
	anchor, parent := filepath.Dir(note.LinkPath), filepath.Dir(note.Path)
	capture := func(reverse bool) (startNoteLinkFiles, error) {
		var files startNoteLinkFiles
		entries := []struct {
			path string
			info *os.FileInfo
			kind os.FileMode
		}{{anchor, &files.anchor, os.ModeDir}, {parent, &files.parent, os.ModeDir}, {note.Path, &files.target, 0}, {note.LinkPath, &files.link, os.ModeSymlink}}
		for i := range entries {
			if reverse {
				i = len(entries) - 1 - i
			}
			entry := entries[i]
			if removalContextError(ctx) != nil {
				return fail()
			}
			info, err := os.Lstat(entry.path)
			if err != nil || info.Mode().Type() != entry.kind {
				return fail()
			}
			*entry.info = info
		}
		return files, nil
	}
	before, err := capture(false)
	if err != nil || removalContextError(ctx) != nil {
		return fail()
	}
	link, err := os.Readlink(note.LinkPath)
	// Exact absolute bytes only: filepath.Clean can erase a symlink component
	// before ".." and falsely equate a link resolving to a different file.
	// Observation is stricter than native ensureNoteLink's lexical retention;
	// never resolve a fallback target, read contents or repair the native link.
	if err != nil || link != note.Path || removalContextError(ctx) != nil {
		return fail()
	}
	// Recheck leaves before directories so each immediate-parent lookup
	// brackets the link relation and both leaf snapshots inside this read.
	after, err := capture(true)
	if err != nil || !sameStartNoteLink(before, after) || removalContextError(ctx) != nil {
		return fail()
	}
	return after, nil
}

func sameStartNoteLink(a, b startNoteLinkFiles) bool {
	return a.anchor != nil && b.anchor != nil && a.parent != nil && b.parent != nil &&
		a.target != nil && b.target != nil && a.link != nil && b.link != nil &&
		sameStopFile(a.anchor, b.anchor) && sameStopFile(a.parent, b.parent) &&
		sameStopFile(a.target, b.target) && sameStopFile(a.link, b.link)
}
