package state

import (
	"slices"

	"radar/internal/protocol"
)

// applyLinkFallbacks tries alternatives only for unowned, conflict-blocked
// refs. Evaluate replacements as a batch before changing any record ownership;
// neither provider order nor the order of the saved records breaks ties.
func applyLinkFallbacks(state *persistedState, owners map[string][]string, blocked map[string]bool) bool {
	if len(blocked) == 0 {
		for i := range state.SourceRefs {
			state.SourceRefs[i].Snapshot.FallbackLinkBlocked = false
		}
		return false
	}
	counts := map[string]int{}
	targets := map[string]SourceRefRecord{}
	bound := map[string]bool{}
	for _, record := range state.SourceRefs {
		ref := record.Snapshot
		if !authoritativeRef(ref) {
			continue
		}
		counts[record.TaskRecordID]++
		if record.Active && ref.Lifecycle == protocol.SourceRefLifecycleWorkItem {
			targets[ref.ID] = record
		}
		if ref.Authored {
			for _, binding := range ref.Bindings {
				bound[binding.LinkingKey()] = true
			}
		}
	}
	type proposal struct {
		index        int
		original     []string
		targetRecord string
	}
	var proposals []proposal
	for i := range state.SourceRefs {
		record := &state.SourceRefs[i]
		ref := &record.Snapshot
		if !record.Active || ref.FallbackLinkTarget == "" || ref.FallbackLinkApplied {
			continue
		}
		ref.FallbackLinkBlocked = blocked[record.TaskRecordID]
		if !ref.FallbackLinkBlocked || counts[record.TaskRecordID] != 1 || len(owners[record.TaskRecordID]) != 0 || bound[ref.Binding().LinkingKey()] || !authoritativeRef(*ref) {
			continue
		}
		target, ok := targets[ref.FallbackLinkTarget]
		if !ok || target.TaskRecordID == "" || target.TaskRecordID == record.TaskRecordID {
			continue
		}
		proposals = append(proposals, proposal{i, ref.LinkingKeys, target.TaskRecordID})
		// PR identity and explicit-binding identity survive. The inferred
		// ticket and exact repo/branch keys don't participate in the trial.
		ref.LinkingKeys = []string{ref.ID, target.Snapshot.Binding().LinkingKey()}
	}
	for len(proposals) > 0 {
		// Canonical records from prior versions may still have the rejected
		// branch mark as an alias. Trial the same exact aliases we'd commit.
		aliases := make(map[string]string, len(proposals))
		for _, p := range proposals {
			record := state.SourceRefs[p.index]
			aliases[record.TaskRecordID] = record.ID
		}
		conflicts := fallbackConflicts(*state, owners, aliases)
		accepted := proposals[:0]
		for _, p := range proposals {
			record := &state.SourceRefs[p.index]
			if conflicts[record.TaskRecordID] || conflicts[p.targetRecord] {
				record.Snapshot.LinkingKeys = p.original
			} else {
				accepted = append(accepted, p)
			}
		}
		if len(accepted) == len(proposals) {
			for _, p := range accepted {
				record := &state.SourceRefs[p.index]
				record.Snapshot.FallbackLinkApplied = true
				record.Snapshot.FallbackLinkBlocked = false
				if task := recordByID(state.Records, record.TaskRecordID); task != nil {
					task.CanonicalKey = aliases[record.TaskRecordID]
				}
			}
			return true
		}
		// Restoring rejected primary keys can affect another proposal's
		// component. Requalify the survivors before committing any of them.
		proposals = accepted
	}
	return false
}

// Qualify the entire proposed component, including the additional historical
// workspace and canonical paths the normal reducer considers after direct joins.
func fallbackConflicts(state persistedState, owners map[string][]string, aliases map[string]string) map[string]bool {
	groups := historicalWorkspaceBranchGroups(state.SourceRefs)
	canonical := map[string][]string{}
	for _, record := range state.Records {
		key := record.CanonicalKey
		if alias := aliases[record.ID]; alias != "" {
			key = alias
		}
		if key != "" {
			canonical[key] = append(canonical[key], record.ID)
		}
	}
	for _, ids := range canonical {
		if len(ids) > 1 {
			groups = append(groups, ids)
		}
	}
	for _, group := range sourceRefLinkGroups(state.SourceRefs) {
		groups = append(groups, uniqueTaskRecordIDs(group))
	}
	blocked := map[string]bool{}
	for len(groups) > 0 {
		group := groups[0]
		groups = groups[1:]
		for i := 0; i < len(groups); {
			if matchesAnyString(group, groups[i]) {
				group = mergeStringSet(group, groups[i])
				groups = slices.Delete(groups, i, i+1)
				i = 0
			} else {
				i++
			}
		}
		if len(combinedAuthoredIdentities(owners, group)) > 1 {
			for _, id := range group {
				blocked[id] = true
			}
		}
	}
	return blocked
}
