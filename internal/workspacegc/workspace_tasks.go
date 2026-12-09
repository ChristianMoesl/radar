package workspacegc

import (
	"path/filepath"
	"strings"

	"radar/internal/state"
)

// A registered bundle has one task whose lifecycle is verified at admission.
// A different task linked by native workspace ID, anchor path or a path inside
// the anchor makes that ownership ambiguous. Retained links still count: a
// secondary task can lose its live workspace ref when the terminal is retired.
type workspaceTaskLinks struct {
	byID   taskByWorkspaceKey
	byPath taskByWorkspaceKey
}

// An absent key has no evidence; a present empty value has multiple owners.
type taskByWorkspaceKey map[string]string

func (links taskByWorkspaceKey) add(key, task string) {
	if prior, exists := links[key]; exists && prior != task {
		links[key] = ""
	} else {
		links[key] = task
	}
}

func indexWorkspaceTaskLinks(refs []state.SourceRefRecord) workspaceTaskLinks {
	links := workspaceTaskLinks{byID: taskByWorkspaceKey{}, byPath: taskByWorkspaceKey{}}
	for _, retained := range refs {
		task, ref := retained.TaskRecordID, retained.Snapshot
		if task == "" {
			continue
		}
		if id := strings.TrimSpace(ref.WorkspaceID); id != "" {
			links.byID.add(id, task)
		}
		for _, path := range []string{ref.Path, ref.Metadata["workspace_path"]} {
			if !filepath.IsAbs(path) {
				continue
			}
			for path = filepath.Clean(path); ; path = filepath.Dir(path) {
				links.byPath.add(path, task)
				if filepath.Dir(path) == path {
					break
				}
			}
		}
	}
	return links
}

func (links workspaceTaskLinks) conflicts(id, path, task string) bool {
	idOwner, haveID := links.byID[id]
	pathOwner, havePath := links.byPath[path]
	return (haveID && idOwner != task) || (havePath && pathOwner != task)
}
