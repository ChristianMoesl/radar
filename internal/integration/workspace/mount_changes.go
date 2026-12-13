package workspace

import (
	"fmt"

	"radar/internal/integration/workspace/group"
)

// Only explicit workspace requests are subject to mount approval. Radar also
// reports its own shared directory as a sandbox_mount in the public change list.
type additionalMountDelta struct {
	changes      []WorkspaceChange
	grantsAccess bool
	grantsWrite  bool
}

func (d additionalMountDelta) autoConfirm(configured bool, changes []WorkspaceChange) bool {
	if d.grantsAccess {
		return false
	}
	if len(d.changes) == 0 || configured {
		return configured
	}
	// A pure revocation needs no prompt, including the SBX recreation it
	// entails. Any other work in the same plan still needs its usual approval.
	other := len(changes) - len(d.changes)
	for _, change := range changes {
		if change.Resource == "sandbox" && change.Action == "recreate" {
			other--
		}
	}
	return other == 0
}

func diffAdditionalMounts(current, desired []workspacegroup.SandboxMount, effective []string) additionalMountDelta {
	var delta additionalMountDelta
	remaining := make(map[string]workspacegroup.SandboxMount, len(current))
	for _, mount := range current {
		remaining[mount.Path] = mount
	}
	for _, mount := range desired {
		old, exists := remaining[mount.Path]
		delete(remaining, mount.Path)
		if exists && old.ReadOnly == mount.ReadOnly {
			continue
		}
		mode := "read-only"
		if !mount.ReadOnly {
			mode = "writable"
			delta.grantsWrite = true
		}
		action := "add"
		summary := fmt.Sprintf("mount host directory %q as %s until removed", mount.Path, mode)
		if exists {
			action = "replace"
			summary = fmt.Sprintf("change host directory %q to %s", mount.Path, mode)
		}
		if !exists || !mount.ReadOnly {
			delta.grantsAccess = true
		}
		delta.changes = append(delta.changes, WorkspaceChange{
			Action: action, Resource: "sandbox_mount", Path: mount.Path, ReadOnly: &mount.ReadOnly, Summary: summary,
		})
	}
	// Iterate the normalized slice, not the map: order participates in the plan ID.
	for _, mount := range current {
		if _, removed := remaining[mount.Path]; !removed {
			continue
		}
		summary := fmt.Sprintf("remove sandbox mount %q", mount.Path)
		if mount.ReadOnly && sandboxPathWritable(mount.Path, effective) {
			// Removing a read-only override can expose a writable parent.
			summary += " (becomes writable through a parent mount)"
			delta.grantsAccess, delta.grantsWrite = true, true
		}
		delta.changes = append(delta.changes, WorkspaceChange{
			Action: "remove", Resource: "sandbox_mount", Path: mount.Path, ReadOnly: &mount.ReadOnly, Summary: summary,
		})
	}
	return delta
}
