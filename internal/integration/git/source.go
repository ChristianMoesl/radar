package git

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"radar/internal/agentservice"
	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/integration/workspace"
	"radar/internal/integration/workspace/group"
	"radar/internal/operationlock"
	"radar/internal/pathdisplay"
	"radar/internal/phasetiming"
	"radar/internal/protocol"
)

type Source struct {
	observations *observationFetchCache
}

func NewSource() Source {
	return Source{observations: newObservationFetchCache()}
}

func (Source) Descriptor() integration.Descriptor {
	return integration.Descriptor{Name: "git", Label: "Git", DisplayOrder: 2, CleanupOrder: 2}
}

func (Source) Local() bool {
	return true
}

func (Source) Status(ctx context.Context, logger *slog.Logger) integration.StatusResult {
	if _, err := exec.LookPath("git"); err != nil {
		return integration.OptionalStatus("git", nil, "git not found")
	}
	return integration.StatusResult{
		Status: protocol.SourceStatus{Name: "git", Status: "ok"},
		CanRun: true,
	}
}

func (s Source) Collect(ctx context.Context, req integration.CollectRequest) integration.CollectResult {
	source_refs, status := FetchWorktrees(ctx, req.Logger, req.LinkingMarks)
	s.collectCleanupIssues(ctx, source_refs)
	if status.Status == "error" {
		req.Logger.Warn("git worktree collection failed", "detail", status.Detail)
		return integration.CollectResult{Observations: integration.ObserveRefs(source_refs, integration.SignalInProgress), SourceStatus: &status}
	}
	return integration.CollectResult{Observations: integration.ObserveRefs(source_refs, integration.SignalInProgress), Complete: status.Status == "ok", SourceStatus: &status}
}

func (Source) PreviewCleanup(ctx context.Context, req integration.CleanupPreviewRequest) ([]protocol.CleanupTarget, error) {
	return previewCleanup(ctx, req, workspace.ExecRunner{})
}

func previewCleanup(ctx context.Context, req integration.CleanupPreviewRequest, runner workspace.Runner) ([]protocol.CleanupTarget, error) {
	if req.Mode == integration.CleanupRetire {
		return nil, nil // Runtime retirement never inspects or removes local Git data.
	}
	verification := workspace.NewBranchVerificationPhase(runner)
	targets := make([]protocol.CleanupTarget, 0)
	root, err := workspace.DefaultRoot()
	if err != nil {
		return nil, err
	}
	registry, err := workspacegroup.Load(root)
	if err != nil {
		return nil, err
	}
	for _, ref := range req.Task.SourceRefs {
		if ref.Source != "git" || ref.Kind != "worktree" || ref.Path == "" {
			continue
		}
		if _, err := os.Stat(ref.Path); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		mainWorkingTree, err := mainWorkingTree(ctx, ref.Path)
		if err != nil {
			return nil, err
		}
		if mainWorkingTree {
			if _, managed := workspacegroup.FindMemberByPath(registry, ref.Path); managed {
				return nil, fmt.Errorf("managed workspace member points at a main repository checkout; repair its registration: %s", ref.Path)
			}
			continue // Protected primary checkouts are kept, not cleanup issues.
		}
		status, err := gitOutput(ctx, ref.Path, "status", "--porcelain")
		if err != nil && (req.Mode != integration.CleanupConfirmed || ctx.Err() != nil) {
			return nil, fmt.Errorf("inspect worktree status %s: %w", ref.Path, err)
		}
		target := protocol.CleanupTarget{
			SourceRefID: ref.ID, Source: "git", Kind: "worktree", Title: ref.Title,
			Presentation: protocol.CleanupPresentation{
				Singular: "worktree", Plural: "worktrees", Label: filepath.Base(ref.Repo), Detail: ref.Branch,
			},
			ResourceRole: "workspace", ResourceID: ref.Path, Path: ref.Path, Branch: ref.Branch,
			ProvidesWorkspace: ref.ProvidesWorkspace, WorkspaceID: strings.TrimSpace(ref.WorkspaceID),
		}
		if err != nil {
			target.Safety = append(target.Safety, protocol.CleanupSafety{
				Kind: "safety_check_unavailable", BlocksAutomatic: true,
				Message: fmt.Sprintf("worktree status could not be inspected for %s: %v; confirmed cleanup will discard any local changes", ref.Path, err),
			})
		} else if strings.TrimSpace(status) != "" {
			target.Safety = append(target.Safety, protocol.CleanupSafety{
				Kind: "local_changes", Message: "uncommitted changes will be discarded", BlocksAutomatic: true, Expires: true,
			})
		}
		if member, managed := workspacegroup.FindMemberByPath(registry, ref.Path); managed {
			if err := validateCleanupMember(ctx, root, member); err != nil {
				return nil, err
			}
			group, _ := workspacegroup.FindByMemberPath(registry, ref.Path)
			target.WorkspaceID = group.ID
			target.Operation = map[string]string{"repository": member.Repository}
			target.Presentation.Label = filepath.Base(member.Repository)
			target.Presentation.Detail = member.Branch
			removal, err := workspace.PlanManagedWorktreeRemoval(ctx, runner, member)
			if err != nil {
				return nil, err
			}
			target.Branch = member.Branch
			if removal.DeleteBranch {
				target.Operation["delete_branch"] = member.Branch
				target.Safety = append(target.Safety, protocol.CleanupSafety{
					Kind: "deletes_local_data", Summary: "deletes local branch", Message: "deletes local branch " + member.Branch,
				})
				// Once expired, remote publication cannot affect the decision. Do
				// not let a remote outage postpone the local-only expiry operation.
				published, publicationErr := true, error(nil)
				if req.Mode != integration.CleanupExpired {
					published, publicationErr = verification.PublishedOrMerged(ctx, member.Repository, member.Branch)
				}
				if publicationErr != nil {
					target.Safety = append(target.Safety, protocol.CleanupSafety{
						Kind: "safety_check_unavailable", Message: "branch publication or merge could not be verified", BlocksAutomatic: true, Expires: true,
					})
				} else if !published {
					target.Safety = append(target.Safety, protocol.CleanupSafety{
						Kind: "unpublished_data", Message: "local branch has commits not verified as published or merged", BlocksAutomatic: true, Expires: true,
					})
				}
			}
		}
		if target.Presentation.Label == "." || target.Presentation.Label == "" {
			commonDir, err := gitOutput(ctx, ref.Path, "rev-parse", "--path-format=absolute", "--git-common-dir")
			if err != nil {
				return nil, err
			}
			commonDir = strings.TrimSpace(commonDir)
			target.Presentation.Label = filepath.Base(commonDir)
			if target.Presentation.Label == ".git" {
				target.Presentation.Label = filepath.Base(filepath.Dir(commonDir))
			}
		}
		if target.Branch == "" {
			target.Presentation.Detail = "detached HEAD"
		} else if target.Operation["delete_branch"] == "" {
			target.Presentation.Detail += " (branch kept)"
		}
		target.Description = cleanupDescription(target)
		targets = append(targets, target)
	}
	return targets, nil
}

func cleanupDescription(target protocol.CleanupTarget) string {
	description := "worktree " + pathdisplay.HomeRelative(target.Path)
	details := make([]string, 0, len(target.Safety))
	for _, safety := range target.Safety {
		detail := safety.Message
		if safety.Kind == "local_changes" {
			detail = "dirty; " + detail
		}
		details = append(details, detail)
	}
	if len(details) > 0 {
		description += " (" + strings.Join(details, "; ") + ")"
	}
	return description
}

func (s Source) Cleanup(ctx context.Context, req integration.CleanupRequest) (protocol.CleanupTarget, error) {
	return s.cleanupWithMemberScan(ctx, req, func(scan func() error) error { return scan() })
}

func (Source) cleanupWithMemberScan(ctx context.Context, req integration.CleanupRequest, scan func(func() error) error) (protocol.CleanupTarget, error) {
	if req.Mode == integration.CleanupRetire {
		return protocol.CleanupTarget{}, fmt.Errorf("runtime retirement cannot remove Git resources")
	}
	root, err := workspace.DefaultRoot()
	if err != nil {
		return protocol.CleanupTarget{}, err
	}
	registry, err := workspacegroup.Load(root)
	if err != nil {
		return protocol.CleanupTarget{}, err
	}
	// Creation exposes a worktree before publishing its member record. Paths
	// inside an anchor must wait for that operation too, not bypass it as standalone.
	group, managed := workspacegroup.FindByContainingPath(registry, req.Target.Path)
	_, wasMember := workspacegroup.FindMemberByPath(registry, req.Target.Path)
	if !managed {
		if req.Mode == integration.CleanupExpired || req.Target.WorkspaceID != "" {
			return protocol.CleanupTarget{}, fmt.Errorf("workspace expiry requires a registered worktree")
		}
		// Standalone worktrees do not participate in workspace mutation locking
		// or update a registration that may have appeared during removal.
		if _, err := workspace.RemoveWorktree(ctx, workspace.ExecRunner{}, req.Target.Path, req.Mode); err != nil {
			return protocol.CleanupTarget{}, err
		}
		return req.Target, nil
	}
	releaseOperation, err := operationlock.Acquire(false)
	if err != nil {
		return protocol.CleanupTarget{}, err
	}
	defer releaseOperation()
	var releasePaths func()
	defer func() {
		if releasePaths != nil {
			releasePaths()
		}
	}()
	var publication *cleanupPublication
	allowBranchDeletion := req.Target.Operation["delete_branch"] != ""
	var memberProof *cleanupRemoval
	var removal *cleanupRemoval
	var pendingRemoval *cleanupRemoval
	var memberValidation *workspace.MemberCleanupValidation
	defer func() {
		if memberValidation != nil {
			memberValidation.Close()
		}
	}()
	run := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		registry, err := workspacegroup.Load(root)
		if err != nil {
			return err
		}
		current, found := workspacegroup.FindByContainingPath(registry, req.Target.Path)
		if !found || current.ID != group.ID {
			return fmt.Errorf("managed worktree registration changed; preview cleanup again")
		}
		// Check the complete original identity proof before any pending-member
		// fallback. This callback contains no repeated actual Git identity reads.
		if memberProof != nil {
			if err := memberProof.validate(ctx, registry); err != nil {
				return err
			}
		}
		if publication != nil {
			if err := publication.refresh(ctx, root, current); err != nil {
				return err
			}
		}
		if memberValidation != nil {
			if err := memberValidation.Validate(ctx); err != nil {
				return err
			}
		}
		if err := agentservice.CheckWorkspaceRemoval(current.Path); err != nil {
			return err
		}
		if releasePaths == nil {
			releasePaths, err = cleanup.AcquirePaths(ctx, current.Path, req.Target.Path)
			if err != nil {
				return err
			}
		}
		member, found := workspacegroup.FindMemberByPath(registry, req.Target.Path)
		if !found {
			if req.Mode == integration.CleanupExpired {
				return fmt.Errorf("workspace expiry requires a registered worktree")
			}
			if wasMember || req.Target.WorkspaceID != "" {
				return fmt.Errorf("managed worktree registration changed; preview cleanup again")
			}
			// Wait for creation's note transaction before capturing a still-
			// unregistered linked checkout. This grants no member or branch
			// ownership and never permits a registry update or branch deletion.
			pendingRemoval, err = newPendingCleanupRemoval(root, current, req.Target.Path)
			return err
		}
		// A just-created member may be explicitly removed after waiting for
		// its creator, but expiry always needs a pinned registered preview.
		if wasMember || req.Mode == integration.CleanupExpired || req.Target.Operation["repository"] != "" {
			if current.ID != req.Target.WorkspaceID || member.Branch != req.Target.Branch || member.Repository != req.Target.Operation["repository"] {
				return fmt.Errorf("managed worktree registration changed; preview cleanup again")
			}
		}
		if memberProof == nil {
			// Retain actual-owner/member admission, capture filesystem authority in
			// this transaction, then qualify actual Git identity outside the lock.
			memberProof, err = newCleanupRemoval(root, current, member, nil, nil)
			return err
		}
		if req.Mode.DiscardChanges() && memberValidation == nil {
			// Suspend only the read-only traversal. The final transaction must
			// check its complete binding before even considering a fallback.
			memberValidation, err = workspace.PrepareDiscardingWorkspaceMember(root, current.ID, member, req.Mode)
			return err
		}
		// Only the fully prepared registered member leaves this transaction.
		// Pending cleanup above has its own no-publication/no-branch path.
		removal, err = newCleanupRemoval(root, current, member, memberValidation, publication)
		return err
	}
	err = workspacegroup.WithNoteLock(root, run)
	if err == nil && memberProof != nil {
		runner := cleanupRemovalRunner{Runner: cleanupValidationRunner{}, binding: memberProof}
		err = validateCleanupMemberWithRunner(ctx, runner, root, memberProof.member)
		if err == nil && allowBranchDeletion && !req.Mode.DiscardChanges() {
			// These native reads retain the complete original member binding but
			// must not hold the unrelated-workspace note transaction. A conservative
			// keep decision stays binding even if sharing later disappears.
			planner := cleanupRemovalRunner{Runner: workspace.ExecRunner{}, binding: memberProof}
			var plan workspace.ManagedWorktreeRemovalPlan
			plan, err = workspace.PlanManagedWorktreeRemoval(ctx, planner, memberProof.member)
			allowBranchDeletion = err == nil && plan.DeleteBranch
			if err == nil && allowBranchDeletion {
				publication, err = newCleanupPublication(ctx, runner, root, memberProof.owner, memberProof.member)
				if err == nil {
					err = publication.verify(ctx)
				}
			}
		}
		if err == nil {
			err = workspacegroup.WithNoteLock(root, run)
		}
	}
	if err == nil && memberValidation != nil {
		scanDone := phasetiming.Start(ctx, "cleanup_member_scan")
		err = scan(func() error { return memberValidation.Scan(ctx) })
		scanDone()
		if err == nil {
			err = workspacegroup.WithNoteLock(root, run)
		}
	}
	if err == nil && pendingRemoval != nil {
		err = pendingRemoval.executePending(ctx, req.Mode)
	}
	if err == nil && removal != nil {
		// A keep-branch preview stays binding even if sharing ends. Native
		// removal retains its own branch admission and independent observation.
		err = removal.execute(ctx, req.Mode, allowBranchDeletion)
	}
	if err != nil {
		return protocol.CleanupTarget{}, err
	}
	return req.Target, nil
}

func (Source) Current(ctx context.Context, cwd string) (integration.Workspace, bool, error) {
	if strings.TrimSpace(cwd) == "" {
		return integration.Workspace{}, false, nil
	}
	path, err := workspace.ExecRunner{}.Run(ctx, cwd, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return integration.Workspace{}, false, nil
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return integration.Workspace{}, false, nil
	}
	branch, _ := workspace.ExecRunner{}.Run(ctx, path, "git", "branch", "--show-current")
	return integration.Workspace{Repo: path, Path: path, Branch: strings.TrimSpace(branch)}, true, nil
}

func mainWorkingTree(ctx context.Context, path string) (bool, error) {
	gitDir, err := gitOutput(ctx, path, "rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return false, err
	}
	common, err := gitOutput(ctx, path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return false, err
	}
	return cleanPhysicalPath(gitDir) == cleanPhysicalPath(common), nil
}

func cleanPhysicalPath(path string) string {
	path = strings.TrimSpace(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

var _ integration.Source = Source{}
var _ integration.LocalSource = Source{}
var _ integration.StatusReporter = Source{}
var _ integration.CleanupProvider = Source{}
var _ integration.WorkspaceProvider = Source{}
