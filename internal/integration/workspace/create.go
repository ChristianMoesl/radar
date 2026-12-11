package workspace

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"radar/internal/integration"
	"radar/internal/integration/obsidian"
	sbxsettings "radar/internal/integration/sbx/settings"
	sessionlayout "radar/internal/integration/tmux/layout"
	"radar/internal/integration/workspace/group"
	"radar/internal/logging"
	"radar/internal/operationlock"
	"radar/internal/phasetiming"
	"radar/internal/pi"
)

// Creation and editing use the same resource planner and apply engine.
func planCreate(ctx context.Context, runner Runner, options CreateOptions) (ReconcileWorkspacePlan, ReconcileWorkspaceRequest, error) {
	fail := func(err error) (ReconcileWorkspacePlan, ReconcileWorkspaceRequest, error) {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, err
	}
	if err := runner.LookPath("tmux"); err != nil && !options.PrepareOnly {
		return fail(fmt.Errorf("workspace session requires %q: %w", "tmux", err))
	}
	if err := pi.ValidateThinking(options.Thinking); err != nil {
		return fail(err)
	}
	if err := sessionlayout.Validate(options.Tmux); err != nil {
		return fail(err)
	}
	if options.NoteAuthor == nil && options.Note != nil && options.Note.Create {
		options.NoteAuthor = obsidian.NewSource()
	}
	root, err := workspaceRoot(options.WorkspaceRoot)
	if err != nil {
		return fail(err)
	}
	if !options.Feedback && options.FeedbackOrigin != "" {
		return fail(fmt.Errorf("feedback origin requires a feedback workspace"))
	}
	if options.FeedbackOrigin != "" {
		_, origin, found, err := RegisteredWorkspace(options.FeedbackOrigin, root)
		if err != nil || !found {
			return fail(fmt.Errorf("feedback origin must be a registered workspace"))
		}
		options.FeedbackOrigin = origin.Path
	}
	if options.PrepareOnly && options.Path != "" {
		_, registered, found, err := RegisteredWorkspace(options.Path, root)
		if err != nil {
			return fail(err)
		}
		if found {
			return planPrepareExisting(ctx, runner, root, registered, options)
		}
		if !options.agentCreationRecovery {
			return fail(fmt.Errorf("preparation workspace must already be registered"))
		}
	}
	members := append([]DesiredWorkspaceWorktree{}, options.Worktrees...)
	if options.Repo != "" {
		member := DesiredWorkspaceWorktree{Repository: options.Repo, BranchMode: options.BranchMode, Branch: options.Branch, Name: options.Name, Base: options.Base}
		if member.BranchMode == integration.WorkspaceBranchExisting {
			member.Name = ""
			member.Base = ""
		}
		members = append([]DesiredWorkspaceWorktree{member}, members...)
	}
	if existing, found, err := existingWorkspaceForTask(root, options.TaskLinkingKey); err != nil {
		return fail(err)
	} else if found {
		return planOpenWorkspace(ctx, runner, root, existing, options)
	}
	if options.Note != nil {
		if existing, found, err := existingWorkspaceForTask(root, options.Note.LinkingKey); err != nil {
			return fail(err)
		} else if found {
			if err := validateTaskLink(existing.Path, existing.TaskLinkingKey, options.TaskLinkingKey); err != nil {
				return fail(err)
			}
			return planOpenWorkspace(ctx, runner, root, existing, options)
		}
	}
	if len(members) == 1 {
		repository, err := canonicalRepository(ctx, runner, members[0].Repository)
		if err != nil {
			return fail(err)
		}
		branch := normalizeExistingBranch(members[0].Branch)
		if branch == "" && members[0].BranchMode == integration.WorkspaceBranchNew {
			branch = BranchName(members[0].Name)
		}
		if existing, _, found, err := existingWorkspaceForMember(root, repository, branch); err != nil {
			return fail(err)
		} else if found {
			if err := validateTaskLink(existing.Path, existing.TaskLinkingKey, options.TaskLinkingKey); err != nil {
				return fail(err)
			}
			return planOpenWorkspace(ctx, runner, root, existing, options)
		}
	}
	name := strings.TrimSpace(options.Name)
	if name == "" && options.Branch != "" {
		name = normalizeExistingBranch(options.Branch)
	}
	if name == "" && options.NotePath != "" {
		name = strings.TrimSuffix(filepath.Base(options.NotePath), filepath.Ext(options.NotePath))
	}
	if name == "" {
		return fail(fmt.Errorf("workspace name is required"))
	}
	anchor := options.Path
	if anchor == "" {
		anchor, err = workspaceAnchorPath(root, name, options.TaskLinkingKey)
	} else {
		anchor, err = filepath.Abs(anchor)
	}
	if err != nil {
		return fail(err)
	}
	if !isWorkspacePath(anchor, root) {
		return fail(fmt.Errorf("workspace anchor must be a direct child of %s", root))
	}
	if _, err := os.Lstat(anchor); err == nil {
		return fail(fmt.Errorf("workspace anchor is occupied by unrelated content: %s", anchor))
	} else if !os.IsNotExist(err) {
		return fail(err)
	}
	if err := validateSessionDependencies(runner, options.Tmux); err != nil && !options.PrepareOnly {
		return fail(err)
	}
	repoConfig := RepoConfig{}
	repoName := "workspace"
	if len(members) > 0 {
		members[0].Repository, err = canonicalRepository(ctx, runner, members[0].Repository)
		if err != nil {
			return fail(err)
		}
		repoName = filepath.Base(members[0].Repository)
		repoConfig, err = loadRepoConfig(members[0].Repository)
		if err != nil {
			return fail(err)
		}
	}
	sandbox := workspaceSandboxConfig(repoConfig, options.Sandbox, options.SandboxKitName, options.SandboxKitPath, options.SandboxEnvFile, options.SandboxReadyCommand, options.AdditionalSandboxMounts)
	if err := sbxsettings.ValidateReadyCommand(sandbox.ReadyCommand); err != nil {
		return fail(err)
	}
	if err := validateSandboxDependencies(ctx, runner, sandbox.Enabled); err != nil {
		return fail(err)
	}
	if sandbox.Enabled {
		sandbox.EnvFile, err = resolveSandboxEnvFile(sandbox.EnvFile)
		if err != nil {
			return fail(err)
		}
	}
	model, thinking := options.Model, options.Thinking
	if repoConfig.Model != "" {
		model = repoConfig.Model
	}
	if repoConfig.Thinking != "" {
		thinking = repoConfig.Thinking
	}
	sessionName := options.SessionName
	if sessionName == "" {
		sessionName = WorktreeName(name)
		if len(members) > 0 {
			sessionName = SessionName(repoName, name)
		}
	}
	if sandbox.Enabled && !options.PrepareOnly {
		if _, err := runner.Run(ctx, "", "tmux", "has-session", "-t", sessionName); err == nil {
			return fail(fmt.Errorf("tmux session %s already exists; cannot verify its early-start sandbox guard; open its registered workspace or choose a different session name", sessionName))
		}
	}
	initial := workspacegroup.Workspace{Feedback: options.Feedback, FeedbackOrigin: options.FeedbackOrigin, ID: workspacegroup.ID(anchor), Name: name, Path: anchor, SessionName: sessionName, TaskLinkingKey: options.TaskLinkingKey, Model: model, Thinking: thinking, Tmux: options.Tmux, Members: []workspacegroup.Member{}}
	desired := DesiredWorkspaceDescription{Worktrees: members, Note: options.Note}
	if desired.Note == nil && options.NotePath != "" {
		desired.Note = &DesiredWorkspaceNote{Path: options.NotePath, LinkingKey: options.TaskLinkingKey}
	}
	if desired.Note == nil {
		if options.NoteAuthor == nil {
			options.NoteAuthor = obsidian.NewSource()
		}
		note, err := options.NoteAuthor.PrepareWorkspaceNote(ctx, name)
		if err != nil {
			return fail(fmt.Errorf("prepare workspace notes.md: %w", err))
		}
		desired.Note = &note
	}
	if sandbox.Enabled {
		initial.Sandbox = &workspacegroup.Sandbox{Name: SandboxName(repoName, name), Agent: sandbox.Kit.Name, KitPath: ExpandPath(sandbox.Kit.Path), EnvFile: sandbox.EnvFile, ReadyCommand: append([]string(nil), sandbox.ReadyCommand...), AdditionalMounts: []workspacegroup.SandboxMount{}, Ports: []workspacegroup.SandboxPort{}}
		desired.Sandbox = &DesiredWorkspaceSandbox{AdditionalMounts: []DesiredSandboxMount{}, Ports: []workspacegroup.SandboxPort{}}
	}
	revision, err := workspaceRevision(initial, nil)
	if err != nil {
		return fail(err)
	}
	request := ReconcileWorkspaceRequest{creating: true, Workspace: anchor, WorkspaceRoot: root, Revision: revision, Desired: desired, AdditionalSandboxMounts: options.AdditionalSandboxMounts, NoteAuthor: options.NoteAuthor}
	plan, err := planWorkspaceAfterPreflight(ctx, runner, root, initial, request)
	if err != nil {
		return fail(err)
	}
	plan.Note = desired.Note
	plan.create, plan.forkSession, plan.switchClient = true, options.ForkPiSession, options.Switch
	plan.prepareOnly = options.PrepareOnly
	plan.Changes = append([]WorkspaceChange{{Action: "add", Resource: "workspace", Path: anchor, Summary: "create workspace " + anchor}}, plan.Changes...)
	if !options.PrepareOnly {
		plan.Changes = append(plan.Changes, WorkspaceChange{Action: "add", Resource: "session", Summary: "start tmux and Pi in " + anchor})
	}
	plan.PlanID, err = workspacePlanID(plan.Revision+"\x00"+plan.NextRevision+"\x00"+plannedSandboxMounts(plan.group), plan.Changes, plan.Warnings)
	return plan, request, err
}

func Create(ctx context.Context, runner Runner, options CreateOptions) (Workspace, error) {
	return createWithAdmission(ctx, runner, options, nil, nil)
}

// createWithAdmission lets native agent preparation accept the full plan under
// the same creation locks that protect its application. The plan and request
// stay in this call; acceptance never reconstructs them from a public digest.
// Successful completion also stays inside the original locks and bundle leases.
func createWithAdmission(ctx context.Context, runner Runner, options CreateOptions, admit func(ReconcileWorkspacePlan) error, complete func(context.Context, ReconcileWorkspacePlan) error) (Workspace, error) {
	return createWithRetainedAdmission(ctx, runner, options, nil, admit, complete)
}

// Native plans are retained in-process only, including all private fields. At
// apply, replan under the existing locks solely to reject drift, then execute the
// ORIGINAL plan/request. A matching public digest never substitutes for equality.
type creationPlanCapture struct {
	plan    ReconcileWorkspacePlan
	request ReconcileWorkspaceRequest
	// Observation-only marker, never admission or success. Set immediately
	// before the retained native effect sequence, after its refusal checks.
	effectsEntered bool
}

func createWithRetainedAdmission(ctx context.Context, runner Runner, options CreateOptions, expected *creationPlanCapture, admit func(ReconcileWorkspacePlan) error, complete func(context.Context, ReconcileWorkspacePlan) error) (Workspace, error) {
	logger, logFile, _, err := logging.New()
	if err != nil {
		return Workspace{}, fmt.Errorf("open workspace creation log: %w", err)
	}
	defer logFile.Close()
	ctx = phasetiming.WithLogger(ctx, logger)
	defer phasetiming.Start(ctx, "workspace_create")()
	operationLockDone := phasetiming.Start(ctx, "operation_lock_wait")
	release, lockErr := operationlock.Acquire(false)
	operationLockDone()
	if lockErr != nil {
		return Workspace{}, lockErr
	}
	defer release()
	root, err := workspaceRoot(options.WorkspaceRoot)
	if err != nil {
		return Workspace{}, err
	}
	var result Workspace
	noteLockDone := phasetiming.Start(ctx, "note_lock_wait")
	defer noteLockDone()
	err = workspacegroup.WithNoteLock(root, func() error {
		noteLockDone()
		var err error
		result, err = createWorkspace(ctx, runner, options, logger, expected, admit, complete)
		return err
	})
	return result, err
}

func createWorkspace(ctx context.Context, runner Runner, options CreateOptions, logger *slog.Logger, expected *creationPlanCapture, admit func(ReconcileWorkspacePlan) error, complete func(context.Context, ReconcileWorkspacePlan) error) (Workspace, error) {
	planningDone := phasetiming.Start(ctx, "workspace_planning")
	plan, request, err := planCreate(ctx, runner, options)
	planningDone()
	if err != nil {
		return Workspace{}, err
	}
	if expected != nil {
		if workspaceStartExpired(ctx) || !reflect.DeepEqual(expected.plan, plan) || !reflect.DeepEqual(expected.request, request) {
			return Workspace{}, agentWorkspaceStartUnavailable()
		}
		plan, request = expected.plan, expected.request
		plan.retainedAgentStartup = true
	}
	if options.ExpectedPlanID != "" && options.ExpectedPlanID != plan.PlanID && !(options.PrepareOnly && !plan.create && len(plan.Changes) == 0) {
		return Workspace{}, fmt.Errorf("workspace creation plan changed; review it again")
	}
	if admit != nil {
		if err := admit(plan); err != nil {
			return Workspace{}, err
		}
	}
	if plan.openExisting {
		if options.PrepareOnly {
			return Workspace{Name: plan.group.Name, Path: plan.group.Path, SessionName: plan.group.SessionName, SandboxName: sandboxName(plan.group)}, nil
		}
		return openRegisteredWorkspace(ctx, runner, plan.root, plan.group, options, options.Repo, options.Branch)
	}
	// New creation and preparation own both their current and desired bundle
	// before any anchor, note, worktree, registration or runtime mutation.
	release, err := acquireWorkspaceLeases(ctx, plan.current, plan.group)
	if err != nil {
		return Workspace{}, err
	}
	defer release()
	if !plan.create {
		if err := validatePlanRegistration(ctx, plan); err != nil {
			return Workspace{}, err
		}
	}
	if plan.group.Sandbox != nil {
		if err := validateSandboxEnvFile(plan.group.Sandbox.EnvFile); err != nil {
			return Workspace{}, err
		}
	}
	if plan.retainedAgentStartup && !workspaceStartPortsCurrent(ctx, runner, plan) {
		return Workspace{}, agentWorkspaceStartUnavailable()
	}
	// The single native effect sequence returns before completion, while the
	// original bundle and outer creation/note locks are still held. Never run
	// completion on a native error or during panic unwinding.
	if expected != nil {
		expected.effectsEntered = true
	}
	created, err := applyCreationPlan(ctx, runner, options, logger, plan, request)
	if err == nil && plan.retainedAgentStartup {
		// Resource preparation may have run callbacks or repository commands.
		// Recheck every captured setup policy before the startup continuation.
		for _, policy := range plan.setup {
			if _, err = retainedWorkspaceStartSetup(ctx, plan, policy.Repository, policy.Path); err != nil {
				break
			}
		}
	}
	if err == nil && complete != nil {
		err = complete(ctx, plan)
	}
	return created, err
}

func applyCreationPlan(ctx context.Context, runner Runner, options CreateOptions, logger *slog.Logger, plan ReconcileWorkspacePlan, request ReconcileWorkspaceRequest) (Workspace, error) {
	// tmux closes a popup with SIGTERM and a PTY hangup. Creation is still
	// owned by this process; finish it before restoring normal handling.
	if plan.group.Sandbox != nil && options.Switch && !options.PrepareOnly {
		hangup := make(chan os.Signal, 1)
		signal.Notify(hangup, syscall.SIGHUP, syscall.SIGTERM)
		defer signal.Stop(hangup)
	}
	session := newWorkspaceSession(plan.group.SessionName)
	defer session.close()
	if options.PrepareOnly && !plan.create {
		result, err := applyWorkspacePlan(ctx, runner, logger, request, plan, session)
		prepared := Workspace{Name: plan.group.Name, Path: plan.group.Path, SessionName: plan.group.SessionName, SandboxName: sandboxName(plan.group), Warning: result.Warning}
		if err != nil {
			return prepared, err
		}
		if !result.OK {
			return prepared, fmt.Errorf("workspace needs reconciliation: %s", result.Error)
		}
		return prepared, nil
	}
	if !options.PrepareOnly {
		if _, err := session.probe(ctx, runner, ""); err != nil {
			return Workspace{}, err
		}
	}
	if err := createAnchorDirectory(plan.root, plan.group.Path); err != nil {
		return Workspace{}, err
	}
	initial := plan.group
	initial.Members = []workspacegroup.Member{}
	initial.NotePath, initial.NoteLinkingKey = "", ""
	if err := registerWorkspace(plan.root, initial); err != nil {
		removeEmptyAnchor(initial.Path)
		return Workspace{}, err
	}
	result, err := applyWorkspacePlan(ctx, runner, logger, request, plan, session)
	created := Workspace{Name: plan.group.Name, Path: plan.group.Path, SessionName: plan.group.SessionName, SandboxName: sandboxName(plan.group), Warning: result.Warning}
	if len(plan.additions) > 0 {
		member := plan.additions[0].plan
		created.Repo, created.Branch, created.Base = member.Repo, member.Branch, member.Base
	}
	if result.earlySession && (err != nil || !result.OK) {
		// The originating Radar operation still owns the detailed error, but its
		// client may now be looking at Pi. Keep the conversation and show only a
		// safe, bounded diagnostic there, including after caller cancellation.
		session.afterFailure(ctx, runner, created.Path, time.Second, "display-message", "-t", session.identity.ID+":", "-d", "10000", "Radar workspace preparation failed; inspect radar log-path, then reconcile the retained workspace.")
	}
	if err != nil {
		return created, fmt.Errorf("workspace %s was partially created; inspect it before retrying: %w", created.Path, err)
	}
	if !result.OK {
		if result.readinessErr != nil {
			return created, fmt.Errorf("workspace %s needs reconciliation: %w", created.Path, result.readinessErr)
		}
		return created, fmt.Errorf("workspace %s needs reconciliation: %s", created.Path, result.Error)
	}
	if result.switchErr != nil {
		return created, result.switchErr
	}
	// Sandboxed creation has already switched before provisioning. Keep the
	// existing sandbox-less order and final completion/error contract.
	if options.Switch && plan.group.Sandbox == nil && !options.PrepareOnly {
		if _, err := session.run(ctx, runner, created.Path, "switch-client", "-t", session.identity.ID); err != nil {
			return created, err
		}
	}
	return created, nil
}

func planOpenWorkspace(ctx context.Context, runner Runner, root string, group workspacegroup.Workspace, options CreateOptions) (ReconcileWorkspacePlan, ReconcileWorkspaceRequest, error) {
	if options.PrepareOnly {
		return planPrepareExisting(ctx, runner, root, group, options)
	}
	if group.NotePath == "" {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, fmt.Errorf("workspace %s has no canonical note; associate its Obsidian note before opening it", group.Path)
	}
	notePath := options.NotePath
	if options.Note != nil {
		notePath = options.Note.Path
	}
	if notePath != "" && !sameCleanPath(notePath, group.NotePath) {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, fmt.Errorf("workspace already exists at %s; its canonical note cannot be replaced", group.Path)
	}
	ports, _, err := observedSandboxPorts(ctx, runner, group)
	if err != nil {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, err
	}
	revision, err := workspaceRevision(group, ports)
	if err != nil {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, err
	}
	changes := []WorkspaceChange{{Action: "open", Resource: "workspace", Path: group.Path, Summary: "open existing workspace " + group.Path}}
	planID, err := workspacePlanID(revision, changes, nil)
	return ReconcileWorkspacePlan{WorkspaceID: group.ID, WorkspaceName: group.Name, Revision: revision, PlanID: planID, Changes: changes, root: root, group: group, openExisting: true}, ReconcileWorkspaceRequest{}, err
}

// Retrying a stable preparation operation reconciles only missing initial
// resources. Existing members remain present and no interactive session starts.
func planPrepareExisting(ctx context.Context, runner Runner, root string, group workspacegroup.Workspace, options CreateOptions) (ReconcileWorkspacePlan, ReconcileWorkspaceRequest, error) {
	desired := DesiredWorkspaceDescription{Worktrees: []DesiredWorkspaceWorktree{}}
	for _, member := range group.Members {
		desired.Worktrees = append(desired.Worktrees, DesiredWorkspaceWorktree{Repository: member.Repository, BranchMode: integration.WorkspaceBranchExisting, Branch: member.Branch})
	}
	if group.NotePath != "" {
		desired.Note = &DesiredWorkspaceNote{Path: group.NotePath, LinkingKey: group.NoteKey()}
	} else {
		desired.Note = options.Note
	}
	if desired.Note == nil {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, fmt.Errorf("incomplete preparation requires its original prepared canonical note")
	}
	wanted := append([]DesiredWorkspaceWorktree{}, options.Worktrees...)
	if options.Repo != "" {
		wanted = append(wanted, DesiredWorkspaceWorktree{Repository: options.Repo, BranchMode: options.BranchMode, Branch: options.Branch, Name: options.Name, Base: options.Base})
	}
	for _, member := range wanted {
		repository, err := canonicalRepository(ctx, runner, member.Repository)
		if err != nil {
			return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, err
		}
		branch := normalizeExistingBranch(member.Branch)
		if member.BranchMode == integration.WorkspaceBranchNew {
			branch = BranchName(member.Name)
		}
		found := false
		for _, existing := range group.Members {
			if sameCleanPath(existing.Repository, repository) && existing.Branch == branch {
				found = true
			}
		}
		if !found {
			member.Repository = repository
			desired.Worktrees = append(desired.Worktrees, member)
		}
	}
	if group.Sandbox != nil {
		desired.Sandbox = &DesiredWorkspaceSandbox{Ports: append([]workspacegroup.SandboxPort{}, group.Sandbox.Ports...), AdditionalMounts: []DesiredSandboxMount{}}
		for _, mount := range group.Sandbox.AdditionalMounts {
			readOnly := mount.ReadOnly
			desired.Sandbox.AdditionalMounts = append(desired.Sandbox.AdditionalMounts, DesiredSandboxMount{Path: mount.Path, ReadOnly: &readOnly})
		}
	}
	if group.Sandbox != nil {
		if err := managedClient(runner).Preflight(ctx); err != nil {
			return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, err
		}
	}
	observation := observeSandbox(ctx, runner, group)
	ports, incompatiblePorts, err := observation.ports(ctx, runner, group)
	if err != nil {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, err
	}
	revision, err := workspaceRevision(group, ports)
	if err != nil {
		return ReconcileWorkspacePlan{}, ReconcileWorkspaceRequest{}, err
	}
	request := ReconcileWorkspaceRequest{creating: true, Workspace: group.Path, WorkspaceRoot: root, Revision: revision, Desired: desired, NoteAuthor: options.NoteAuthor, AdditionalSandboxMounts: options.AdditionalSandboxMounts}
	plan, err := planWorkspaceObserved(ctx, runner, root, group, request, observation, ports, incompatiblePorts)
	plan.prepareOnly = true
	plan.startSession = false
	plan.Note = desired.Note
	return plan, request, err
}
