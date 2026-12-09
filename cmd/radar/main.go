package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"radar/internal/app"
	"radar/internal/cleanup"
	"radar/internal/client"
	"radar/internal/collector"
	"radar/internal/config"
	"radar/internal/integration"
	"radar/internal/localrefresh"
	"radar/internal/logging"
	"radar/internal/notification"
	"radar/internal/onboarding"
	"radar/internal/operationlock"
	"radar/internal/phasetiming"
	"radar/internal/pi"
	"radar/internal/process"
	"radar/internal/protocol"
	"radar/internal/server"
	"radar/internal/socket"
	"radar/internal/state"
	"radar/internal/taskdb"
	"radar/internal/taskservice"
	"radar/internal/tui"
	"radar/internal/version"
	"radar/internal/workspacegc"
)

func checkPlatform(goos, goarch string) error {
	if goos == "darwin" && goarch != "arm64" {
		return errors.New("Radar requires Apple Silicon (arm64) on macOS; Intel Macs are not supported")
	}
	return nil
}

func main() {
	if err := checkPlatform(runtime.GOOS, runtime.GOARCH); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = version.Current()
	flags := outputFlags("radar")
	flags.Usage = usage
	_ = flags.Parse(os.Args[1:])
	args := flags.Args()
	if len(args) == 0 {
		rejectJSON("(interactive UI)")
		runTUI()
		return
	}
	command, args := args[0], args[1:]
	switch command {
	case "repair-task-links":
		runTaskLinkRepair(args)
	case "migrate-state":
		runMigrateState(args)
	case "state-backup":
		runStateBackup(args)
	case "state-export":
		runStateExport(args)
	case "documentation":
		runDocumentation(args)
	case "update":
		runUpdate(args)
	case "setup":
		flags := outputFlags("radar setup")
		_ = parseFlags(flags, args)
		rejectJSON(command)
		if flags.NArg() == 1 && flags.Arg(0) == "notifications" {
			if err := notification.Setup(os.Stdin, os.Stdout); err != nil {
				fatal(err)
			}
			return
		}
		if flags.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "usage: radar setup [notifications]")
			os.Exit(2)
		}
		runOnboarding()
	case "create":
		runCreate(args)
	case "reconcile-workspace":
		runReconcileWorkspace(args)
	case "recreate-sandboxes":
		runRecreateSandboxes(args)
	case "feedback-diagnostics":
		runFeedbackDiagnostics(args)
	case "workspace-context":
		runWorkspaceContext(args)
	case "workspace-lease":
		runWorkspaceLease(args)
	case "workspace-exec":
		runWorkspaceExec(args)
	case "clone-repository":
		runCloneRepository(args)
	case "open-resource":
		runOpenResource(args)
	case "repository-refs":
		runRepositoryRefs(args)
	case "task":
		runTask(args)
	case "agent":
		runAgent(args)
	case "fork":
		runFork(args)
	case "cleanup":
		runCleanup(args)
	case "gc":
		runGarbageCollection(args)
	case "activity":
		runActivity(args)
	case "ack":
		args = positionalArgs(command, args, 1)
		callDaemon("ack:" + strconv.Itoa(parseTaskID(args[0])))
	default:
		positionalArgs(command, args, 0)
		switch command {
		case "daemon":
			rejectJSON(command)
			runDaemon()
		case "stop":
			stopDaemon()
		case "restart":
			restartDaemon()
		case "summary", "status":
			callDaemon("summary")
		case "tasks", "refresh", "reset":
			callDaemon(command)
		case "log-path", "logs":
			printLogPath()
		case "state-path":
			printStatePath()
		case "config-path":
			printConfigPath()
		case "rate-limit", "rate-limits":
			printRateLimit()
		case "version":
			printVersion()
		case "help":
			usage()
		default:
			usage()
			os.Exit(2)
		}
	}
}

func runTUI() {
	runTUIWithMode("")
}

func runTUIWithMode(mode string) {
	ensureOnboarding(true)
	path, err := socket.Path()
	if err != nil {
		fatal(err)
	}
	if err := ensureDaemonCurrent(path); err != nil {
		fatal(err)
	}
	response, err := client.Call(path, "tasks")
	if err != nil {
		if err := startDaemonAndWait(path); err != nil {
			fatal(err)
		}
		response, err = client.Call(path, "tasks")
		if err != nil {
			fatal(err)
		}
	}
	operation := "startup"
	if mode == "create" || mode == "fork" {
		operation = mode
	}
	// Authenticate before Bubble Tea takes ownership of the terminal. Background
	// collection only reports failures; the foreground owns interactive login.
	authentication, err := app.DefaultIntegrations().EnsureAuthentication(context.Background(), integration.AuthenticationRequest{Operation: operation, SourceStatuses: response.Sources})
	if err != nil {
		fatal(err)
	}
	if authentication.Changed {
		if refreshed, err := client.Call(path, "refresh-local"); err != nil {
			fatal(err)
		} else if !refreshed.OK {
			fatal(errors.New(refreshed.Error))
		}
	}
	if mode == "create" {
		if err := tui.RunCreate(path); err != nil {
			fatal(err)
		}
		return
	}
	if mode == "fork" {
		if err := tui.RunFork(path); err != nil {
			fatal(err)
		}
		return
	}
	if err := tui.Run(path); err != nil {
		if errors.Is(err, tui.ErrRelaunch) {
			executable, e := os.Executable()
			if e != nil {
				fatal(e)
			}
			fatal(syscall.Exec(executable, os.Args, os.Environ()))
		}
		fatal(err)
	}
}

func runActivity(args []string) {
	var promptIDs []string
	for len(args) >= 2 && args[0] == "--prompt-id" {
		promptIDs = append(promptIDs, args[1])
		args = args[2:]
	}
	args = positionalArgs("activity", args, 1)
	activity, err := protocol.ParseActivity(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := app.DefaultIntegrations().PublishActivity(ctx, integration.ActivityPublication{Activity: activity, PromptIDs: promptIDs}); err != nil {
		fatal(err)
	}
	// Publication remains useful without a daemon. The normal local poll can
	// recover a missed refresh; never delay an approval on stalled collection.
	if path, err := socket.Path(); err == nil {
		_, _ = client.CallWithTimeout(path, "resources-mutated", time.Second)
	}
	if jsonOutput {
		printResult(map[string]any{"ok": true, "activity": activity})
	}
}

func multiplexerClientActive(integrations integration.Registry) bool {
	multiplexer, err := integrations.Multiplexer()
	return err == nil && multiplexer.ClientActive()
}

func runTask(args []string) {
	flags := outputFlags("radar task")
	flags.Usage = taskUsage
	_ = flags.Parse(args)
	args = flags.Args()
	if len(args) == 0 {
		taskUsage()
		os.Exit(2)
	}
	command, args := args[0], args[1:]
	var request protocol.Request
	switch command {
	case "create":
		flags := outputFlags("radar task create")
		title := flags.String("title", "", "task title")
		_ = parseFlags(flags, args)
		if flags.NArg() != 0 || strings.TrimSpace(*title) == "" {
			taskUsage()
			os.Exit(2)
		}
		request = protocol.Request{Method: "task-create", TaskMutation: &protocol.TaskMutation{Title: *title}}
	case "delete":
		args = positionalArgs("task delete", args, 1)
		result, err := deleteTask(parseTaskID(args[0]), os.Stdin, os.Stderr, callDaemonRequest)
		if err != nil {
			fatal(err)
		}
		if result != nil {
			printResult(result)
		}
		return
	case "done", "reopen", "mute", "unmute":
		args = positionalArgs("task "+command, args, 1)
		request = protocol.Request{Method: "task-" + command, TaskMutation: &protocol.TaskMutation{TaskID: parseTaskID(args[0])}}
	case "title", "note":
		args = positionalArgs("task "+command, args, 2)
		mutation := &protocol.TaskMutation{TaskID: parseTaskID(args[0])}
		if command == "title" {
			mutation.Title = args[1]
		} else {
			mutation.NotePath = args[1]
		}
		request = protocol.Request{Method: "task-" + command, TaskMutation: mutation}
	case "priority":
		args = positionalArgs("task priority", args, 2)
		if args[1] != "low" && args[1] != "urgent" && args[1] != "normal" {
			taskUsage()
			os.Exit(2)
		}
		request = protocol.Request{Method: "task-priority", TaskMutation: &protocol.TaskMutation{TaskID: parseTaskID(args[0]), Priority: args[1]}}
	default:
		taskUsage()
		os.Exit(2)
	}
	response := callDaemonRequest(request)
	if response.Task == nil {
		fatal(errors.New("task mutation response was empty"))
	}
	printResult(response.Task)
}

func parseTaskID(value string) int {
	id, err := strconv.Atoi(value)
	if err != nil || id <= 0 {
		taskUsage()
		os.Exit(2)
	}
	return id
}

func callDaemonRequest(request protocol.Request) protocol.Response {
	path, err := socket.Path()
	if err != nil {
		fatal(err)
	}
	if err := ensureDaemonCurrent(path); err != nil {
		fatal(err)
	}
	response, err := requestWithDaemonStartup(path, request, startDaemonAndWait)
	if err != nil {
		fatal(err)
	}
	if !response.OK {
		fatal(errors.New(response.Error))
	}
	return response
}

func runCreate(args []string) {
	flags := outputFlags("radar create")
	repo := flags.String("repo", "", "repository path")
	base := flags.String("base", "", "base branch or revision")
	name := flags.String("name", "", "workspace name")
	prepareOnly := flags.Bool("prepare-only", false, "prepare resources without launching tmux or Pi")
	workspacePath := flags.String("workspace", "", "add prepared members to this registered workspace")
	preview := flags.Bool("preview", false, "preview workspace creation")
	planID := flags.String("plan-id", "", "apply this previewed creation plan")
	operationID := flags.String("operation-id", "", "stable workspace operation identity for recovery")
	preparedNote := flags.String("prepared-note", "", "prepared canonical-note JSON from the accepted preview")
	_ = parseFlags(flags, args)

	if flags.NArg() != 0 {
		createUsage()
		os.Exit(2)
	}
	if *repo == "" && *base == "" && *name == "" {
		if jsonOutput {
			createUsage()
			os.Exit(2)
		}
		runTUIWithMode("create")
		return
	}
	if *name == "" || (*repo == "") != (*base == "") {
		createUsage()
		os.Exit(2)
	}

	ensureOnboarding(false)
	integrations := app.DefaultIntegrations()
	if _, err := integrations.EnsureAuthentication(context.Background(), integration.AuthenticationRequest{Operation: "create"}); err != nil {
		fatal(err)
	}
	manager, err := integrations.WorkspaceManager()
	if err != nil {
		fatal(err)
	}
	request := integration.ManagedWorkspaceRequest{
		Path: *workspacePath,
		Repo: *repo, BranchMode: integration.WorkspaceBranchNew, Base: *base, Name: *name,
		Switch: !*prepareOnly && multiplexerClientActive(integrations), PrepareOnly: *prepareOnly, ExpectedPlanID: *planID, TaskLinkingKey: *operationID,
	}
	if *workspacePath != "" && !*prepareOnly {
		fatal(errors.New("--workspace requires --prepare-only"))
	}
	if *preparedNote != "" {
		var note integration.DesiredWorkspaceNote
		if err := json.Unmarshal([]byte(*preparedNote), &note); err != nil {
			fatal(err)
		}
		request.Note = &note
	}
	if *preview {
		plan, err := manager.PreviewCreate(context.Background(), request)
		if err != nil {
			fatal(err)
		}
		cfg, err := config.Load()
		if err != nil {
			fatal(err)
		}
		plan.AutoConfirm = cfg.Workspace.AutoConfirm
		printResult(plan)
		return
	}
	if *prepareOnly {
		cfg, err := config.Load()
		if err != nil {
			fatal(err)
		}
		if !cfg.Workspace.AutoConfirm && *planID == "" {
			fatal(errors.New("workspace confirmation required; preview and supply the accepted --plan-id"))
		}
	}
	result, err := manager.CreateWorkspace(context.Background(), request)
	// Creation may have changed resources before returning an error. Report
	// conservatively before exiting, including prepare-only/Pi invocations.
	target := protocol.ResourceMutation{}
	if result.Path != "" {
		if registration, ok, lookupErr := manager.RegisteredWorkspace(result.Path); lookupErr == nil && ok {
			target.WorkspaceID = registration.ID
		}
	}
	if publishErr := notifyResourceMutation(target); publishErr != nil {
		fmt.Fprintln(os.Stderr, "workspace observations remain pending:", publishErr)
	}
	if err != nil {
		fatal(err)
	}
	printResult(result)
}

func runReconcileWorkspace(args []string) {
	flags := outputFlags("radar reconcile-workspace")
	prepareOnly := flags.Bool("prepare-only", false, "apply resources and setup without launching interactive Pi")
	current := flags.String("workspace", "", "path inside the current Radar workspace")
	requestJSON := flags.String("request", "", "JSON workspace reconciliation request")
	planID := flags.String("plan", "", "confirmed preview plan ID")
	planChanges := flags.Int("plan-changes", -1, "confirmed preview change count for diagnostics")
	preview := flags.Bool("preview", false, "validate and print the plan without changes")
	_ = parseFlags(flags, args)
	if flags.NArg() != 0 || strings.TrimSpace(*requestJSON) == "" {
		reconcileWorkspaceUsage()
		os.Exit(2)
	}
	var request integration.WorkspaceReconcileRequest
	decoder := json.NewDecoder(strings.NewReader(*requestJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		fatal(fmt.Errorf("invalid workspace reconciliation request: %w", err))
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		fatal(fmt.Errorf("invalid workspace reconciliation request: expected one JSON object"))
	}
	cfg, err := config.Load()
	if err != nil {
		fatal(err)
	}
	manager, err := app.DefaultIntegrations().WorkspaceManager()
	if err != nil {
		fatal(err)
	}
	request.Workspace = *current
	request.PrepareOnly = *prepareOnly
	request.WorkspaceRoot = manager.ExpandPath(cfg.Workspace.RootDir)
	request.ExpectedPlanID = strings.TrimSpace(*planID)
	if *planChanges >= 0 {
		request.ExpectedPlanChangeCount = planChanges
	}
	request.AdditionalSandboxMounts = cfg.SBX.AdditionalMounts
	logger, logFile, _, err := logging.New()
	if err != nil {
		fatal(err)
	}
	closeLog := func() {
		if closeErr := logFile.Close(); closeErr != nil {
			fmt.Fprintf(os.Stderr, "close Radar log: %v\n", closeErr)
		}
	}
	if *preview {
		previewCtx := phasetiming.WithLogger(context.Background(), logger)
		planningDone := phasetiming.Start(previewCtx, "workspace_planning")
		plan, err := manager.PreviewReconcile(previewCtx, request)
		planningDone()
		if err != nil {
			attributes := []any{"workspace", request.Workspace, "error", err}
			if problem, ok := manager.ReconcileErrorDetails(err); ok {
				attributes = append(attributes, "reason", problem.Reason, "path", problem.Path, "change_count", problem.ChangeCount)
			}
			logger.Error("workspace reconciliation preview failed", attributes...)
			closeLog()
			fatal(err)
		}
		plan.AutoConfirm = cfg.Workspace.AutoConfirm
		logger.Info("workspace reconciliation planned",
			"workspace_id", plan.WorkspaceID, "workspace_name", plan.WorkspaceName,
			"plan_id", plan.PlanID, "revision", plan.Revision, "change_count", len(plan.Changes), "auto_confirm", plan.AutoConfirm,
			"effective_mount_count", plan.EffectiveMountCount)
		closeLog()
		printResult(plan)
		return
	}
	result, err := manager.ApplyReconcile(context.Background(), logger, request)
	if result.Plan != nil {
		result.Plan.AutoConfirm = cfg.Workspace.AutoConfirm
	}
	if err != nil || result.OK || result.Retryable || result.WorktreesAdded > 0 || result.WorktreesRemoved > 0 {
		result.ResourceRefreshPending = true
		refreshDone := phasetiming.Start(phasetiming.WithLogger(context.Background(), logger), "post_mutation_publication")
		if err := notifyResourceMutation(protocol.ResourceMutation{WorkspaceID: result.WorkspaceID}); err != nil {
			warning := "workspace mutation completed, but Radar could not mark its resource list pending refresh: " + err.Error()
			if result.Warning == "" {
				result.Warning = warning
			} else {
				result.Warning += "; " + warning
			}
		}
		refreshDone()
	}
	closeLog()
	if err != nil {
		fatal(err)
	}
	printResult(result)
}

func notifyResourceMutation(target protocol.ResourceMutation) error {
	path, err := socket.Path()
	if err != nil {
		return err
	}
	response, err := client.ReportResourceMutation(path, target)
	if err != nil {
		return err
	}
	if !response.OK {
		return errors.New(response.Error)
	}
	return nil
}

func runWorkspaceContext(args []string) {
	flags := outputFlags("radar workspace-context")
	current := flags.String("workspace", "", "path inside the current Radar workspace")
	registrationOnly := flags.Bool("registration-only", false, "only check registered workspace membership, without inspecting Git or sandbox resources")
	resourcesOnly := flags.Bool("resources-only", false, "inspect fresh member instructions, skills and sandbox routing for lifecycle hooks, without a reconciliation revision")
	_ = parseFlags(flags, args)
	if flags.NArg() != 0 {
		workspaceContextUsage()
		os.Exit(2)
	}
	if *registrationOnly && *resourcesOnly {
		fatal(errors.New("choose one workspace context projection"))
	}
	manager, err := app.DefaultIntegrations().WorkspaceManager()
	if err != nil {
		fatal(err)
	}
	if *registrationOnly {
		registration, found, err := manager.RegisteredWorkspace(*current)
		if err != nil {
			fatal(err)
		}
		printResult(registrationResult{Registered: found, WorkspacePath: registration.Path})
		return
	}
	cfg, err := config.Load()
	if err != nil {
		fatal(err)
	}
	if *resourcesOnly {
		result, err := manager.InspectWorkspaceResources(context.Background(), *current, manager.ExpandPath(cfg.Workspace.RootDir))
		if err != nil {
			fatal(err)
		}
		printResult(result)
		return
	}
	result, err := manager.InspectWorkspace(context.Background(), *current, manager.ExpandPath(cfg.Workspace.RootDir))
	if err != nil {
		fatal(err)
	}
	populateOpeningResources(context.Background(), app.DefaultIntegrations(), &result)
	printResult(result)
}

func runRepositoryRefs(args []string) {
	flags := outputFlags("radar repository-refs")
	repo := flags.String("repo", "", "repository path")
	_ = parseFlags(flags, args)
	if flags.NArg() != 0 || strings.TrimSpace(*repo) == "" {
		repositoryRefsUsage()
		os.Exit(2)
	}
	manager, err := app.DefaultIntegrations().WorkspaceManager()
	if err != nil {
		fatal(err)
	}
	result, err := manager.InspectRepositoryRefs(context.Background(), *repo)
	if err != nil {
		fatal(err)
	}
	printResult(result)
}

func runFork(args []string) {
	flags := outputFlags("radar fork")
	_ = parseFlags(flags, args)
	if flags.NArg() != 0 {
		forkUsage()
		os.Exit(2)
	}
	rejectJSON("fork")
	runTUIWithMode("fork")
}

func runCleanup(args []string) {
	args = positionalArgs("cleanup", args, 1)
	taskID, err := strconv.Atoi(args[0])
	if err != nil || taskID <= 0 {
		cleanupUsage()
		os.Exit(2)
	}
	path, err := socket.Path()
	if err != nil {
		fatal(err)
	}
	if err := ensureDaemonCurrent(path); err != nil {
		fatal(err)
	}
	response, err := client.CallRequest(path, protocol.Request{Method: "cleanup-preview", TaskID: taskID})
	if err != nil {
		if startErr := startDaemonAndWait(path); startErr != nil {
			fatal(startErr)
		}
		response, err = client.CallRequest(path, protocol.Request{Method: "cleanup-preview", TaskID: taskID})
		if err != nil {
			fatal(err)
		}
	}
	if !response.OK {
		fatal(errors.New(response.Error))
	}
	if response.CleanupPreview == nil {
		fatal(errors.New("cleanup preview response was empty"))
	}
	preview := response.CleanupPreview
	if _, err := app.DefaultIntegrations().EnsureAuthentication(context.Background(), integration.AuthenticationRequest{Operation: "cleanup", CleanupTargets: preview.Targets}); err != nil {
		fatal(err)
	}
	fmt.Fprintf(os.Stderr, "Local resources linked to %q:\n", preview.TaskTitle)
	for _, target := range preview.Targets {
		fmt.Fprintln(os.Stderr, "  - "+cleanupTargetDescription(target))
	}
	fmt.Fprintf(os.Stderr, "Clean up all %d local resource(s)? [y/N] ", len(preview.Targets))
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.ToLower(strings.TrimSpace(answer)) != "y" {
		fmt.Fprintln(os.Stderr, "Cleanup cancelled")
		return
	}
	response, err = client.CallRequest(path, protocol.Request{Method: "cleanup", Cleanup: preview})
	if err != nil {
		fatal(err)
	}
	if !response.OK {
		if jsonOutput && response.CleanupResult != nil {
			response.Tasks, response.Sources, response.Summary = nil, nil, nil
			printResult(response)
			os.Exit(1)
		}
		fatal(errors.New(response.Error))
	}
	if response.CleanupResult == nil {
		fatal(errors.New("cleanup response was empty"))
	}
	printResult(response.CleanupResult)
}

func runGarbageCollection(args []string) {
	positionalArgs("gc", args, 0)
	path, err := socket.Path()
	if err != nil {
		fatal(err)
	}
	if err := ensureDaemonCurrent(path); err != nil {
		fatal(err)
	}
	response, err := requestWithDaemonStartup(path, protocol.Request{Method: "gc"}, startDaemonAndWait)
	if err != nil {
		fatal(err)
	}
	if !response.OK {
		fatal(errors.New(response.Error))
	}
	if response.GarbageCollectionResult == nil {
		fatal(errors.New("garbage collection response was empty"))
	}
	printResult(response.GarbageCollectionResult)
}

func runDaemon() {
	if pids, err := process.DaemonPIDs(); err == nil && len(pids) > 0 {
		fmt.Fprintf(os.Stderr, "radar daemon already running: %v\n", pids)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger, file, logPath, err := logging.New()
	if err != nil {
		fatal(err)
	}
	defer file.Close()

	path, err := socket.Path()
	if err != nil {
		logger.Error("could not determine socket path", "error", err)
		fatal(err)
	}

	fmt.Fprintf(os.Stderr, "radar daemon starting on %s\n", path)
	fmt.Fprintf(os.Stderr, "radar daemon logging to %s\n", logPath)
	pidPath, err := process.WritePID()
	if err != nil {
		logger.Error("could not write pid file", "error", err)
		fatal(err)
	}
	defer os.Remove(pidPath)

	logger.Info("daemon starting", "socket", path, "log", logPath, "pid", os.Getpid(), "pid_file", pidPath, "version", version.Current())

	statePath, e := state.Path()
	if e != nil {
		fatal(e)
	}
	stateLock, e := taskdb.Lock(statePath, true)
	if e != nil {
		fatal(e)
	}
	defer stateLock.Close()
	if err := app.PrepareTaskState(logger); err != nil {
		logger.Error("could not prepare task state", "error", err)
		fatal(err)
	}
	store, err := state.NewStore(logger)
	if err != nil {
		logger.Error("could not initialize state", "error", err)
		fatal(err)
	}
	if err := app.RecoverTaskMoves(); err != nil {
		fatal(err)
	}
	integrations := app.DefaultIntegrations()
	cleanupService := cleanup.New(integrations.CleanupProviders())
	notificationService := notification.New(logger)
	collectionMu := &sync.Mutex{}
	tasks := taskservice.New(store, logger, integrations).SetOnRefresh(func(previous, current []protocol.Task) {
		notifyActionableTransitions(ctx, previous, current, logger, integrations, notificationService)
	})
	localRefresh := localRefresher(phasetiming.WithLogger(ctx, logger), collectionMu, tasks)
	requestLocal, localDone := localrefresh.Start(ctx, func() {
		if !collectionDisabled() {
			localRefresh()
		}
	})
	defer func() { stop(); <-localDone }()
	tasks.SetLocalRefreshRequest(requestLocal)
	watchDone := watchWorkspacePresence(ctx, store.CollectionTasks, requestLocal, logger)
	defer func() { stop(); <-watchDone }()
	refresh := refresher(ctx, store, logger, collectionMu, integrations, cleanupService, notificationService, tasks)
	garbageCollect := garbageCollector(ctx, store, logger, collectionMu, integrations, cleanupService, notificationService, tasks)
	if collectionDisabled() {
		logger.Info("source collection disabled", "env", "RADAR_DISABLE_COLLECTION")
	} else {
		go refreshLoop(ctx, refresh)
	}

	// Capture precisely the startup profile, not profiles inferred from Pi
	// sessions or whichever project the daemon happened to start inside.
	profile, profileErr := pi.ProfileDir()
	syncPackages := func(ctx context.Context) {
		if profileErr != nil {
			logger.Warn("Pi package synchronization could not resolve startup profile", "error", profileErr)
			return
		}
		syncCtx, cancel := context.WithTimeout(ctx, 22*time.Minute)
		defer cancel()
		if err := pi.SyncPackages(syncCtx, profile, version.Number, logger); err != nil {
			logger.Warn("Pi package synchronization incomplete; retry with radar restart", "profile", profile, "error", err)
		}
	}
	integrations.StartBackground(ctx, tasks.MarkResourceRefreshPending)
	if err := server.New(store, logger, func() { refresh(refreshFull, true) }, resetter(ctx, logger, collectionMu, tasks), garbageCollect, integrations, cleanupService).SetLocalRefresh(localRefresh).SetDiagnosticRefresh(func(refreshCtx context.Context) (collector.Result, error) {
		if collectionDisabled() {
			return collector.Result{}, fmt.Errorf("source collection disabled")
		}
		return tasks.RefreshDiagnostics(refreshCtx)
	}).SetDiagnosticGCGuard(tasks.GuardCleanup).SetResourcePublication(tasks.MarkResourceRefreshPending, tasks.ResourceSnapshot).SetTaskMutation(tasks.MutateTask).SetTaskDeletion(tasks.PreviewDeleteTask, tasks.DeleteTask).SetOnReady(syncPackages).ListenAndServe(ctx, path); err != nil {
		logger.Error("daemon stopped", "error", err)
		fatal(err)
	}
}

func stopDaemon() {
	release, err := operationlock.Acquire(false)
	if err != nil {
		fatal(err)
	}
	defer release()
	pids, _ := process.DaemonPIDs()
	if err := process.Stop(); err != nil {
		fatal(err)
	}
	if len(pids) == 0 {
		printResult(daemonResult{OK: true, Status: "not running", PIDs: pids})
		return
	}
	printResult(daemonResult{OK: true, Status: "stopped", PIDs: pids})
}

func restartDaemon() {
	release, err := operationlock.Acquire(false)
	if err != nil {
		fatal(err)
	}
	defer release()
	if err := restartDaemonAndWait(""); err != nil {
		fatal(err)
	}
	printResult(daemonResult{OK: true, Status: "restarted"})
}

func ensureDaemonCurrent(socketPath string) error {
	release, err := operationlock.Acquire(false)
	if err != nil {
		return err
	}
	defer release()
	if runtime.GOOS == "darwin" {
		if err := version.CheckInstalled(); err != nil {
			return err
		}
	}
	res, callErr := client.Call(socketPath, "version")
	if callErr == nil {
		if res.OK && res.Version == version.Current() {
			return nil
		}
		return restartDaemonAndWait(socketPath)
	}

	pids, pidErr := process.DaemonPIDs()
	if pidErr != nil {
		return pidErr
	}
	if len(pids) > 0 {
		return restartDaemonAndWait(socketPath)
	}
	return nil
}

func restartDaemonAndWait(socketPath string) error {
	_ = process.Stop()
	return startDaemonAndWait(socketPath)
}

func startDaemonAndWait(socketPath string) error {
	if socketPath == "" {
		path, err := socket.Path()
		if err != nil {
			return err
		}
		socketPath = path
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	done, err := startDetached(executable, "daemon")
	if err != nil {
		return err
	}
	deadline := time.Now().Add(daemonStartupTimeout)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			return fmt.Errorf("radar daemon exited during startup (%v); inspect radar logs for migration or initialization errors", err)
		default:
		}
		time.Sleep(50 * time.Millisecond)
		res, err := client.Call(socketPath, "version")
		if err == nil && res.OK && res.Version == version.Current() {
			return nil
		}
	}
	return fmt.Errorf("radar daemon is still starting; inspect radar logs for migration progress before retrying")
}

// One-time migrations can take longer than ordinary daemon initialization.
const daemonStartupTimeout = 2 * time.Minute

func startDetached(name string, args ...string) (<-chan error, error) {
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer devNull.Close()

	process, err := os.StartProcess(name, append([]string{name}, args...), &os.ProcAttr{
		Files: []*os.File{devNull, devNull, devNull},
		Sys:   &syscall.SysProcAttr{Setsid: true},
	})
	if err != nil {
		return nil, err
	}
	// Reap while this parent remains alive (notably a long-lived TUI). If the
	// parent exits first, the detached daemon is adopted by the OS.
	done := make(chan error, 1)
	go func() {
		status, err := process.Wait()
		if err == nil && !status.Success() {
			err = fmt.Errorf("%s", status)
		}
		done <- err
	}()
	return done, nil
}

type refreshScope string

const (
	refreshFull          refreshScope = "full"
	refreshLocal         refreshScope = "local"
	localRefreshInterval              = 15 * time.Second
	fullRefreshInterval               = 2 * time.Minute
)

func collectionDisabled() bool {
	return os.Getenv("RADAR_DISABLE_COLLECTION") == "1"
}

func refresher(ctx context.Context, store *state.Store, logger *slog.Logger, mu *sync.Mutex, integrations integration.Registry, cleanupService cleanup.Service, notificationService notification.Service, tasks *taskservice.Service) func(refreshScope, bool) {
	var requestMu sync.Mutex
	var fullDone chan struct{}
	var lastFullRefresh time.Time
	var lastWorkspaceGC time.Time
	var sweep *workspacegc.Sweep
	var sweepResult workspacegc.Result
	freshResources := func() bool { return !tasks.ResourceSnapshot().ResourceRefreshPending }

	return func(scope refreshScope, force bool) {
		if collectionDisabled() {
			logger.Debug("refresh skipped; source collection disabled", "scope", scope, "force", force)
			return
		}
		if scope == refreshFull {
			requestMu.Lock()
			if fullDone != nil {
				done := fullDone
				requestMu.Unlock()
				logger.Debug("full refresh coalesced")
				select {
				case <-done:
				case <-ctx.Done():
				}
				return
			}
			if !force && time.Since(lastFullRefresh) < fullRefreshInterval {
				requestMu.Unlock()
				logger.Debug("full refresh skipped; recently refreshed")
				return
			}
			fullDone = make(chan struct{})
			lastFullRefresh = time.Now()
			requestMu.Unlock()
			defer func() {
				requestMu.Lock()
				close(fullDone)
				fullDone = nil
				requestMu.Unlock()
			}()
		} else {
			mu.Lock()
		}

		logger.Debug("refresh started", "scope", scope, "force", force)
		var result collector.Result
		if scope == refreshFull || sweep == nil || !freshResources() {
			result = tasks.Refresh(ctx, scope == refreshLocal)
		} else {
			// A queued local collection may already have published while the
			// sweep was paused. Use that publication rather than reading it
			// again and losing the fresh window to another background change.
			result.Tasks, result.Sources = store.CollectionTasks(), store.Sources()
		}
		// Remote collection never owns the local/cleanup mutex.
		if scope == refreshFull {
			mu.Lock()
		}
		var gcNotification *protocol.GarbageCollectionResult
		if (sweep != nil || time.Since(lastWorkspaceGC) >= time.Hour) && freshResources() {
			started := time.Now()
			var gcErr error
			manager, managerErr := integrations.WorkspaceManager()
			if managerErr != nil {
				gcErr = managerErr
			} else if root, rootErr := manager.DefaultRoot(); rootErr != nil {
				gcErr = rootErr
			} else {
				if sweep == nil {
					sweep = workspacegc.NewSweep(started, freshResources)
				}
				gcResult, err := sweep.Run(ctx, store, cleanupService, logger, workspacegc.Options{WorkspaceRoot: root, GuardExecution: guardCollectedCleanup(tasks, store)})
				sweepResult.Deleted = append(sweepResult.Deleted, gcResult.Deleted...)
				sweepResult.Retired = append(sweepResult.Retired, gcResult.Retired...)
				sweepResult.Skipped = append(sweepResult.Skipped, gcResult.Skipped...)
				tasks.MarkResourceRefreshPending()
				gcErr = err
			}
			if errors.Is(gcErr, workspacegc.ErrResourceRefreshPending) || errors.Is(gcErr, workspacegc.ErrCandidateChanged) {
				// Release the collection mutex before the next refresh. Do not
				// count this as an hourly run or replay candidates already handled.
				logger.Info("workspace gc deferred until it can replan", "reason", gcErr)
			} else {
				lastWorkspaceGC = started
				if gcErr != nil {
					logger.Warn("workspace gc failed", "error", gcErr)
				} else if len(sweepResult.Deleted) > 0 || len(sweepResult.Retired) > 0 {
					converted := garbageCollectionResult(sweepResult)
					gcNotification = &converted
					result = tasks.Refresh(ctx, true)
					logger.Debug("workspace gc refresh finished", "deleted", len(sweepResult.Deleted), "tasks", len(result.Tasks))
				}
				sweep, sweepResult = nil, workspacegc.Result{}
			}
		}
		mu.Unlock()

		if gcNotification != nil {
			notificationService.NotifyGarbageCollection(ctx, *gcNotification)
		}
		logger.Debug("refresh finished", "scope", scope, "tasks", len(result.Tasks), "sources", len(result.Sources))
	}
}

func localRefresher(ctx context.Context, mu *sync.Mutex, tasks *taskservice.Service) func() {
	return func() {
		lockDone := phasetiming.Start(ctx, "collection_lock_wait")
		mu.Lock()
		lockDone()
		defer mu.Unlock()
		defer phasetiming.Start(ctx, "local_collection")()
		tasks.Refresh(ctx, true)
	}
}

func garbageCollector(ctx context.Context, store *state.Store, logger *slog.Logger, mu *sync.Mutex, integrations integration.Registry, cleanupService cleanup.Service, notificationService notification.Service, tasks *taskservice.Service) func() (protocol.GarbageCollectionResult, error) {
	return func() (protocol.GarbageCollectionResult, error) {
		mu.Lock()

		manager, err := integrations.WorkspaceManager()
		if err != nil {
			mu.Unlock()
			return protocol.GarbageCollectionResult{}, err
		}
		root, err := manager.DefaultRoot()
		if err != nil {
			mu.Unlock()
			return protocol.GarbageCollectionResult{}, err
		}
		result, err := workspacegc.Run(ctx, store, cleanupService, logger, time.Now(), workspacegc.Options{WorkspaceRoot: root, IgnoreRetention: true, GuardExecution: guardCollectedCleanup(tasks, store)})
		tasks.MarkResourceRefreshPending()
		converted := garbageCollectionResult(result)
		converted.ResourceRefreshPending = true
		if err != nil {
			mu.Unlock()
			return converted, err
		}
		mu.Unlock()
		notificationService.NotifyGarbageCollection(ctx, converted)
		return converted, nil
	}
}

// Automatic cleanup consumes the collected resource graph. A pending graph
// cannot authorize another deletion; explicit reconciliation still reads live.
func guardCollectedCleanup(tasks *taskservice.Service, store *state.Store) func(context.Context, protocol.Task, func() error) error {
	return func(ctx context.Context, task protocol.Task, execute func() error) error {
		return tasks.GuardCleanup(ctx, task, func() error {
			if tasks.ResourceSnapshot().ResourceRefreshPending {
				return workspacegc.ErrResourceRefreshPending
			}
			op := store.BeginOperation("gc", task.ID, "")
			err := execute()
			status := "succeeded"
			if err != nil {
				status = "failed"
			}
			store.FinishOperation(op, protocol.ManagedOperation{Status: status, TaskID: task.ID})
			return err
		})
	}
}

func garbageCollectionResult(result workspacegc.Result) protocol.GarbageCollectionResult {
	converted := protocol.GarbageCollectionResult{
		Deleted: make([]protocol.GarbageCollectionItem, 0, len(result.Deleted)),
		Skipped: make([]protocol.GarbageCollectionItem, 0, len(result.Skipped)),
	}
	for _, retired := range result.Retired {
		converted.Retired = append(converted.Retired, protocol.GarbageCollectionItem{TaskID: retired.TaskID, Path: retired.Path})
	}
	for _, deleted := range result.Deleted {
		converted.Deleted = append(converted.Deleted, protocol.GarbageCollectionItem{TaskID: deleted.TaskID, Path: deleted.Path})
	}
	for _, skipped := range result.Skipped {
		converted.Skipped = append(converted.Skipped, protocol.GarbageCollectionItem{TaskID: skipped.TaskID, Path: skipped.Path, Reason: skipped.Reason})
	}
	return converted
}

func notifyActionableTransitions(ctx context.Context, previous, current []protocol.Task, logger *slog.Logger, integrations integration.Registry, notificationService notification.Service) {
	previous = integrations.FilterTasks(previous, logger)
	current = integrations.FilterTasks(current, logger)
	previouslyMuted := make(map[int]bool, len(previous))
	for _, task := range previous {
		previouslyMuted[task.ID] = task.Muted
	}
	eligible := make([]protocol.Task, 0, len(current))
	for _, task := range current {
		// A refresh can span an explicit unmute. It must not turn that
		// preference change into a self-notification, or notify muted work
		// whose underlying source attention remains active.
		if !task.Muted && !previouslyMuted[task.ID] {
			eligible = append(eligible, task)
		}
	}
	notificationService.NotifyTransitions(ctx, previous, eligible)
}

func resetter(ctx context.Context, logger *slog.Logger, mu *sync.Mutex, tasks *taskservice.Service) func() error {
	return func() error {
		mu.Lock()
		defer mu.Unlock()

		logger.Debug("reset started")
		if err := tasks.Reset(); err != nil {
			return err
		}
		if collectionDisabled() {
			logger.Debug("reset finished without collection; source collection disabled")
			return nil
		}
		result := tasks.Refresh(ctx, false)
		logger.Debug("reset finished", "tasks", len(result.Tasks), "sources", len(result.Sources))
		return nil
	}
}

func refreshLoop(ctx context.Context, refresh func(refreshScope, bool)) {
	// One worker per scope prevents either cadence from waiting for the other,
	// without spawning a goroutine or queuing a refresh for every missed tick.
	var workers sync.WaitGroup
	workers.Go(func() {
		ticker := time.NewTicker(fullRefreshInterval)
		defer ticker.Stop()
		refresh(refreshFull, false)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				refresh(refreshFull, false)
			}
		}
	})
	workers.Go(func() {
		ticker := time.NewTicker(localRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				refresh(refreshLocal, false)
			}
		}
	})
	workers.Wait()
}

func callDaemon(method string) {
	path, err := socket.Path()
	if err != nil {
		fatal(err)
	}

	if err := ensureDaemonCurrent(path); err != nil {
		fatal(err)
	}

	res, err := client.Call(path, method)
	if err != nil {
		fatal(err)
	}
	if !res.OK {
		fatal(errors.New(res.Error))
	}

	if jsonOutput {
		printResult(res)
	} else {
		if err := writeDaemonResult(os.Stdout, method, res); err != nil {
			fatal(err)
		}
	}
}

func printLogPath() {
	path, err := logging.Path()
	if err != nil {
		fatal(err)
	}
	printResult(pathResult{Path: path})
}

func printStatePath() {
	path, err := state.Path()
	if err != nil {
		fatal(err)
	}
	printResult(pathResult{Path: path})
}

func printConfigPath() {
	path, err := config.Path()
	if err != nil {
		fatal(err)
	}
	printResult(pathResult{Path: path})
}

func printRateLimit() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	reporter, err := app.DefaultIntegrations().RateLimitReporter()
	if err != nil {
		fatal(err)
	}
	summary, err := reporter.RateLimitSummary(context.Background(), logger)
	if err != nil {
		fatal(err)
	}
	printResult(rateLimitResult{Summary: summary})
}

func printVersion() {
	if jsonOutput {
		printResult(map[string]string{"version": version.Number, "commit": version.Commit, "built": version.Date})
	} else {
		fmt.Println(version.Text())
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: radar [--json] [command]

Interactive:
  radar                         open the terminal UI

Tasks:
  radar task create --title <title>
  radar task done <task-id>
  radar task reopen <task-id>
  radar task mute <task-id>
  radar task unmute <task-id>
  radar task delete <task-id>
  radar task priority <task-id> low|normal|urgent
  radar task title <task-id> <title>
  radar task note <task-id> <absolute-note-path>

Workspaces:
  radar create
  radar create --repo <repo> --base <branch> --name <name>
  radar create --prepare-only --name <name> [--repo <repo> --base <revision>] [--workspace <path>] [--preview]
  radar reconcile-workspace --request <json> [--workspace <path>] [--preview]
  radar recreate-sandboxes [--workspace <path>] [--preview] [--yes]
  radar feedback-diagnostics --workspace <feedback-workspace> --section overview|tasks|workspaces|source_refs|bindings|workspace_resources|agents|agent_schedules|gc_plan|runtime_probe|agent_probe|retirement_preview|cleanup_preview|integrations|logs --json
  radar workspace-context [--workspace <path>]
  radar clone-repository --request <json> [--workspace <path>] [--preview | --plan <id>]
  radar open-resource --request <json> [--workspace <path>] [--preview | --plan <id>]
  radar repository-refs --repo <repo>
  radar fork
  radar cleanup <task-id>
  radar gc

Durable agents:
  radar agent add <module> --id <id> --workspace <path> [--config <json-file>]
  radar agent list
  radar agent inspect|start|stop|restart|remove|logs|token <id>
  radar agent emit <id> --source <source> --event-id <id>  (JSON payload on stdin)
  radar agent message <id> <text> --revision <n> [--event-id <id>]
  radar agent action <id> <action> [text] --revision <n> [--event-id <id>]
  radar agent conversation <id> <conversation-id>
  radar agent serve [--listen 127.0.0.1:7433]

Daemon and status:
  radar daemon
  radar status
  radar tasks
  radar refresh
  radar reset
  radar stop
  radar restart

Setup and maintenance:
  radar setup
  radar setup notifications  macOS: optional notifier setup/test
  radar update               macOS: review, adopt/update, or recover a release

Other:
  radar ack <task-id>
  radar log-path
  radar repair-task-links [--apply plan.json --backup /new/backup.db] [--json]
  radar migrate-state [--apply|--resume|--rollback]
  radar state-backup <destination.db>
  radar state-export
  radar state-path
  radar config-path
  radar rate-limit
  radar version
  radar documentation [--topic <source>] [--json]

Manuals: man radar; man radar-config

Output:
  Human-readable output is the default, including when piped.
  Add --json before the command or after its arguments for machine-readable output.
  Path commands print a bare path by default. Activity publication is silent.
  Interactive UI, setup, update, fork, and daemon modes do not support --json.
  --json does not bypass confirmation for cleanup, task deletion, or sandbox recreation.

Examples:
  radar tasks
  radar tasks --json | jq '.tasks // [] | .[].title'
  radar task done 42 --json
  radar workspace-context --json`)
}

func taskUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar task create --title <title>
       radar task done <task-id>
       radar task reopen <task-id>
       radar task mute <task-id>
       radar task unmute <task-id>
       radar task delete <task-id>
       radar task priority <task-id> low|normal|urgent
       radar task title <task-id> <title>
       radar task note <task-id> <absolute-note-path>

Add --json for machine-readable results. Deletion still requires confirmation.`)
}

func createUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar create
       radar create --name <name>
       radar create --repo <repo> --base <branch> --name <name>

Options:
  --repo   repository path
  --base   base branch or revision, for example origin/main
  --name   workspace name; also used to derive a sanitized branch name
  --json   print machine-readable output; requires --name`)
}

func reconcileWorkspaceUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar reconcile-workspace [--workspace <path>] --request <json> [--preview]

The request contains the revision and complete desired worktree/sandbox state. Preview and apply print readable summaries; add --json for machine-readable plans and results. --workspace defaults to the process working directory.`)
}

func workspaceContextUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar workspace-context [--workspace <path>] [--registration-only | --resources-only]

Print the current logical Radar workspace, its member worktrees, and discovered repositories. Add --json for the complete machine-readable state.
With --registration-only, only report registered and workspace_path without inspecting host resources.
With --resources-only, reread member instructions/skills and owned sandbox routing without Git status, ports, repository discovery, opening resources, or a reconciliation revision.`)
}

func repositoryRefsUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar repository-refs --repo <repo>

Try to fetch and prune origin, then print branch and checkout information. Add --json for machine-readable output.
If the fetch fails, locally cached refs are returned with a warning.`)
}

func forkUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar fork

Fork the current tmux workspace into a sibling workspace and fork its Pi session.`)
}

func cleanupTargetDescription(target protocol.CleanupTarget) string {
	if target.Description != "" {
		return target.Description
	}
	if target.Title != "" {
		return target.Title
	}
	return target.Source
}

func cleanupUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar cleanup <task-id>

Clean up every local worktree, tmux session, and SBX sandbox linked to the task.`)
}

func garbageCollectionUsage() {
	fmt.Fprintln(os.Stderr, `usage: radar gc

Garbage-collect eligible local workspaces using the conservative automatic cleanup rules.`)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, fatalMessage(err))
	os.Exit(1)
}

func fatalMessage(err error) string {
	if !jsonOutput {
		return "radar: " + err.Error()
	}
	if manager, managerErr := app.DefaultIntegrations().WorkspaceManager(); managerErr == nil {
		if problem, ok := manager.ReconcileErrorDetails(err); ok {
			if data, marshalErr := json.Marshal(problem); marshalErr == nil {
				return string(data)
			}
		}
	}
	data, _ := json.Marshal(map[string]string{"error": err.Error()})
	return string(data)
}

func ensureOnboarding(checkTools bool) {
	needed, err := onboarding.Needed()
	if err != nil {
		fatal(err)
	}
	// Only dashboard entry checks PATH on every launch. Scripted create, JSON,
	// informational commands and the daemon retain their existing behavior.
	if !needed && checkTools {
		if missing := onboarding.MissingTools(); len(missing) > 0 {
			needed = true
		}
	}
	if needed {
		if jsonOutput {
			fatal(errors.New("setup required; run radar setup before requesting JSON output"))
		}
		runOnboarding()
	}
}

func runOnboarding() {
	if err := onboarding.Run(app.DefaultIntegrations()); err != nil {
		if errors.Is(err, onboarding.ErrToolsNotReady) {
			// Setup already printed the tool statuses and repair instructions.
			os.Exit(1)
		}
		if errors.Is(err, onboarding.ErrAborted) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fatal(err)
	}
	if runtime.GOOS == "darwin" {
		if err := notification.Setup(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "Notification setup deferred:", err)
		}
	}
}
