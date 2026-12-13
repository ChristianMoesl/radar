package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"radar/internal/integration"
	obsidiansettings "radar/internal/integration/obsidian/settings"
	sbxclient "radar/internal/integration/sbx/client"
	sbxsettings "radar/internal/integration/sbx/settings"
	sessionlayout "radar/internal/integration/tmux/layout"
	"radar/internal/integration/workspace/group"
	"radar/internal/operationlock"
	"radar/internal/phasetiming"
	"radar/internal/workspacelease"
)

type ReconcileWorkspaceRequest struct {
	creating                bool
	autoConfirm             bool
	prepareOnly             bool
	SandboxConfig           *sbxsettings.Config             `json:"-"`
	NoteAuthor              integration.WorkspaceNoteAuthor `json:"-"`
	Workspace               string                          `json:"-"`
	WorkspaceRoot           string                          `json:"-"`
	AdditionalSandboxMounts []string                        `json:"-"`
	ExpectedPlanID          string                          `json:"-"`
	ExpectedPlanChangeCount *int                            `json:"-"`
	Revision                string                          `json:"revision"`
	Desired                 DesiredWorkspaceDescription     `json:"desired"`
}

type DesiredWorkspaceDescription struct {
	Note      *DesiredWorkspaceNote      `json:"note"`
	Worktrees []DesiredWorkspaceWorktree `json:"worktrees"`
	Sandbox   *DesiredWorkspaceSandbox   `json:"sandbox"`
}

type DesiredWorkspaceNote = integration.DesiredWorkspaceNote

type DesiredWorkspaceWorktree struct {
	Repository string                          `json:"repository"`
	BranchMode integration.WorkspaceBranchMode `json:"branch_mode"`
	Name       string                          `json:"name,omitempty"`
	Branch     string                          `json:"branch,omitempty"`
	Base       string                          `json:"base,omitempty"`
}

type DesiredWorkspaceSandbox struct {
	AdditionalMounts []DesiredSandboxMount        `json:"additional_mounts"`
	Ports            []workspacegroup.SandboxPort `json:"ports"`
}

type DesiredSandboxMount struct {
	Path     string `json:"path"`
	ReadOnly *bool  `json:"read_only,omitempty"`
}

type WorkspaceChange struct {
	Action      string `json:"action"`
	Resource    string `json:"resource"`
	Summary     string `json:"summary"`
	Repository  string `json:"repository,omitempty"`
	Path        string `json:"path,omitempty"`
	Branch      string `json:"branch,omitempty"`
	HostPort    int    `json:"host_port,omitempty"`
	SandboxPort int    `json:"sandbox_port,omitempty"`
	ReadOnly    *bool  `json:"read_only,omitempty"`
}

type ReconcileWorkspacePlan struct {
	Note                *DesiredWorkspaceNote `json:"note,omitempty"`
	WorkspaceID         string                `json:"workspace_id"`
	WorkspaceName       string                `json:"workspace_name"`
	Revision            string                `json:"revision"`
	NextRevision        string                `json:"next_revision"`
	PlanID              string                `json:"plan_id"`
	AutoConfirm         bool                  `json:"auto_confirm,omitempty"`
	EffectiveMountCount int                   `json:"effective_sandbox_mount_count,omitempty"`
	Changes             []WorkspaceChange     `json:"changes"`
	Warnings            []string              `json:"warnings,omitempty"`

	root         string
	group        workspacegroup.Workspace
	current      workspacegroup.Workspace
	registered   bool
	additions    []reconcileAddition
	removals     []reconcileRemoval
	noteAdded    bool
	create       bool
	prepareOnly  bool
	openExisting bool
	startSession bool
	forkSession  string
	switchClient bool

	grantsMountAccess bool

	// Effective setup is part of the private native plan, not the public digest.
	// Only retained agent startup executes these captured commands; ordinary
	// reconciliation keeps its existing configuration-loading behavior.
	setup                []workspaceStartSetupPolicy
	retainedAgentStartup bool
	startupSandbox       workspaceStartSandboxEvidence
	startupSandboxEffect integration.AgentStartSandboxEffect
	startupPorts         workspaceStartPortEvidence
}

type ReconcileWorkspaceResult struct {
	OK                bool                    `json:"ok"`
	NoteAdded         bool                    `json:"note_added,omitempty"`
	WorkspaceID       string                  `json:"workspace_id"`
	Revision          string                  `json:"revision,omitempty"`
	WorktreesAdded    int                     `json:"worktrees_added"`
	WorktreesRemoved  int                     `json:"worktrees_removed"`
	SandboxReconciled bool                    `json:"sandbox_reconciled"`
	MountsAdded       int                     `json:"mounts_added"`
	MountsRemoved     int                     `json:"mounts_removed"`
	PortsPublished    int                     `json:"ports_published"`
	PortsUnpublished  int                     `json:"ports_unpublished"`
	Retryable         bool                    `json:"retryable,omitempty"`
	ReconfirmRequired bool                    `json:"reconfirm_required,omitempty"`
	Reason            string                  `json:"reason,omitempty"`
	Plan              *ReconcileWorkspacePlan `json:"plan,omitempty"`
	Warning           string                  `json:"warning,omitempty"`
	Error             string                  `json:"error,omitempty"`

	// Retain safe readiness causes for in-process creation callers. The public
	// reconciliation result intentionally reports retryable failures as data.
	readinessErr error
	switchErr    error
	earlySession bool
}

type ReconcileWorkspaceError struct {
	Reason      string `json:"reason"`
	Message     string `json:"error"`
	Repository  string `json:"repository,omitempty"`
	Path        string `json:"path,omitempty"`
	Branch      string `json:"branch,omitempty"`
	ChangeCount int    `json:"change_count,omitempty"`
}

func (e *ReconcileWorkspaceError) Error() string { return e.Message }

func ReconcileWorkspaceErrorDetails(err error) (*ReconcileWorkspaceError, bool) {
	var problem *ReconcileWorkspaceError
	if errors.As(err, &problem) {
		return problem, true
	}
	return nil, false
}

type reconcileAddition struct {
	plan WorktreePlan
}

type reconcileRemoval struct {
	member       workspacegroup.Member
	deleteBranch bool
}

const largeEffectiveMountCount = 20

func PreviewReconcileWorkspace(ctx context.Context, runner Runner, request ReconcileWorkspaceRequest) (ReconcileWorkspacePlan, error) {
	root, _, group, err := resolveWorkspaceGroup(ctx, runner, request.Workspace, request.WorkspaceRoot)
	if err != nil {
		return ReconcileWorkspacePlan{}, err
	}
	return planWorkspace(ctx, runner, root, group, request)
}

func planWorkspace(ctx context.Context, runner Runner, root string, group workspacegroup.Workspace, request ReconcileWorkspaceRequest) (ReconcileWorkspacePlan, error) {
	if group.Sandbox != nil || request.Desired.Sandbox != nil {
		if err := managedClient(runner).Preflight(ctx); err != nil {
			return ReconcileWorkspacePlan{}, err
		}
	}
	return planWorkspaceAfterPreflight(ctx, runner, root, group, request)
}

func planWorkspaceAfterPreflight(ctx context.Context, runner Runner, root string, group workspacegroup.Workspace, request ReconcileWorkspaceRequest) (ReconcileWorkspacePlan, error) {
	observation := observeSandbox(ctx, runner, group)
	actualPorts, incompatiblePorts, err := observation.ports(ctx, runner, group)
	if err != nil {
		return ReconcileWorkspacePlan{}, err
	}
	return planWorkspaceObserved(ctx, runner, root, group, request, observation, actualPorts, incompatiblePorts)
}

func planWorkspaceObserved(ctx context.Context, runner Runner, root string, group workspacegroup.Workspace, request ReconcileWorkspaceRequest, observation sandboxObservation, actualPorts, incompatiblePorts []workspacegroup.SandboxPort) (ReconcileWorkspacePlan, error) {
	verification := NewBranchVerificationPhase(runner)
	registry, err := workspacegroup.Load(root)
	if err != nil {
		return ReconcileWorkspacePlan{}, err
	}
	revision, err := workspaceRevision(group, actualPorts)
	if err != nil {
		return ReconcileWorkspacePlan{}, err
	}
	if strings.TrimSpace(request.Revision) == "" {
		return ReconcileWorkspacePlan{}, fmt.Errorf("workspace revision is required")
	}
	if request.Revision != revision {
		return ReconcileWorkspacePlan{}, &ReconcileWorkspaceError{
			Reason:  "stale_revision",
			Message: fmt.Sprintf("workspace changed since it was inspected: expected revision %s, current revision is %s", request.Revision, revision),
		}
	}
	candidate := group
	if group.Sandbox != nil {
		sandbox := *group.Sandbox
		sandbox.ReadyCommand = append([]string(nil), group.Sandbox.ReadyCommand...)
		candidate.Sandbox = &sandbox
	}
	noteAdded := false
	changes := []WorkspaceChange{}
	if request.Desired.Note != nil {
		desiredNote, err := normalizeDesiredWorkspaceNote(*request.Desired.Note)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		if group.NotePath != "" {
			currentKey := group.NoteKey()
			if !sameCleanPath(group.NotePath, desiredNote.Path) || currentKey != desiredNote.LinkingKey {
				return ReconcileWorkspacePlan{}, fmt.Errorf("workspace note cannot be replaced or detached")
			}
		} else {
			if request.NoteAuthor != nil {
				if err := request.NoteAuthor.ValidateWorkspaceNote(ctx, desiredNote); err != nil {
					return ReconcileWorkspacePlan{}, err
				}
			} else if desiredNote.Create {
				return ReconcileWorkspacePlan{}, fmt.Errorf("note creation is unavailable")
			}
			if err := validateWorkspaceNoteAddition(group.Path, desiredNote); err != nil {
				return ReconcileWorkspacePlan{}, err
			}
			if owner, found := workspacegroup.FindByTaskLinkingKey(registry, desiredNote.LinkingKey); found && owner.ID != group.ID {
				return ReconcileWorkspacePlan{}, fmt.Errorf("note already belongs to workspace %s", owner.Path)
			}
			candidate.NotePath = desiredNote.Path
			candidate.NoteLinkingKey = desiredNote.LinkingKey
			if candidate.NoteLinkingKey == candidate.TaskLinkingKey {
				candidate.NoteLinkingKey = ""
			}
			noteAdded = true
			action := "attach"
			if desiredNote.Create {
				action = fmt.Sprintf("create and attach %q", desiredNote.Title)
			}
			changes = append(changes, WorkspaceChange{Action: "add", Resource: "note", Path: desiredNote.Path, Summary: fmt.Sprintf("%s canonical note %s as notes.md", action, desiredNote.Path)})
		}
	}

	existingByIdentity := make(map[string]workspacegroup.Member, len(group.Members))
	for _, member := range group.Members {
		existingByIdentity[workspaceMemberKey(member.Repository, member.Branch)] = member
	}
	candidate.Members = nil
	additions := []reconcileAddition{}
	desiredIdentities := map[string]bool{}
	plansByPath := map[string]WorktreePlan{}

	for _, desired := range request.Desired.Worktrees {
		switch desired.BranchMode {
		case integration.WorkspaceBranchNew:
			if strings.TrimSpace(desired.Name) == "" || strings.TrimSpace(desired.Base) == "" || (strings.TrimSpace(desired.Branch) != "" && !request.creating) {
				return ReconcileWorkspacePlan{}, fmt.Errorf("new desired worktrees require name and base only")
			}
		case integration.WorkspaceBranchExisting:
			if strings.TrimSpace(desired.Branch) == "" || strings.TrimSpace(desired.Name) != "" || strings.TrimSpace(desired.Base) != "" {
				return ReconcileWorkspacePlan{}, fmt.Errorf("existing desired worktrees require branch only")
			}
		default:
			return ReconcileWorkspacePlan{}, fmt.Errorf("desired worktree branch mode must be new or existing")
		}
		repository, err := filepath.Abs(strings.TrimSpace(desired.Repository))
		if err != nil || strings.TrimSpace(desired.Repository) == "" {
			return ReconcileWorkspacePlan{}, fmt.Errorf("every desired worktree requires an absolute repository path")
		}
		repository = filepath.Clean(repository)
		branch := normalizeExistingBranch(desired.Branch)
		if desired.BranchMode == integration.WorkspaceBranchNew && branch == "" {
			branch = BranchName(desired.Name)
		}
		identity := workspaceMemberKey(repository, branch)
		if desiredIdentities[identity] {
			return ReconcileWorkspacePlan{}, &ReconcileWorkspaceError{
				Reason: "duplicate_member", Repository: repository, Branch: branch,
				Message: fmt.Sprintf("repository %s branch %q appears more than once in desired worktrees", repository, branch),
			}
		}
		desiredIdentities[identity] = true

		if member, ok := existingByIdentity[identity]; ok {
			if desired.BranchMode != integration.WorkspaceBranchExisting {
				return ReconcileWorkspacePlan{}, fmt.Errorf("repository %s branch %q already belongs to the workspace; use existing branch mode", repository, branch)
			}
			candidate.Members = append(candidate.Members, member)
			continue
		}

		destination := filepath.Join(group.Path, WorktreeDirectoryName(repository, branch))
		plan, err := PlanWorktree(ctx, runner, WorktreeOptions{
			Repo: repository, BranchMode: desired.BranchMode, Name: desired.Name,
			Branch: desired.Branch, Base: desired.Base, Path: destination,
			WorkspaceRoot: group.Path, AllowExisting: true,
		})
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		if owner, found := workspacegroup.FindByMemberPath(registry, plan.Path); found && owner.ID != group.ID {
			return ReconcileWorkspacePlan{}, fmt.Errorf("repository %s branch %q already belongs to Radar workspace %q", plan.Repo, plan.Branch, owner.Name)
		}
		for _, member := range candidate.Members {
			if sameCleanPath(member.Path, plan.Path) {
				return ReconcileWorkspacePlan{}, fmt.Errorf("repository basename/path collision at %s", plan.Path)
			}
		}
		member := workspacegroup.Member{Repository: plan.Repo, Path: plan.Path, Branch: plan.Branch}
		candidate.Members = append(candidate.Members, member)
		additions = append(additions, reconcileAddition{plan: plan})
		plansByPath[pathKey(plan.Path)] = plan
	}

	removals := []reconcileRemoval{}
	removalWarnings := []string{}
	for _, member := range group.Members {
		if desiredIdentities[workspaceMemberKey(member.Repository, member.Branch)] {
			continue
		}
		changeCount, statusErr := worktreeChangeCount(ctx, runner, member.Path)
		if statusErr != nil {
			return ReconcileWorkspacePlan{}, statusErr
		}
		if changeCount > 0 {
			return ReconcileWorkspacePlan{}, &ReconcileWorkspaceError{
				Reason: "dirty_removal", Repository: member.Repository, Path: member.Path, Branch: member.Branch, ChangeCount: changeCount,
				Message: fmt.Sprintf("cannot remove dirty workspace member %s (%d changed entries); to retain it, include repository %s and branch %q unchanged in desired.worktrees; to remove it, commit, stash, or discard its changes, then inspect the workspace again", member.Path, changeCount, member.Repository, member.Branch),
			}
		}
		removal, err := PlanManagedWorktreeRemoval(ctx, runner, member)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		if removal.DeleteBranch {
			published, publicationErr := verification.PublishedOrMerged(ctx, member.Repository, member.Branch)
			switch {
			case publicationErr != nil:
				removalWarnings = append(removalWarnings, fmt.Sprintf("origin could not be refreshed for %s; removing the worktree will delete local branch %q without verifying that its commits exist remotely", member.Repository, member.Branch))
			case !published:
				removalWarnings = append(removalWarnings, fmt.Sprintf("local branch %q has commits not found on a remote-tracking branch; removing the worktree will delete them", member.Branch))
			}
		}
		removals = append(removals, reconcileRemoval{member: member, deleteBranch: removal.DeleteBranch})
	}

	attaching := group.Sandbox == nil && request.Desired.Sandbox != nil
	if attaching {
		if candidate.NotePath == "" {
			return ReconcileWorkspacePlan{}, fmt.Errorf("attach a canonical note before attaching SBX")
		}
		if request.Desired.Note == nil || !request.Desired.Note.Create {
			info, err := os.Stat(candidate.NotePath)
			if err != nil || !info.Mode().IsRegular() {
				return ReconcileWorkspacePlan{}, fmt.Errorf("canonical task note must be an accessible regular file: %s", candidate.NotePath)
			}
		}
		cfg := sbxsettings.Default()
		if request.SandboxConfig != nil {
			cfg = *request.SandboxConfig
		}
		sbxsettings.ApplyDefaults(&cfg)
		if err := sbxsettings.ValidateReadyCommand(cfg.ReadyCommand); err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		envFile, err := resolveSandboxEnvFile(cfg.EnvFile)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		name := SandboxName("workspace", WorktreeName(group.Name)+"-"+workspacegroup.ID(group.Path)[:8])
		for _, other := range registry.Workspaces {
			if other.ID != group.ID && other.Sandbox != nil && other.Sandbox.Name == name {
				return ReconcileWorkspacePlan{}, fmt.Errorf("sandbox name %s is already owned by another workspace", name)
			}
		}
		observation.actual, observation.found, observation.err = findSandbox(ctx, runner, group.Path, name)
		if found, err := observation.found, observation.err; err != nil {
			return ReconcileWorkspacePlan{}, err
		} else if found {
			return ReconcileWorkspacePlan{}, fmt.Errorf("sandbox name %s is already occupied; refusing to adopt or remove it", name)
		}
		candidate.Sandbox = &workspacegroup.Sandbox{Name: name, Agent: cfg.Kit.Name, KitPath: ExpandPath(cfg.Kit.Path), EnvFile: envFile, ReadyCommand: append([]string(nil), cfg.ReadyCommand...)}
		changes = append(changes, WorkspaceChange{Action: "attach", Resource: "sandbox", Summary: fmt.Sprintf("attach SBX sandbox %s using kit %s", name, cfg.Kit.Name)})
	}
	if group.Sandbox != nil && request.Desired.Sandbox == nil {
		return ReconcileWorkspacePlan{}, fmt.Errorf("sandbox attachment cannot be changed through workspace reconciliation")
	}

	for _, addition := range additions {
		changes = append(changes, WorkspaceChange{
			Action: "add", Resource: "worktree", Repository: addition.plan.Repo,
			Path: addition.plan.Path, Branch: addition.plan.Branch,
			Summary: fmt.Sprintf("add worktree %s on %s", addition.plan.Path, addition.plan.Branch),
		})
	}
	for _, removal := range removals {
		summary := fmt.Sprintf("remove clean worktree %s and local branch %s", removal.member.Path, removal.member.Branch)
		if !removal.deleteBranch {
			summary = fmt.Sprintf("remove clean worktree %s and preserve protected branch %s", removal.member.Path, removal.member.Branch)
		}
		changes = append(changes, WorkspaceChange{
			Action: "remove", Resource: "worktree", Repository: removal.member.Repository,
			Path: removal.member.Path, Branch: removal.member.Branch, Summary: summary,
		})
	}

	recreateSandbox := false
	var mountDelta additionalMountDelta
	effectiveMountCount := 0
	if candidate.Sandbox != nil {
		if candidate.Sandbox.SharedDirectory == "" {
			path, err := newSharedDirectory(candidate.Path)
			if err != nil {
				return ReconcileWorkspacePlan{}, err
			}
			candidate.Sandbox.SharedDirectory = path
			readOnly := false
			changes = append(changes, WorkspaceChange{Action: "add", Resource: "sandbox_mount", Path: path, ReadOnly: &readOnly, Summary: fmt.Sprintf("create private shared directory %s and mount it read/write for clipboard images and screenshots", path)})
		}
		desiredAdditionalMounts, err := normalizeDesiredSandboxMounts(request.Desired.Sandbox.AdditionalMounts)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		var oldMounts []workspacegroup.SandboxMount
		if group.Sandbox != nil {
			oldMounts = group.Sandbox.AdditionalMounts
		}
		currentAdditionalMounts, err := normalizeSandboxMounts(oldMounts)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		candidate.Sandbox.AdditionalMounts = desiredAdditionalMounts
		desiredPorts, err := normalizeSandboxPorts(request.Desired.Sandbox.Ports)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		candidate.Sandbox.Ports = desiredPorts
		mounts, err := desiredReconciledSandboxMounts(ctx, runner, candidate, plansByPath, request.AdditionalSandboxMounts, desiredAdditionalMounts)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		candidate.Sandbox.Mounts = mounts
		effectiveMountCount = len(mounts)
		if observation.err != nil {
			return ReconcileWorkspacePlan{}, observation.err
		}
		recreateSandbox = !observation.found || !sameMountSet(mounts, sandboxWorkspaceMounts(observation.actual))
		mountDelta = diffAdditionalMounts(currentAdditionalMounts, desiredAdditionalMounts, mounts)
		changes = append(changes, mountDelta.changes...)
		if recreateSandbox && !attaching {
			changes = append(changes, WorkspaceChange{Action: "recreate", Resource: "sandbox", Summary: fmt.Sprintf("recreate SBX sandbox %s with %d effective mounts", candidate.Sandbox.Name, effectiveMountCount)})
		}
		for _, port := range portDifference(desiredPorts, actualPorts) {
			changes = append(changes, WorkspaceChange{Action: "add", Resource: "sandbox_port", HostPort: port.HostPort, SandboxPort: port.SandboxPort, Summary: fmt.Sprintf("expose IPv4 localhost:%d to sandbox port %d", port.HostPort, port.SandboxPort)})
		}
		for _, port := range portDifference(actualPorts, desiredPorts) {
			changes = append(changes, WorkspaceChange{Action: "remove", Resource: "sandbox_port", HostPort: port.HostPort, SandboxPort: port.SandboxPort, Summary: fmt.Sprintf("remove localhost:%d exposure for sandbox port %d", port.HostPort, port.SandboxPort)})
		}
		incompatibleSet := portSet(incompatiblePorts)
		actualSet := portSet(actualPorts)
		for _, port := range desiredPorts {
			if incompatibleSet[portKey(port)] && actualSet[portKey(port)] {
				changes = append(changes, WorkspaceChange{Action: "replace", Resource: "sandbox_port", HostPort: port.HostPort, SandboxPort: port.SandboxPort, Summary: fmt.Sprintf("restrict localhost:%d exposure for sandbox port %d to IPv4", port.HostPort, port.SandboxPort)})
			}
		}
	}

	startSession := false
	sessionChecked := false
	setup := make([]workspaceStartSetupPolicy, 0, len(candidate.Members))
	for _, member := range candidate.Members {
		if member.SetupScheduled {
			continue
		}
		config, err := loadRepoConfig(member.Repository)
		if err != nil {
			return ReconcileWorkspacePlan{}, err
		}
		setup = append(setup, workspaceStartSetupPolicy{Repository: member.Repository, Path: member.Path, Commands: append([]string(nil), config.Setup...)})
		if len(config.Setup) == 0 {
			continue
		}
		changes = append(changes, WorkspaceChange{Action: "setup", Resource: "worktree", Path: member.Path, Summary: "run repository setup for " + member.Path})
		if group.SessionName != "" && !request.creating && !request.prepareOnly && !sessionChecked {
			sessionChecked = true
			if _, err := runner.Run(ctx, group.Path, "tmux", "has-session", "-t", group.SessionName); err != nil {
				startSession = true
			}
		}
	}
	if startSession {
		changes = append(changes, WorkspaceChange{Action: "open", Resource: "session", Summary: "start workspace session for repository setup"})
	}
	// Capture the prospective runtime effect at the original native planning
	// observation, not later inspection or a generic public change summary.
	sandboxEffect := integration.AgentStartSandboxNone
	if candidate.Sandbox != nil {
		switch {
		case recreateSandbox && observation.found:
			sandboxEffect = integration.AgentStartSandboxRecreate
		case recreateSandbox:
			sandboxEffect = integration.AgentStartSandboxCreate
		case observation.actual.Status == "stopped":
			sandboxEffect = integration.AgentStartSandboxResume
		case observation.actual.Status == "running":
			sandboxEffect = integration.AgentStartSandboxRetain
		default:
			sandboxEffect = "" // Unknown remains unavailable to retained startup.
		}
	}
	nextRevision, err := workspaceRevision(candidate, sandboxPorts(candidate))
	if err != nil {
		return ReconcileWorkspacePlan{}, err
	}
	warnings := append([]string(nil), removalWarnings...)
	if noteAdded {
		warnings = append(warnings, "The canonical note is retained on workspace cleanup and cannot be detached through workspace controls.")
	}
	if recreateSandbox && !attaching {
		warnings = append(warnings, "recreating the sandbox interrupts processes running inside it and discards private VM state")
		if effectiveMountCount >= largeEffectiveMountCount {
			warnings = append(warnings, fmt.Sprintf("the sandbox will use %d effective mounts; unusually large mount sets may make SBX recreation less reliable", effectiveMountCount))
		}
	}
	if mountDelta.grantsWrite {
		warnings = append(warnings, "a writable sandbox mount grants the sandbox write access to that host directory")
	}
	autoConfirm := mountDelta.autoConfirm(request.autoConfirm, changes)
	identity := fmt.Sprintf("%s\x00%s\x00%s\x00auto_confirm=%t", revision, nextRevision, plannedSandboxMounts(candidate), autoConfirm)
	planID, err := workspacePlanID(identity, changes, warnings)
	if err != nil {
		return ReconcileWorkspacePlan{}, err
	}
	_, registered := workspacegroup.FindByID(registry, group.ID)
	return ReconcileWorkspacePlan{
		WorkspaceID: group.ID, WorkspaceName: group.Name, Revision: revision,
		NextRevision: nextRevision, PlanID: planID, EffectiveMountCount: effectiveMountCount,
		Changes: changes, Warnings: warnings, AutoConfirm: autoConfirm, grantsMountAccess: mountDelta.grantsAccess,
		root: root, group: candidate, current: group, registered: registered, additions: additions, removals: removals, noteAdded: noteAdded, startSession: startSession, prepareOnly: request.prepareOnly, setup: setup,
		startupSandbox:       workspaceStartSandboxEvidence{Present: observation.found, ID: observation.actual.ID, Status: observation.actual.Status},
		startupSandboxEffect: sandboxEffect,
		startupPorts:         captureWorkspaceStartPorts(observation),
	}, nil
}

func ApplyReconcileWorkspace(ctx context.Context, runner Runner, logger *slog.Logger, request ReconcileWorkspaceRequest) (ReconcileWorkspaceResult, error) {
	ctx = phasetiming.WithLogger(ctx, logger)
	defer phasetiming.Start(ctx, "workspace_apply")()
	operationLockDone := phasetiming.Start(ctx, "operation_lock_wait")
	release, lockErr := operationlock.Acquire(false)
	operationLockDone()
	if lockErr != nil {
		return ReconcileWorkspaceResult{}, lockErr
	}
	defer release()
	root, err := workspaceRoot(request.WorkspaceRoot)
	if err != nil {
		return ReconcileWorkspaceResult{}, err
	}
	var result ReconcileWorkspaceResult
	noteLockDone := phasetiming.Start(ctx, "note_lock_wait")
	defer noteLockDone()
	err = workspacegroup.WithNoteLock(root, func() error {
		noteLockDone()
		var err error
		result, err = applyReconcileWorkspace(ctx, runner, logger, request)
		return err
	})
	return result, err
}

func applyReconcileWorkspace(ctx context.Context, runner Runner, logger *slog.Logger, request ReconcileWorkspaceRequest) (ReconcileWorkspaceResult, error) {
	planningDone := phasetiming.Start(ctx, "workspace_planning")
	plan, err := PreviewReconcileWorkspace(ctx, runner, request)
	planningDone()
	if err != nil {
		logReconciliationFailure(logger, request.Workspace, "plan", ReconcileWorkspaceResult{}, err)
		return ReconcileWorkspaceResult{}, err
	}
	if plan.grantsMountAccess && request.ExpectedPlanID == "" {
		return ReconcileWorkspaceResult{}, fmt.Errorf("granting sandbox access to a host directory requires explicit approval: preview the request and pass the approved plan ID with --plan")
	}
	if request.ExpectedPlanID != "" && request.ExpectedPlanID != plan.PlanID {
		result := ReconcileWorkspaceResult{
			WorkspaceID: plan.WorkspaceID, ReconfirmRequired: true, Reason: "plan_changed",
			Plan: &plan, Error: "workspace reconciliation plan changed after confirmation",
		}
		if logger != nil {
			attributes := []any{
				"workspace_id", plan.WorkspaceID, "expected_plan_id", request.ExpectedPlanID,
				"actual_plan_id", plan.PlanID, "new_change_count", len(plan.Changes),
			}
			if request.ExpectedPlanChangeCount != nil {
				attributes = append(attributes, "old_change_count", *request.ExpectedPlanChangeCount)
			}
			logger.Warn("workspace reconciliation requires reconfirmation", attributes...)
		}
		return result, nil
	}
	release, err := acquireWorkspaceLeases(ctx, plan.current, plan.group)
	if err != nil {
		return ReconcileWorkspaceResult{WorkspaceID: plan.WorkspaceID}, err
	}
	defer release()
	if err := validatePlanRegistration(ctx, plan); err != nil {
		return ReconcileWorkspaceResult{WorkspaceID: plan.WorkspaceID}, err
	}
	session := newWorkspaceSession(plan.group.SessionName)
	defer session.close()
	return applyWorkspacePlan(ctx, runner, logger, request, plan, session)
}

func applyWorkspacePlan(ctx context.Context, runner Runner, logger *slog.Logger, request ReconcileWorkspaceRequest, plan ReconcileWorkspacePlan, session *workspaceSession) (ReconcileWorkspaceResult, error) {
	result := ReconcileWorkspaceResult{WorkspaceID: plan.WorkspaceID}
	if plan.group.Sandbox != nil {
		if err := sbxsettings.ValidateReadyCommand(plan.group.Sandbox.ReadyCommand); err != nil {
			return result, err
		}
	}
	updateRegistry, err := workspacePlanRegistryUpdater(ctx, plan)
	if err != nil {
		return result, err
	}
	if !plan.prepareOnly && plan.group.SessionName != "" {
		if _, err := session.probe(ctx, runner, plan.group.Path); err != nil {
			return result, err
		}
	}
	if logger != nil {
		logger.Info("workspace reconciliation started",
			"workspace_id", plan.WorkspaceID, "workspace_name", plan.WorkspaceName,
			"plan_id", plan.PlanID, "revision", plan.Revision, "change_count", len(plan.Changes),
			"effective_mount_count", plan.EffectiveMountCount)
	}
	// Preflight a recorded env-file before changing any workspace resources.
	// A matching runtime does not need the host file until its next creation.
	if plan.group.Sandbox != nil && plan.group.Sandbox.EnvFile != "" {
		actual, found, err := findSandbox(ctx, runner, plan.group.Path, plan.group.Sandbox.Name)
		if err != nil {
			return result, err
		}
		if !found || !sameMountSet(plan.group.Sandbox.Mounts, sandboxWorkspaceMounts(actual)) {
			if err := validateSandboxEnvFile(plan.group.Sandbox.EnvFile); err != nil {
				return result, err
			}
		}
	}
	// Planning/probing is read-only. Recheck the captured registration after
	// admission and native/env preflight before the first metadata/resource effect.
	if !plan.create && plan.current.Path != "" {
		if err := validatePlanRegistration(ctx, plan); err != nil {
			return result, err
		}
	}
	if plan.noteAdded {
		if request.Desired.Note.Create {
			if err := request.NoteAuthor.EnsureWorkspaceNote(ctx, *request.Desired.Note); err != nil {
				return result, err
			}
		}
		if attachErr := ensureNoteLink(plan.group.Path, plan.group.NotePath); attachErr != nil {
			logReconciliationFailure(logger, plan.WorkspaceID, "note", result, attachErr)
			return result, attachErr
		}
		if persistErr := persistAddedNote(updateRegistry, plan.WorkspaceID, plan.group.NotePath, plan.group.NoteLinkingKey); persistErr != nil {
			removeManagedNoteLink(plan.group.Path)
			logReconciliationFailure(logger, plan.WorkspaceID, "registry", result, persistErr)
			return result, persistErr
		}
		result.NoteAdded = true
	}
	worktreesDone := phasetiming.Start(ctx, "worktrees")
	defer worktreesDone()
	for _, addition := range plan.additions {
		_, createErr := EnsureWorktree(ctx, runner, addition.plan)
		if createErr != nil {
			logReconciliationFailure(logger, plan.WorkspaceID, "worktrees", result, createErr)
			return result, createErr
		}
		memberIndex := memberIndexByPath(plan.group.Members, addition.plan.Path)
		if memberIndex < 0 {
			return result, fmt.Errorf("created worktree %s is missing from planned workspace members", addition.plan.Path)
		}
		result.WorktreesAdded++
		if persistErr := persistAddedMember(updateRegistry, plan.WorkspaceID, plan.group.Members[memberIndex]); persistErr != nil {
			logReconciliationFailure(logger, plan.WorkspaceID, "registry", result, persistErr)
			return result, persistErr
		}
	}
	for _, removal := range plan.removals {
		if _, removeErr := RemoveManagedWorktree(ctx, runner, removal.member, integration.CleanupSafe, true); removeErr != nil {
			logReconciliationFailure(logger, plan.WorkspaceID, "worktrees", result, removeErr)
			return result, removeErr
		}
		result.WorktreesRemoved++
		if persistErr := persistRemovedMember(updateRegistry, plan.WorkspaceID, removal.member.Path); persistErr != nil {
			logReconciliationFailure(logger, plan.WorkspaceID, "registry", result, persistErr)
			return result, persistErr
		}
	}
	worktreesDone()
	if logger != nil {
		logger.Info("workspace reconciliation worktrees completed", "workspace_id", plan.WorkspaceID,
			"worktrees_added", result.WorktreesAdded, "worktrees_removed", result.WorktreesRemoved)
	}
	if err := updateRegistry(func(registry *workspacegroup.Registry) error {
		workspacegroup.Put(registry, plan.group)
		return nil
	}); err != nil {
		logReconciliationFailure(logger, plan.WorkspaceID, "registry", result, err)
		return result, err
	}

	if plan.create && !plan.prepareOnly {
		var err error
		if plan.group.Sandbox != nil {
			result.earlySession, result.switchErr, err = startNewWorkspaceRuntime(ctx, runner, plan.group, plan.forkSession, plan.switchClient, session)
		} else {
			_, _, err = startWorkspaceRuntime(ctx, runner, plan.group, plan.forkSession, session)
		}
		if err != nil {
			result.Retryable = true
			result.Error = err.Error()
			if isSandboxReadinessError(err) {
				result.readinessErr = err
			}
			logRetryableReconciliationFailure(logger, plan, sandboxRuntimeFailurePhase(err), result, err)
			return result, nil
		}
	}
	if plan.group.Sandbox != nil {
		if !plan.create || plan.prepareOnly {
			if err := reconcileSandbox(ctx, runner, plan.group, logger); err != nil {
				result.Retryable = true
				result.Error = err.Error()
				if isSandboxReadinessError(err) {
					result.readinessErr = err
				}
				logRetryableReconciliationFailure(logger, plan, sandboxRuntimeFailurePhase(err), result, err)
				return result, nil
			}
		}
		result.SandboxReconciled = true
		for _, change := range plan.Changes {
			if change.Resource != "sandbox_mount" {
				continue
			}
			if change.Action == "add" || change.Action == "replace" {
				result.MountsAdded++
			}
			if change.Action == "remove" || change.Action == "replace" {
				result.MountsRemoved++
			}
		}
		portsDone := phasetiming.Start(ctx, "port_reconciliation")
		published, unpublished, err := reconcileSandboxPorts(ctx, runner, plan.group.Sandbox.Name, plan.group.Sandbox.Ports)
		portsDone()
		result.PortsPublished = published
		result.PortsUnpublished = unpublished
		if logger != nil {
			logger.Info("workspace reconciliation ports completed", "workspace_id", plan.WorkspaceID,
				"ports_published", published, "ports_unpublished", unpublished,
				"desired_port_count", len(plan.group.Sandbox.Ports))
		}
		if err != nil {
			result.Retryable = true
			result.Error = err.Error()
			logRetryableReconciliationFailure(logger, plan, "ports", result, err)
			return result, nil
		}
	} else {
		result.SandboxReconciled = true
	}

	if plan.startSession && !plan.create {
		// Sandbox reconciliation has already gated this runtime. Do not execute
		// the same optional readiness command twice before launching tmux.
		if _, _, err := startWorkspaceRuntimeWithReadiness(ctx, runner, plan.group, "", true, session); err != nil {
			result.Retryable = true
			result.Error = err.Error()
			if isSandboxReadinessError(err) {
				result.readinessErr = err
			}
			logRetryableReconciliationFailure(logger, plan, sandboxRuntimeFailurePhase(err), result, err)
			return result, nil
		}
	}
	// A failed/interrupted creation can leave auxiliary panes waiting even
	// when this reconciliation does not need to start a session for setup.
	if !plan.create && !plan.startSession && !plan.prepareOnly {
		if session.identity.ID != "" {
			if err := releaseWorkspacePanes(ctx, runner, plan.group.Path, session); err != nil {
				result.Retryable, result.Error = true, err.Error()
				logRetryableReconciliationFailure(logger, plan, "session", result, err)
				return result, nil
			}
		}
	}
	setupDone := phasetiming.Start(ctx, "workspace_setup")
	defer setupDone()
	warnings := []string{}
	setupPreflightDone := false
	var setupPreflightErr error
	for memberIndex, member := range plan.group.Members {
		if member.SetupScheduled {
			continue
		}
		var config RepoConfig
		var configErr error
		if plan.retainedAgentStartup {
			// Never substitute a newly loaded command for retained admission.
			// The bounded native reader refuses changed/unavailable policy.
			config.Setup, configErr = retainedWorkspaceStartSetup(ctx, plan, member.Repository, member.Path)
			if configErr != nil {
				return result, configErr
			}
		} else {
			config, configErr = loadRepoConfig(member.Repository)
		}
		if configErr != nil {
			warnings = append(warnings, fmt.Sprintf("workspace setup for %s could not be read: %v", member.Path, configErr))
			continue
		}
		if plan.group.Sandbox != nil && len(config.Setup) > 0 && !setupPreflightDone {
			setupPreflightErr = managedClient(runner).Preflight(ctx)
			setupPreflightDone = true
		}
		if setupPreflightErr != nil {
			if plan.prepareOnly {
				return result, setupPreflightErr
			}
			warnings = append(warnings, fmt.Sprintf("workspace setup for %s could not be started: %v", member.Path, setupPreflightErr))
			continue
		}
		if plan.prepareOnly {
			for _, command := range config.Setup {
				if plan.retainedAgentStartup {
					if _, err := retainedWorkspaceStartSetup(ctx, plan, member.Repository, member.Path); err != nil {
						return result, err
					}
				}
				var setupErr error
				if plan.group.Sandbox != nil {
					_, setupErr = sbxclient.New(runner).Run(ctx, member.Path, "exec", "--workdir", member.Path, sandboxName(plan.group), "sh", "-lc", command)
				} else {
					_, setupErr = runner.Run(ctx, member.Path, "sh", "-lc", command)
				}
				if setupErr != nil {
					return result, fmt.Errorf("workspace setup failed: %w", setupErr)
				}
				if plan.retainedAgentStartup {
					if _, err := retainedWorkspaceStartSetup(ctx, plan, member.Repository, member.Path); err != nil {
						return result, err
					}
				}
			}
			plan.group.Members[memberIndex].SetupScheduled = true
			continue
		}
		if setupErr := scheduleMemberSetup(ctx, runner, member.Path, sandboxName(plan.group), filepath.Base(member.Repository), config.Setup, session); setupErr != nil {
			warnings = append(warnings, fmt.Sprintf("workspace setup for %s could not be started: %v", member.Path, setupErr))
			continue
		}
		plan.group.Members[memberIndex].SetupScheduled = true
	}
	if err := updateRegistry(func(registry *workspacegroup.Registry) error {
		workspacegroup.Put(registry, plan.group)
		return nil
	}); err != nil {
		result.Retryable = true
		result.Error = err.Error()
		logRetryableReconciliationFailure(logger, plan, "registry", result, err)
		return result, nil
	}
	setupDone()
	ports, _, err := observedSandboxPorts(ctx, runner, plan.group)
	if err != nil {
		result.Retryable = true
		result.Error = err.Error()
		logRetryableReconciliationFailure(logger, plan, "revision", result, err)
		return result, nil
	}
	result.Revision, err = workspaceRevision(plan.group, ports)
	if err != nil {
		logReconciliationFailure(logger, plan.WorkspaceID, "revision", result, err)
		return result, err
	}
	result.OK = true
	result.Warning = strings.Join(warnings, "; ")
	if logger != nil {
		logger.Info("workspace reconciliation completed", "workspace_id", plan.WorkspaceID,
			"plan_id", plan.PlanID, "revision", result.Revision,
			"worktrees_added", result.WorktreesAdded, "worktrees_removed", result.WorktreesRemoved,
			"mounts_added", result.MountsAdded, "mounts_removed", result.MountsRemoved,
			"ports_published", result.PortsPublished, "ports_unpublished", result.PortsUnpublished)
	}
	return result, nil
}

func persistAddedNote(update workspaceRegistryUpdate, workspaceID, notePath, linkingKey string) error {
	return update(func(registry *workspacegroup.Registry) error {
		group, found := workspacegroup.FindByID(*registry, workspaceID)
		if !found {
			return fmt.Errorf("workspace %s disappeared while attaching its note", workspaceID)
		}
		group.NotePath = notePath
		group.NoteLinkingKey = linkingKey
		workspacegroup.Put(registry, group)
		return nil
	})
}

func persistAddedMember(update workspaceRegistryUpdate, workspaceID string, member workspacegroup.Member) error {
	return update(func(registry *workspacegroup.Registry) error {
		group, found := workspacegroup.FindByID(*registry, workspaceID)
		if !found {
			return fmt.Errorf("workspace %s disappeared while applying worktree addition", workspaceID)
		}
		if memberIndexByPath(group.Members, member.Path) < 0 {
			group.Members = append(group.Members, member)
		}
		workspacegroup.Put(registry, group)
		return nil
	})
}

func persistRemovedMember(update workspaceRegistryUpdate, workspaceID, memberPath string) error {
	return update(func(registry *workspacegroup.Registry) error {
		group, found := workspacegroup.FindByID(*registry, workspaceID)
		if !found {
			return fmt.Errorf("workspace %s disappeared while applying worktree removal", workspaceID)
		}
		members := make([]workspacegroup.Member, 0, len(group.Members))
		for _, member := range group.Members {
			if !sameCleanPath(member.Path, memberPath) {
				members = append(members, member)
			}
		}
		group.Members = members
		workspacegroup.Put(registry, group)
		return nil
	})
}

func logReconciliationFailure(logger *slog.Logger, workspaceID, phase string, result ReconcileWorkspaceResult, err error) {
	if logger == nil {
		return
	}
	attributes := []any{
		"workspace_id", workspaceID, "phase", phase,
		"worktrees_added", result.WorktreesAdded, "worktrees_removed", result.WorktreesRemoved, "error", err,
	}
	if problem, ok := ReconcileWorkspaceErrorDetails(err); ok {
		attributes = append(attributes, "reason", problem.Reason, "path", problem.Path, "change_count", problem.ChangeCount)
	}
	logger.Error("workspace reconciliation failed", attributes...)
}

func logRetryableReconciliationFailure(logger *slog.Logger, plan ReconcileWorkspacePlan, phase string, result ReconcileWorkspaceResult, err error) {
	if logger == nil {
		return
	}
	logger.Warn("workspace reconciliation needs retry", "workspace_id", plan.WorkspaceID,
		"workspace_name", plan.WorkspaceName, "plan_id", plan.PlanID, "phase", phase,
		"worktrees_added", result.WorktreesAdded, "worktrees_removed", result.WorktreesRemoved,
		"ports_published", result.PortsPublished, "ports_unpublished", result.PortsUnpublished, "error", err)
}

func resolveWorkspaceGroup(ctx context.Context, runner Runner, currentDirectory, workspaceRoot string) (string, string, workspacegroup.Workspace, error) {
	root := strings.TrimSpace(workspaceRoot)
	var err error
	if root == "" {
		root, err = DefaultRoot()
		if err != nil {
			return "", "", workspacegroup.Workspace{}, err
		}
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", "", workspacegroup.Workspace{}, err
	}
	root = filepath.Clean(root)
	registry, err := workspacegroup.Load(root)
	if err != nil {
		return "", "", workspacegroup.Workspace{}, err
	}
	current, err := filepath.Abs(strings.TrimSpace(currentDirectory))
	if err != nil {
		return "", "", workspacegroup.Workspace{}, err
	}
	current = filepath.Clean(current)
	group, found := workspacegroup.FindByContainingPath(registry, current)
	if !found {
		current, err = currentGitTopLevel(ctx, runner, current)
		if err != nil {
			return "", "", workspacegroup.Workspace{}, fmt.Errorf("current workspace: %w", err)
		}
		group, err = enrollmentPlan(ctx, runner, root, current)
		if err != nil {
			return "", "", workspacegroup.Workspace{}, err
		}
	}
	return root, current, group, nil
}

func normalizeDesiredWorkspaceNote(note DesiredWorkspaceNote) (DesiredWorkspaceNote, error) {
	note.Path = strings.TrimSpace(note.Path)
	note.LinkingKey = strings.TrimSpace(note.LinkingKey)
	if note.Path == "" || !filepath.IsAbs(note.Path) {
		return DesiredWorkspaceNote{}, fmt.Errorf("desired note requires an absolute path")
	}
	note.Path = filepath.Clean(note.Path)
	prefix, _, found := strings.Cut(note.LinkingKey, ":")
	if !found || strings.TrimSpace(prefix) == "" {
		return DesiredWorkspaceNote{}, fmt.Errorf("desired note requires a source linking key")
	}
	return note, nil
}

func validateWorkspaceNoteAddition(anchor string, note DesiredWorkspaceNote) error {
	if err := obsidiansettings.ValidateWorkspaceNote(note.Path); err != nil {
		return err
	}
	info, err := os.Lstat(note.Path)
	if os.IsNotExist(err) && note.Create {
		// The note author validates the planned canonical path before apply.
	} else if err != nil {
		return fmt.Errorf("canonical task note %s: %w", note.Path, err)
	}
	if info != nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
		return fmt.Errorf("canonical task note must be a regular file: %s", note.Path)
	}
	link := filepath.Join(anchor, "notes.md")
	if _, err := os.Lstat(link); err == nil {
		return fmt.Errorf("Radar managed note path is occupied: %s", link)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func workspaceMemberKey(repository, branch string) string {
	return pathKey(repository) + "\x00" + strings.TrimSpace(branch)
}

func worktreeChangeCount(ctx context.Context, runner Runner, path string) (int, error) {
	status, err := runner.Run(ctx, "", "git", "-C", path, "status", "--porcelain")
	if err != nil {
		return 0, err
	}
	status = strings.TrimSpace(status)
	if status == "" {
		return 0, nil
	}
	return len(strings.Split(status, "\n")), nil
}

func plannedSandboxMounts(group workspacegroup.Workspace) string {
	if group.Sandbox == nil {
		return ""
	}
	return strings.Join(normalizeMountSet(group.Sandbox.Mounts), "\x00")
}

func workspacePlanID(revision string, changes []WorkspaceChange, warnings []string) (string, error) {
	data, err := json.Marshal(struct {
		Revision string            `json:"revision"`
		Changes  []WorkspaceChange `json:"changes"`
		Warnings []string          `json:"warnings"`
	}{Revision: revision, Changes: changes, Warnings: warnings})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16]), nil
}

func workspaceRevision(group workspacegroup.Workspace, ports []workspacegroup.SandboxPort) (string, error) {
	type revisionSandbox struct {
		SharedDirectory  string                        `json:"shared_directory,omitempty"`
		Name             string                        `json:"name"`
		Agent            string                        `json:"agent"`
		KitPath          string                        `json:"kit_path"`
		EnvFile          string                        `json:"env_file,omitempty"`
		ReadyCommand     []string                      `json:"ready_command,omitempty"`
		AdditionalMounts []workspacegroup.SandboxMount `json:"additional_mounts"`
		Ports            []workspacegroup.SandboxPort  `json:"ports"`
	}
	type revisionState struct {
		Feedback       bool                    `json:"feedback,omitempty"`
		FeedbackOrigin string                  `json:"feedback_origin,omitempty"`
		ID             string                  `json:"id"`
		Name           string                  `json:"name"`
		Path           string                  `json:"path"`
		NotePath       string                  `json:"note_path"`
		NoteLinkingKey string                  `json:"note_linking_key"`
		Model          string                  `json:"model"`
		Thinking       string                  `json:"thinking"`
		Tmux           sessionlayout.Config    `json:"tmux"`
		SessionName    string                  `json:"session_name"`
		TaskLinkingKey string                  `json:"task_linking_key"`
		Members        []workspacegroup.Member `json:"members"`
		Sandbox        *revisionSandbox        `json:"sandbox"`
	}
	members := append([]workspacegroup.Member(nil), group.Members...)
	for index := range members {
		members[index].SetupScheduled = false
	}
	sort.Slice(members, func(i, j int) bool { return pathKey(members[i].Path) < pathKey(members[j].Path) })
	state := revisionState{Feedback: group.Feedback, FeedbackOrigin: group.FeedbackOrigin, ID: group.ID, Name: group.Name, Path: group.Path, NotePath: group.NotePath, NoteLinkingKey: group.NoteLinkingKey, Model: group.Model, Thinking: group.Thinking, Tmux: group.Tmux, SessionName: group.SessionName, TaskLinkingKey: group.TaskLinkingKey, Members: members}
	if group.Sandbox != nil {
		normalizedPorts, err := normalizeSandboxPorts(ports)
		if err != nil {
			return "", err
		}
		normalizedMounts, err := normalizeSandboxMounts(group.Sandbox.AdditionalMounts)
		if err != nil {
			return "", err
		}
		state.Sandbox = &revisionSandbox{SharedDirectory: group.Sandbox.SharedDirectory, Name: group.Sandbox.Name, Agent: group.Sandbox.Agent, KitPath: group.Sandbox.KitPath, EnvFile: group.Sandbox.EnvFile, ReadyCommand: group.Sandbox.ReadyCommand, AdditionalMounts: normalizedMounts, Ports: normalizedPorts}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16]), nil
}

func sandboxPorts(group workspacegroup.Workspace) []workspacegroup.SandboxPort {
	if group.Sandbox == nil {
		return []workspacegroup.SandboxPort{}
	}
	return append([]workspacegroup.SandboxPort(nil), group.Sandbox.Ports...)
}

func normalizeDesiredSandboxMounts(mounts []DesiredSandboxMount) ([]workspacegroup.SandboxMount, error) {
	result := make([]workspacegroup.SandboxMount, 0, len(mounts))
	for _, mount := range mounts {
		readOnly := true
		if mount.ReadOnly != nil {
			readOnly = *mount.ReadOnly
		}
		// Resolve the requested directory before diffing, displaying and hashing
		// it. Never re-resolve the stored grant: a retargeted symlink must not
		// inherit approval, and a missing directory must remain removable.
		path := ExpandPath(strings.TrimSpace(mount.Path))
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("sandbox additional mount %q must be absolute or start with ~/", mount.Path)
		}
		canonical, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, fmt.Errorf("resolve sandbox additional mount %q: %w", path, err)
		}
		if info, err := os.Stat(canonical); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("sandbox additional mount %q must be an accessible host directory", canonical)
		}
		// SBX parses colons as bind separators and trims whitespace.
		if strings.Contains(canonical, ":") || strings.TrimSpace(canonical) != canonical {
			return nil, fmt.Errorf("sandbox additional mount %q cannot be represented as a same-path bind", canonical)
		}
		result = append(result, workspacegroup.SandboxMount{Path: canonical, ReadOnly: readOnly})
	}
	return normalizeSandboxMounts(result)
}

func normalizeSandboxMounts(mounts []workspacegroup.SandboxMount) ([]workspacegroup.SandboxMount, error) {
	result := make([]workspacegroup.SandboxMount, 0, len(mounts))
	seen := map[string]bool{}
	for _, mount := range mounts {
		if strings.HasSuffix(strings.TrimSpace(mount.Path), ":ro") {
			return nil, fmt.Errorf("sandbox additional mount %q must use read_only instead of a :ro suffix", mount.Path)
		}
		mount.Path = filepath.Clean(ExpandPath(strings.TrimSpace(mount.Path)))
		if !filepath.IsAbs(mount.Path) {
			return nil, fmt.Errorf("sandbox additional mount %q must be absolute or start with ~/", mount.Path)
		}
		key := pathKey(mount.Path)
		if seen[key] {
			return nil, fmt.Errorf("sandbox additional mount %q appears more than once", mount.Path)
		}
		seen[key] = true
		result = append(result, mount)
	}
	sort.Slice(result, func(i, j int) bool { return pathKey(result[i].Path) < pathKey(result[j].Path) })
	if result == nil {
		result = []workspacegroup.SandboxMount{}
	}
	return result, nil
}

func sandboxMountArgument(mount workspacegroup.SandboxMount) string {
	if mount.ReadOnly {
		return mount.Path + ":ro"
	}
	return mount.Path
}

func normalizeSandboxPorts(ports []workspacegroup.SandboxPort) ([]workspacegroup.SandboxPort, error) {
	result := append([]workspacegroup.SandboxPort(nil), ports...)
	hosts := map[int]bool{}
	for _, port := range result {
		if port.HostPort < 1 || port.HostPort > 65535 || port.SandboxPort < 1 || port.SandboxPort > 65535 {
			return nil, fmt.Errorf("sandbox ports must be between 1 and 65535")
		}
		if hosts[port.HostPort] {
			return nil, fmt.Errorf("host port %d is exposed more than once", port.HostPort)
		}
		hosts[port.HostPort] = true
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].HostPort != result[j].HostPort {
			return result[i].HostPort < result[j].HostPort
		}
		return result[i].SandboxPort < result[j].SandboxPort
	})
	if result == nil {
		result = []workspacegroup.SandboxPort{}
	}
	return result, nil
}

func observedSandboxPorts(ctx context.Context, runner Runner, group workspacegroup.Workspace) ([]workspacegroup.SandboxPort, bool, error) {
	ports, _, found, err := observedSandboxPortState(ctx, runner, group)
	return ports, found, err
}

func observedSandboxPortState(ctx context.Context, runner Runner, group workspacegroup.Workspace) ([]workspacegroup.SandboxPort, []workspacegroup.SandboxPort, bool, error) {
	observation := observeSandbox(ctx, runner, group)
	ports, incompatible, err := observation.ports(ctx, runner, group)
	return ports, incompatible, observation.found, err
}

const sandboxObservationTimeout = 10 * time.Second

type sandboxObservation struct {
	actual            listedSandbox
	found             bool
	err               error
	portBindingsKnown bool
	portBindings      []sandboxPortBinding
}

func observeSandbox(ctx context.Context, runner Runner, group workspacegroup.Workspace) sandboxObservation {
	if group.Sandbox == nil {
		return sandboxObservation{}
	}
	actual, found, err := findSandbox(ctx, runner, group.Path, group.Sandbox.Name)
	return sandboxObservation{actual: actual, found: found, err: err}
}

func (o *sandboxObservation) ports(ctx context.Context, runner Runner, group workspacegroup.Workspace) ([]workspacegroup.SandboxPort, []workspacegroup.SandboxPort, error) {
	o.portBindingsKnown, o.portBindings = false, nil
	if group.Sandbox == nil {
		o.portBindingsKnown = true
		return []workspacegroup.SandboxPort{}, []workspacegroup.SandboxPort{}, nil
	}
	if o.err != nil {
		return nil, nil, o.err
	}
	if !o.found {
		ports, normalizeErr := normalizeSandboxPorts(group.Sandbox.Ports)
		o.portBindingsKnown = normalizeErr == nil // Original absence has no actual bindings.
		return ports, []workspacegroup.SandboxPort{}, normalizeErr
	}
	bindings, err := listSandboxPortBindings(ctx, runner, group.Sandbox.Name)
	if err != nil {
		return nil, nil, err
	}
	ports, err := logicalSandboxPorts(bindings)
	if err != nil {
		return nil, nil, err
	}
	o.portBindingsKnown, o.portBindings = true, bindings
	return ports, incompatibleSandboxPorts(bindings), nil
}

func listSandboxPorts(ctx context.Context, runner Runner, name string) ([]workspacegroup.SandboxPort, error) {
	bindings, err := listSandboxPortBindings(ctx, runner, name)
	if err != nil {
		return nil, err
	}
	return logicalSandboxPorts(bindings)
}

type sandboxPortBinding struct {
	Port     workspacegroup.SandboxPort
	HostIP   string
	Protocol string
}

func listSandboxPortBindings(ctx context.Context, runner Runner, name string) ([]sandboxPortBinding, error) {
	ctx, cancel := context.WithTimeout(ctx, sandboxObservationTimeout)
	defer cancel()
	output, err := sbxclient.New(runner).Run(ctx, "", "ports", name, "--json")
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, sbxCommandError(err)
	}
	bindings, err := parseSandboxPortsJSON([]byte(output))
	if err != nil {
		return nil, fmt.Errorf("unexpected sbx ports output: %w", err)
	}
	return bindings, nil
}

func parseSandboxPortsJSON(data []byte) ([]sandboxPortBinding, error) {
	type row struct {
		HostIP      *string `json:"host_ip"`
		HostPort    *int    `json:"host_port"`
		SandboxPort *int    `json:"sandbox_port"`
		Protocol    *string `json:"protocol"`
	}
	rows, err := sbxclient.DecodeList[row](string(data))
	if err != nil {
		return nil, err
	}
	bindings := make([]sandboxPortBinding, 0, len(rows))
	for _, item := range rows {
		if item.HostIP == nil || item.HostPort == nil || item.SandboxPort == nil || item.Protocol == nil {
			return nil, fmt.Errorf("port object requires host_ip, host_port, sandbox_port, and protocol")
		}
		port := workspacegroup.SandboxPort{HostPort: *item.HostPort, SandboxPort: *item.SandboxPort}
		if _, err := normalizeSandboxPorts([]workspacegroup.SandboxPort{port}); err != nil {
			return nil, err
		}
		bindings = append(bindings, sandboxPortBinding{Port: port, HostIP: *item.HostIP, Protocol: *item.Protocol})
	}
	return bindings, nil
}

func logicalSandboxPorts(bindings []sandboxPortBinding) ([]workspacegroup.SandboxPort, error) {
	unique := map[string]workspacegroup.SandboxPort{}
	for _, binding := range bindings {
		unique[portKey(binding.Port)] = binding.Port
	}
	ports := make([]workspacegroup.SandboxPort, 0, len(unique))
	for _, port := range unique {
		ports = append(ports, port)
	}
	return normalizeSandboxPorts(ports)
}

func incompatibleSandboxPorts(bindings []sandboxPortBinding) []workspacegroup.SandboxPort {
	incompatible := map[string]workspacegroup.SandboxPort{}
	for _, binding := range bindings {
		if binding.HostIP != "127.0.0.1" || binding.Protocol != "tcp4" {
			incompatible[portKey(binding.Port)] = binding.Port
		}
	}
	ports := make([]workspacegroup.SandboxPort, 0, len(incompatible))
	for _, port := range incompatible {
		ports = append(ports, port)
	}
	ports, _ = normalizeSandboxPorts(ports)
	return ports
}

func portDifference(left, right []workspacegroup.SandboxPort) []workspacegroup.SandboxPort {
	rightSet := portSet(right)
	result := []workspacegroup.SandboxPort{}
	for _, port := range left {
		if !rightSet[portKey(port)] {
			result = append(result, port)
		}
	}
	return result
}

func portSet(ports []workspacegroup.SandboxPort) map[string]bool {
	set := make(map[string]bool, len(ports))
	for _, port := range ports {
		set[portKey(port)] = true
	}
	return set
}

func portKey(port workspacegroup.SandboxPort) string {
	return fmt.Sprintf("%d:%d", port.HostPort, port.SandboxPort)
}

func ipv4PortKey(port workspacegroup.SandboxPort) string {
	return fmt.Sprintf("%d:%d/tcp4", port.HostPort, port.SandboxPort)
}

func protocolPortKey(port workspacegroup.SandboxPort, protocol string) string {
	return fmt.Sprintf("%d:%d/%s", port.HostPort, port.SandboxPort, protocol)
}

func reconcileSandboxPorts(ctx context.Context, runner Runner, name string, desired []workspacegroup.SandboxPort) (int, int, error) {
	return reconcileSandboxPortsChecked(ctx, runner, name, desired, nil)
}

// Recheck the lifetime before each separate provider command when its selector
// is a reusable name. The caller independently observes the final outcome.
func reconcileSandboxPortsChecked(ctx context.Context, runner Runner, name string, desired []workspacegroup.SandboxPort, check func() error) (int, int, error) {
	if check != nil {
		if err := check(); err != nil {
			return 0, 0, err
		}
	}
	bindings, err := listSandboxPortBindings(ctx, runner, name)
	if err != nil {
		return 0, 0, err
	}
	changes, err := plannedSandboxPortUpdates(bindings, desired)
	if err != nil {
		return 0, 0, err
	}
	client := sbxclient.New(runner)
	published, unpublished := 0, 0
	for _, change := range changes {
		if check != nil {
			if err := check(); err != nil {
				return published, unpublished, err
			}
		}
		flag := "--unpublish"
		if change.publish {
			flag = "--publish"
		}
		_, err := client.Run(ctx, "", "ports", name, flag, protocolPortKey(change.port, change.protocol))
		if err != nil {
			return published, unpublished, sbxCommandError(err)
		}
		if change.publish {
			published++
		} else {
			unpublished++
		}
	}
	return published, unpublished, nil
}

type sandboxPortUpdate struct {
	publish  bool
	port     workspacegroup.SandboxPort
	protocol string
}

// Shared original native ordering/selection, with no I/O or execution authority.
// Both ordinary reconciliation and private startup disclosure use these rules.
func plannedSandboxPortUpdates(bindings []sandboxPortBinding, desired []workspacegroup.SandboxPort) ([]sandboxPortUpdate, error) {
	actual, err := logicalSandboxPorts(bindings)
	if err != nil {
		return nil, err
	}
	var changes []sandboxPortUpdate
	incompatible := portSet(incompatibleSandboxPorts(bindings))
	cleaned := map[string]bool{}
	unpublishSpecs := map[string]sandboxPortUpdate{}
	for _, binding := range bindings {
		key := portKey(binding.Port)
		if !incompatible[key] {
			continue
		}
		unpublishSpecs[protocolPortKey(binding.Port, binding.Protocol)] = sandboxPortUpdate{port: binding.Port, protocol: binding.Protocol}
		cleaned[key] = true
	}
	specs := make([]string, 0, len(unpublishSpecs))
	for spec := range unpublishSpecs {
		specs = append(specs, spec)
	}
	sort.Strings(specs)
	for _, spec := range specs {
		changes = append(changes, unpublishSpecs[spec])
	}
	compatibleActual := make([]workspacegroup.SandboxPort, 0, len(actual))
	for _, port := range actual {
		if !cleaned[portKey(port)] {
			compatibleActual = append(compatibleActual, port)
		}
	}
	for _, port := range portDifference(compatibleActual, desired) {
		changes = append(changes, sandboxPortUpdate{port: port, protocol: "tcp4"})
	}
	for _, port := range portDifference(desired, compatibleActual) {
		changes = append(changes, sandboxPortUpdate{publish: true, port: port, protocol: "tcp4"})
	}
	return changes, nil
}

func desiredReconciledSandboxMounts(ctx context.Context, runner Runner, group workspacegroup.Workspace, plans map[string]WorktreePlan, global []string, additional []workspacegroup.SandboxMount) ([]string, error) {
	mounts := []string{group.Path}
	if group.Sandbox != nil && group.Sandbox.SharedDirectory != "" {
		mounts = append(mounts, group.Sandbox.SharedDirectory)
	}
	if group.NotePath != "" {
		if err := obsidiansettings.ValidateWorkspaceNote(group.NotePath); err != nil {
			return nil, err
		}
		mounts = append(mounts, filepath.Dir(group.NotePath))
	}
	for _, member := range group.Members {
		lookupPath := member.Path
		if plan, ok := plans[pathKey(member.Path)]; ok && !plan.Existing {
			lookupPath = plan.Repo
		}
		commonDir, err := runner.Run(ctx, lookupPath, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return nil, err
		}
		commonDir = filepath.Clean(strings.TrimSpace(commonDir))
		if !pathContains(member.Path, commonDir) {
			mounts = append(mounts, commonDir)
		}
		config, err := loadRepoConfig(member.Repository)
		if err != nil {
			return nil, err
		}
		if config.SBX != nil {
			mounts = append(mounts, config.SBX.AdditionalMounts...)
		}
	}
	mounts = append(mounts, global...)
	managed, err := normalizeConfiguredMounts(mounts)
	if err != nil {
		return nil, err
	}
	managedPaths := make([]string, 0, len(managed))
	for _, mount := range managed {
		path := filepath.Clean(strings.TrimSuffix(mount, ":ro"))
		managedPaths = append(managedPaths, path)
		if len(additional) != 0 {
			// A managed path may itself be an alias or not yet provisioned.
			physical, err := workspacelease.CanonicalPath(path)
			if err != nil {
				return nil, err
			}
			if physical != path {
				managedPaths = append(managedPaths, physical)
			}
		}
	}
	for _, mount := range additional {
		for _, managedPath := range managedPaths {
			if pathContains(managedPath, mount.Path) || pathContains(mount.Path, managedPath) {
				return nil, fmt.Errorf("sandbox additional mount %q is already managed by or overlaps workspace-managed path %s", mount.Path, managedPath)
			}
		}
		managed = append(managed, sandboxMountArgument(mount))
	}
	result, err := normalizeConfiguredMounts(managed)
	if err != nil {
		return nil, err
	}
	if group.Sandbox != nil && group.Sandbox.SharedDirectory != "" && !sandboxPathWritable(group.Sandbox.SharedDirectory, result) {
		return nil, fmt.Errorf("configured mounts make shared directory %s read-only", group.Sandbox.SharedDirectory)
	}
	return result, nil
}
