package workspace

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sort"
	"strings"

	"radar/internal/integration"
	"radar/internal/integration/obsidian"
	"radar/internal/integration/workspace/group"
	"radar/internal/linking"
	"radar/internal/protocol"
)

type Source struct {
	noteAuthor integration.WorkspaceNoteAuthor
}

func NewSource(author integration.WorkspaceNoteAuthor) Source { return Source{noteAuthor: author} }

func (Source) Descriptor() integration.Descriptor {
	return integration.Descriptor{Name: "workspace", Label: "Radar workspace", DisplayOrder: 2, CleanupOrder: 3}
}

func (Source) Local() bool { return true }

func (Source) Status(context.Context, *slog.Logger) integration.StatusResult {
	return integration.StatusResult{Status: protocol.SourceStatus{Name: "workspace", Status: "ok"}, CanRun: true}
}

func (Source) Collect(ctx context.Context, req integration.CollectRequest) integration.CollectResult {
	root, disposable, err := loadAnchorCleanupSettings()
	if err != nil {
		status := protocol.SourceStatus{Name: "workspace", Status: "error", Detail: err.Error()}
		return integration.CollectResult{SourceStatus: &status}
	}
	registry, err := workspacegroup.Load(root)
	if err != nil {
		status := protocol.SourceStatus{Name: "workspace", Status: "error", Detail: err.Error()}
		return integration.CollectResult{SourceStatus: &status}
	}
	observations := make([]integration.Observation, 0, len(registry.Workspaces))
	problems := make([]string, 0)
	for _, group := range registry.Workspaces {
		var noteLinkConflict error
		if group.NotePath != "" {
			refreshed, refreshErr := RefreshWorkspaceNote(root, group)
			switch {
			case refreshErr == nil:
				group = refreshed
			case errors.Is(refreshErr, errWorkspaceNoteLinkOccupied) && refreshed.NotePath == group.NotePath:
				// The registered canonical note was verified. Failing to repair
				// its local view doesn't make the resource inventory incomplete.
				noteLinkConflict = refreshErr
			default:
				problems = append(problems, fmt.Sprintf("%s: %v", group.NotePath, refreshErr))
			}
		}
		if info, statErr := os.Stat(group.Path); statErr != nil || !info.IsDir() {
			problems = append(problems, fmt.Sprintf("%s: workspace anchor is missing", group.Path))
		}
		if group.NotePath != "" {
			if _, statErr := os.Stat(group.NotePath); statErr != nil {
				problems = append(problems, fmt.Sprintf("%s: canonical note is missing", group.NotePath))
			}
		}
		canonical := linking.WorkspaceKey(group.Path)
		ref := protocol.SourceRef{
			ID: "workspace:" + group.ID, EntityID: "workspace:" + group.ID,
			Source: "workspace", SourceLabel: "Radar workspace", Kind: "workspace",
			Role: protocol.SourceRefRoleAuthoritative, Lifecycle: protocol.SourceRefLifecycleWorkspace,
			Authority: protocol.SourceRefAuthorityNone, Title: group.Name, Path: group.Path,
			ProvidesWorkspace: true, WorkspaceEntry: true, WorkspaceID: group.ID, CanonicalKey: canonical,
			LinkingKeys:  linking.Keys(canonical, linking.WorkspaceGroupKey(group.ID), group.TaskLinkingKey, group.NoteLinkingKey),
			Presentation: protocol.SourceRefPresentation{WorkspaceName: group.Name},
			Metadata:     map[string]string{"workspace_id": group.ID},
		}
		if group.Sandbox != nil {
			for _, port := range group.Sandbox.Ports {
				ref.Presentation.PortForwards = append(ref.Presentation.PortForwards, protocol.PortForward{HostPort: port.HostPort, SandboxPort: port.SandboxPort})
			}
		}
		if group.NotePath != "" {
			ref.Metadata["note_path"] = group.NotePath
			ref.WorkspaceAnchorPath = group.NotePath
		}
		if noteLinkConflict != nil {
			ref.Presentation.WorkspaceNoteLinkConflict = true
			ref.CleanupIssues = append(ref.CleanupIssues, noteLinkConflict.Error())
		}
		if _, err := anchorCleanupEntries(root, registry, group, disposable, integration.CleanupSafe); err != nil {
			ref.CleanupIssues = append(ref.CleanupIssues, err.Error())
		}
		for _, member := range group.Members {
			if _, err := os.Lstat(member.Path); os.IsNotExist(err) {
				if _, err := inspectMissingMember(ctx, ExecRunner{}, member); err != nil {
					ref.CleanupIssues = append(ref.CleanupIssues, fmt.Sprintf("%s: %v", member.Path, err))
				}
			}
		}
		observations = append(observations, integration.Observation{Ref: ref})
	}
	status := protocol.SourceStatus{Name: "workspace", Status: "ok", Detail: fmt.Sprintf("%d workspaces", len(observations))}
	complete := true
	if len(problems) > 0 {
		sort.Strings(problems)
		status.Status = "partial"
		status.Detail = strings.Join(problems, "; ")
		complete = false
	}
	return integration.CollectResult{Observations: observations, Complete: complete, SourceStatus: &status}
}

func (Source) PreviewCleanup(ctx context.Context, req integration.CleanupPreviewRequest) ([]protocol.CleanupTarget, error) {
	if req.Mode == integration.CleanupRetire {
		return RuntimeCleanupTargets(req.Task, "workspace")
	}
	root, disposable, err := loadAnchorCleanupSettings()
	if err != nil {
		return nil, err
	}
	registry, err := workspacegroup.Load(root)
	if err != nil {
		return nil, err
	}
	targets := make([]protocol.CleanupTarget, 0)
	for _, ref := range req.Task.SourceRefs {
		if ref.Source != "workspace" || ref.Kind != "workspace" {
			continue
		}
		id := strings.TrimPrefix(ref.ID, "workspace:")
		group, found := workspacegroup.FindByID(registry, id)
		if !found {
			continue
		}
		entries, err := anchorCleanupEntries(root, registry, group, disposable, req.Mode)
		if err != nil {
			return nil, err
		}
		// A vanished member has no files to discard. Forget its targeted Git
		// worktree registration, but retain its branch and all commits.
		for _, member := range group.Members {
			if _, err := os.Lstat(member.Path); os.IsNotExist(err) {
				if _, err := inspectMissingMember(ctx, ExecRunner{}, member); err != nil {
					return nil, err
				}
				targets = append(targets, protocol.CleanupTarget{
					SourceRefID: ref.ID, Source: "workspace", Kind: "missing_member", WorkspaceID: group.ID,
					Path: member.Path, Title: member.Branch, ResourceID: member.Path,
					Presentation: protocol.CleanupPresentation{Singular: "stale worktree registration", Plural: "stale worktree registrations"},
					Description:  "forget missing worktree " + member.Path + " (branch kept)",
				})
			} else if err != nil {
				return nil, err
			} else if req.Mode == integration.CleanupExpired && !slices.ContainsFunc(req.Task.SourceRefs, func(memberRef protocol.SourceRef) bool {
				return memberRef.Source == "git" && memberRef.Kind == "worktree" &&
					memberRef.WorkspaceID == group.ID && sameCleanPath(memberRef.Path, member.Path)
			}) {
				// A partial Git collection must not let runtime targets execute
				// before the anchor discovers that a member was never removed.
				return nil, fmt.Errorf("registered workspace member is missing its Git cleanup reference: %s", member.Path)
			}
		}
		description := "workspace anchor " + group.Path
		if group.Sandbox != nil && group.Sandbox.SharedDirectory != "" {
			description += " and shared temporary files (including screenshots) in " + group.Sandbox.SharedDirectory
		}
		target := protocol.CleanupTarget{
			SourceRefID: ref.ID, Source: "workspace", Kind: "workspace", Title: group.Name, Path: group.Path,
			Presentation: protocol.CleanupPresentation{Singular: "workspace directory", Plural: "workspace directories"},
			Description:  description, ResourceRole: "workspace", ResourceID: group.ID,
			ProvidesWorkspace: true, WorkspaceID: group.ID,
		}
		addDisposableEntriesPreview(&target, entries.disposable)
		addUnknownEntriesPreview(&target, entries.unknown, req.Mode)
		targets = append(targets, target)
	}
	return targets, nil
}

func (s Source) Cleanup(ctx context.Context, req integration.CleanupRequest) (protocol.CleanupTarget, error) {
	return s.cleanupWithRunner(ctx, ExecRunner{}, req)
}

func (s Source) cleanupWithRunner(ctx context.Context, runner Runner, req integration.CleanupRequest) (protocol.CleanupTarget, error) {
	return s.cleanupWithRunnerAndAdmission(ctx, runner, req, nil)
}

func (s Source) cleanupWithRunnerAndAdmission(ctx context.Context, runner Runner, req integration.CleanupRequest, admission *sharedDirectoryCleanupAdmission) (protocol.CleanupTarget, error) {
	return s.cleanupWithFilesystem(ctx, runner, req, admission, (*os.Root).RemoveAll)
}

// Keep filesystem injection local to this call, never a process-wide test hook.
func (s Source) cleanupWithFilesystem(ctx context.Context, runner Runner, req integration.CleanupRequest, admission *sharedDirectoryCleanupAdmission, removeAll func(*os.Root, string) error) (protocol.CleanupTarget, error) {
	return s.cleanupWithFilesystems(ctx, runner, req, admission, removeAll, (*os.Root).RemoveAll)
}

func (Source) cleanupWithFilesystems(ctx context.Context, runner Runner, req integration.CleanupRequest, admission *sharedDirectoryCleanupAdmission, removeAll, removeSharedEntry func(*os.Root, string) error) (protocol.CleanupTarget, error) {
	root, err := DefaultRoot()
	if err != nil {
		return protocol.CleanupTarget{}, err
	}
	if req.Mode == integration.CleanupRetire {
		err := workspacegroup.WithNoteLock(root, func() error {
			_, err := ValidateRuntimeCleanupTarget(root, req.Target)
			return err
		})
		return req.Target, err // Do not alter files, members, branches, notes or registration.
	}
	if req.Target.Kind == "missing_member" {
		err := forgetMissingMember(ctx, runner, root, req.Target)
		return req.Target, err
	}
	removed, err := removeWorkspaceAnchorAdmitted(ctx, runner, root, req.Target, req.Mode, admission, removeAll, removeSharedEntry)
	if err != nil {
		return protocol.CleanupTarget{}, err
	}
	if removed.NotePath != "" && strings.HasPrefix(removed.NoteKey(), "obsidian:task:") {
		if err := obsidian.NewSource().ArchiveCompletedNote(root, removed.NotePath, removed.NoteKey()); err != nil {
			return req.Target, fmt.Errorf("workspace removed, but note archiving failed: %w", err)
		}
	}
	return req.Target, nil
}

var _ integration.Source = Source{}
var _ integration.LocalSource = Source{}
var _ integration.StatusReporter = Source{}
var _ integration.CleanupProvider = Source{}
