package workspace

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"radar/internal/command"
	"radar/internal/integration"
	obsidiansettings "radar/internal/integration/obsidian/settings"
	"radar/internal/integration/sbx/auth"
	sbxclient "radar/internal/integration/sbx/client"
	sbxsettings "radar/internal/integration/sbx/settings"
	sessionlayout "radar/internal/integration/tmux/layout"
	"radar/internal/integration/tmux/sessionlease"
	"radar/internal/integration/workspace/group"
	"radar/internal/operationlock"
	"radar/internal/phasetiming"
	"radar/internal/pi"
	"radar/internal/taskdb"
	"radar/internal/workspacelease"
)

var invalidWorkspaceNameCharacters = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

var workspaceGOOS = runtime.GOOS
var workspaceWSL = sbxclient.IsWSL()

const maxSandboxNameLength = 63
const sandboxNameHashLength = 8
const maxWorktreeDirectoryNameLength = 120
const worktreeDirectoryHashLength = 8

type Runner interface {
	LookPath(name string) error
	Run(ctx context.Context, cwd string, name string, args ...string) (string, error)
}

type ExecRunner struct{}

func (ExecRunner) LookPath(name string) error {
	_, err := exec.LookPath(name)
	return err
}

func (ExecRunner) Run(ctx context.Context, cwd string, name string, args ...string) (string, error) {
	if name == "sbx" || name == "sbx.exe" || name == "wslpath" {
		return (sbxclient.ExecRunner{}).Run(ctx, cwd, name, args...)
	}
	candidates := commandCandidates(name)
	if len(candidates) == 0 {
		candidates = []string{name}
	}
	formatErrors := make([]error, 0)
	for _, candidate := range candidates {
		cmd := command.CommandContext(ctx, candidate, args...)
		cmd.Dir = cwd
		output, err := cmd.CombinedOutput()
		if err == nil {
			return strings.TrimSpace(string(output)), nil
		}
		if ctx.Err() != nil {
			return "", commandError(name, args, output, ctx.Err())
		}
		if errors.Is(err, syscall.ENOEXEC) && candidate != name {
			formatErrors = append(formatErrors, fmt.Errorf("%s: %w", candidate, err))
			continue
		}
		return "", commandError(name, args, output, err)
	}
	return "", commandError(name, args, nil, errors.Join(formatErrors...))
}

func commandCandidates(name string) []string {
	if strings.Contains(name, string(os.PathSeparator)) {
		return []string{name}
	}
	seen := map[string]bool{}
	candidates := make([]string, 0)
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		candidate := filepath.Join(dir, name)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		info, err := os.Stat(candidate)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		candidates = append(candidates, candidate)
	}
	return candidates
}

func commandError(name string, args []string, output []byte, err error) error {
	detail := strings.TrimSpace(string(output))
	if detail != "" {
		detail += "\n"
	}
	return fmt.Errorf("%s %s failed: %s%w", name, strings.Join(args, " "), detail, err)
}

type CreateOptions struct {
	Feedback                bool
	FeedbackOrigin          string
	PrepareOnly             bool
	Worktrees               []DesiredWorkspaceWorktree
	Note                    *DesiredWorkspaceNote
	NoteAuthor              integration.WorkspaceNoteAuthor
	ExpectedPlanID          string
	Repo                    string
	BranchMode              integration.WorkspaceBranchMode
	Name                    string
	Branch                  string
	Base                    string
	Path                    string
	SessionName             string
	WorkspaceRoot           string
	Model                   string
	Thinking                string
	Sandbox                 bool
	SandboxKitName          string
	SandboxKitPath          string
	SandboxEnvFile          string
	SandboxReadyCommand     []string
	AdditionalSandboxMounts []string
	Tmux                    sessionlayout.Config
	Switch                  bool
	ForkPiSession           string
	TaskLinkingKey          string
	NotePath                string

	// Only initial agent-add recovery may plan its retained unregistered
	// anchor. Native acceptance still checks the original binding and note.
	agentCreationRecovery bool
}

type Workspace struct {
	Name        string `json:"name,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Base        string `json:"base,omitempty"`
	Repo        string `json:"repo,omitempty"`
	Path        string `json:"path"`
	SessionName string `json:"session_name"`
	SandboxName string `json:"sandbox_name,omitempty"`
	Warning     string `json:"warning,omitempty"`
}

type CreateSessionOptions struct {
	Path                    string
	SessionName             string
	TaskLinkingKey          string
	InitialPrompt           string
	Environment             map[string]string
	Model                   string
	Thinking                string
	Sandbox                 bool
	SandboxKitName          string
	SandboxKitPath          string
	SandboxEnvFile          string
	SandboxReadyCommand     []string
	AdditionalSandboxMounts []string
	SandboxName             string
	Tmux                    sessionlayout.Config
	Switch                  bool
}

func OpenRegisteredWorkspace(ctx context.Context, runner Runner, current string, switchClient bool) (Workspace, error) {
	if err := ctx.Err(); err != nil {
		return Workspace{}, err
	}
	releaseOperation, err := operationlock.Acquire(false)
	if err != nil {
		return Workspace{}, err
	}
	defer releaseOperation()
	root, group, found, err := RegisteredWorkspace(current, "")
	if err != nil {
		return Workspace{}, err
	}
	if !found {
		return Workspace{}, fmt.Errorf("no registered Radar workspace contains %s", current)
	}
	release, err := acquireWorkspaceLeases(ctx, group)
	if err != nil {
		return Workspace{}, err
	}
	defer release()
	if _, err := activationRegistration(ctx, root, current, group); err != nil {
		return Workspace{}, err
	}
	// Entering a live session is navigation, not runtime recovery. Keep it
	// independent of note locks, filesystem repairs and SBX readiness checks,
	// but hold matching cleanup leases until the native call returns.
	_, sessionErr := runner.Run(ctx, "", "tmux", "has-session", "-t", "="+group.SessionName)
	session := newWorkspaceSession(group.SessionName)
	defer session.close()
	if err := session.admit(ctx, runner); err != nil {
		return Workspace{}, err
	}
	if (sessionErr == nil) != (session.identity.ID != "") {
		return Workspace{}, fmt.Errorf("tmux session changed before recovery; refresh and retry")
	}
	if _, err := activationRegistration(ctx, root, current, group); err != nil {
		return Workspace{}, err
	}
	if sessionErr == nil {
		if switchClient {
			if err := session.switchClient(ctx, runner, ""); err != nil {
				return Workspace{}, err
			}
		}
		return Workspace{Name: group.Name, Path: group.Path, SessionName: group.SessionName, SandboxName: sandboxName(group)}, nil
	}
	var result Workspace
	err = workspacegroup.WithNoteLock(root, func() error {
		var err error
		result, err = openRegisteredWorkspaceAt(ctx, runner, root, current, group, switchClient, session)
		return err
	})
	return result, err
}

// Re-read registration under the creation/cleanup lock. Read-only inspection
// remains independent so the early Pi conversation can load its context.
func openRegisteredWorkspaceAt(ctx context.Context, runner Runner, root, current string, expected workspacegroup.Workspace, switchClient bool, session *workspaceSession) (Workspace, error) {
	group, err := activationRegistration(ctx, root, current, expected)
	if err != nil {
		return Workspace{}, err
	}
	createdSession, createdSandbox, err := startWorkspaceRuntime(ctx, runner, group, "", session)
	if err != nil {
		if !isSandboxReadinessError(err) && !isWorkspacePaneError(err) {
			rollbackWorkspaceRuntime(ctx, runner, group, createdSession, createdSandbox, session)
		}
		return Workspace{}, err
	}
	if switchClient {
		if _, err := session.run(ctx, runner, group.Path, "switch-client", "-t", session.identity.ID); err != nil {
			return Workspace{}, err
		}
	}
	return Workspace{Name: group.Name, Path: group.Path, SessionName: group.SessionName, SandboxName: sandboxName(group)}, nil
}

func openRegisteredWorkspace(ctx context.Context, runner Runner, root string, group workspacegroup.Workspace, options CreateOptions, repository, branch string) (Workspace, error) {
	// Create(existing) is activation too. The note transaction does not exclude
	// cleanup's earlier runtime/member providers; match their complete bundle
	// admission before probing, recovering or switching the registered runtime.
	release, err := acquireWorkspaceLeases(ctx, group)
	if err != nil {
		return Workspace{}, err
	}
	defer release()
	if _, err := activationRegistration(ctx, root, group.Path, group); err != nil {
		return Workspace{}, err
	}
	expected := group
	if options.NotePath != "" && group.NotePath != "" && !sameCleanPath(options.NotePath, group.NotePath) {
		return Workspace{}, fmt.Errorf("workspace note cannot be replaced")
	}
	if options.TaskLinkingKey != "" && options.TaskLinkingKey != group.NoteKey() {
		if err := validateTaskLink(group.Path, group.TaskLinkingKey, options.TaskLinkingKey); err != nil {
			return Workspace{}, err
		}
	}
	if group.TaskLinkingKey == "" && group.NotePath == "" {
		group.TaskLinkingKey = strings.TrimSpace(options.TaskLinkingKey)
	}
	if options.NotePath != "" && group.NotePath == "" {
		return Workspace{}, fmt.Errorf("attach the note through workspace reconciliation")
	}
	session := newWorkspaceSession(group.SessionName)
	defer session.close()
	if _, err := session.probe(ctx, runner, group.Path); err != nil {
		return Workspace{}, err
	}
	if _, err := activationRegistration(ctx, root, expected.Path, expected); err != nil {
		return Workspace{}, err
	}
	if err := registerWorkspace(root, group); err != nil {
		return Workspace{}, err
	}
	createdSession, createdSandbox, err := startWorkspaceRuntime(ctx, runner, group, options.ForkPiSession, session)
	if err != nil {
		if !isSandboxReadinessError(err) && !isWorkspacePaneError(err) {
			rollbackWorkspaceRuntime(ctx, runner, group, createdSession, createdSandbox, session)
		}
		return Workspace{}, err
	}
	if options.Switch {
		if _, err := session.run(ctx, runner, group.Path, "switch-client", "-t", session.identity.ID); err != nil {
			return Workspace{}, err
		}
	}
	return Workspace{Name: group.Name, Branch: branch, Repo: repository, Path: group.Path, SessionName: group.SessionName, SandboxName: sandboxName(group)}, nil
}

func rollbackWorkspaceRuntime(ctx context.Context, runner Runner, group workspacegroup.Workspace, createdSession, sandbox bool, session *workspaceSession) {
	if createdSession {
		session.afterFailure(ctx, runner, group.Path, 2*time.Second, "kill-session", "-t", session.identity.ID)
	}
	if sandbox && group.Sandbox != nil {
		_, _ = stopSandbox(ctx, runner, group.Path, group.Sandbox.Name)
	}
}

func createAnchorDirectory(root, anchor string) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(anchor, 0o755); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("workspace anchor is occupied by unrelated content: %s", anchor)
		}
		return err
	}
	return nil
}

func removeManagedNoteLink(anchor string) {
	path := filepath.Join(anchor, "notes.md")
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		_ = os.Remove(path)
	}
}

func removeEmptyAnchor(anchor string) { _ = os.Remove(anchor) }

func workspaceRoot(configured string) (string, error) {
	root := strings.TrimSpace(configured)
	var err error
	if root == "" {
		root, err = DefaultRoot()
		if err != nil {
			return "", err
		}
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.Clean(root), nil
}

func canonicalRepository(ctx context.Context, runner Runner, repository string) (string, error) {
	path, err := runner.Run(ctx, repository, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	path, err = filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return "", err
	}
	return filepath.Clean(path), nil
}

func cleanOptionalAbsolutePath(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(absolute)
}

var errWorkspaceNoteLinkOccupied = errors.New("Radar managed note path is occupied")

func ensureNoteLink(anchor, notePath string) error {
	notePath = cleanOptionalAbsolutePath(notePath)
	if err := obsidiansettings.ValidateWorkspaceNote(notePath); err != nil {
		return err
	}
	info, err := os.Lstat(notePath)
	if err != nil {
		return fmt.Errorf("canonical task note %s: %w", notePath, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("canonical task note must be a regular file: %s", notePath)
	}
	link := filepath.Join(anchor, "notes.md")
	if current, err := os.Readlink(link); err == nil {
		if filepath.Clean(current) == notePath {
			return nil
		}
	} else if !os.IsNotExist(err) {
		// Only a positively identified non-symlink is an occupied-path conflict.
		// An inaccessible or changed entry is still an inspection failure.
		if entry, statErr := os.Lstat(link); statErr == nil && entry.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%w: %s", errWorkspaceNoteLinkOccupied, link)
		}
		return fmt.Errorf("inspect Radar managed note path %s: %w", link, err)
	}
	temporary := filepath.Join(anchor, fmt.Sprintf(".note-%d.tmp", os.Getpid()))
	_ = os.Remove(temporary)
	if err := os.Symlink(notePath, temporary); err != nil {
		return err
	}
	if err := os.Rename(temporary, link); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

// RefreshWorkspaceNote repairs the managed note link after an Obsidian file
// rename. It never searches outside the note's stable task directory.
func RefreshWorkspaceNote(root string, group workspacegroup.Workspace) (workspacegroup.Workspace, error) {
	if group.NotePath == "" {
		return group, nil
	}
	// Collection is normally read-only. A correct link needs no writer
	// admission and remains inspectable while another operation owns the bundle.
	if info, err := os.Lstat(group.NotePath); err == nil && info.Mode().IsRegular() {
		if target, err := os.Readlink(filepath.Join(group.Path, "notes.md")); err == nil && filepath.Clean(target) == group.NotePath {
			return group, nil
		}
	}
	releaseOperation, err := operationlock.Acquire(false)
	if err != nil {
		return group, err
	}
	defer releaseOperation()
	release, err := acquireWorkspaceLeases(context.Background(), group)
	if err != nil {
		return group, err
	}
	defer release()
	if _, err := activationRegistration(context.Background(), root, group.Path, group); err != nil {
		return group, err
	}
	if info, err := os.Lstat(group.NotePath); err == nil && info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return group, ensureNoteLink(group.Path, group.NotePath)
	} else if err != nil && !os.IsNotExist(err) {
		return group, err
	}
	directory := filepath.Dir(group.NotePath)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return group, err
	}
	candidates := make([]string, 0, 1)
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			candidates = append(candidates, filepath.Join(directory, entry.Name()))
		}
	}
	if len(candidates) != 1 {
		return group, fmt.Errorf("canonical task directory %s contains %d Markdown notes", directory, len(candidates))
	}
	expectedID := strings.TrimPrefix(group.NoteKey(), "obsidian:task:")
	if expectedID == group.NoteKey() || expectedID == "" {
		return group, fmt.Errorf("workspace %s has no Obsidian task identity", group.Path)
	}
	task, err := taskdb.Find(expectedID)
	if err != nil {
		return group, err
	}
	if filepath.Dir(task.Path) != directory {
		return group, fmt.Errorf("workspace note directory changed")
	}
	task.Path = candidates[0]
	if err := taskdb.Put(&task); err != nil {
		return group, err
	}

	group.NotePath = filepath.Clean(candidates[0])
	if err := ensureNoteLink(group.Path, group.NotePath); err != nil {
		return group, err
	}
	if err := registerWorkspace(root, group); err != nil {
		return group, err
	}
	return group, nil
}

func managedClient(runner Runner) *sbxclient.Client {
	return sbxclient.NewForPlatform(runner, workspaceGOOS, workspaceWSL)
}

func validateSandboxDependencies(ctx context.Context, runner Runner, enabled bool) error {
	if !enabled {
		return nil
	}
	return managedClient(runner).Preflight(ctx)
}

type sandboxSettings struct {
	Enabled          bool
	Kit              SandboxKitConfig
	AdditionalMounts []string
	EnvFile          string
	ReadyCommand     []string
}

func workspaceSandboxConfig(repoConfig RepoConfig, enabled bool, kitName string, kitPath string, envFile string, readyCommand []string, additionalMounts []string) sandboxSettings {
	settings := sandboxSettings{
		Enabled:      enabled,
		EnvFile:      envFile,
		ReadyCommand: append([]string(nil), readyCommand...),
		Kit: SandboxKitConfig{
			Name: strings.TrimSpace(kitName),
			Path: strings.TrimSpace(kitPath),
		},
		AdditionalMounts: append([]string(nil), additionalMounts...),
	}
	if settings.Kit.Name == "" {
		settings.Kit.Name = sbxsettings.DefaultKitName
	}
	if repoConfig.SBX == nil {
		return settings
	}
	if repoConfig.SBX.Enabled != nil {
		settings.Enabled = *repoConfig.SBX.Enabled
	}
	if repoConfig.SBX.Kit != nil {
		settings.Kit = SandboxKitConfig{
			Name: strings.TrimSpace(repoConfig.SBX.Kit.Name),
			Path: strings.TrimSpace(repoConfig.SBX.Kit.Path),
		}
	}
	if repoConfig.SBX.EnvFile != nil {
		settings.EnvFile = *repoConfig.SBX.EnvFile
	}
	if repoConfig.SBX.ReadyCommand != nil {
		settings.ReadyCommand = append([]string(nil), (*repoConfig.SBX.ReadyCommand)...)
	}
	settings.AdditionalMounts = append(settings.AdditionalMounts, repoConfig.SBX.AdditionalMounts...)
	return settings
}

func normalizeExistingBranch(branch string) string {
	branch = strings.TrimSpace(branch)
	branch = strings.TrimPrefix(branch, "refs/remotes/origin/")
	branch = strings.TrimPrefix(branch, "origin/")
	return strings.TrimPrefix(branch, "refs/heads/")
}

func refExists(ctx context.Context, runner Runner, repo string, ref string) bool {
	_, err := runner.Run(ctx, repo, "git", "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

func isWorkspacePath(path string, root string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return false
	}
	return !strings.Contains(relative, string(os.PathSeparator))
}

func worktreePathForBranch(ctx context.Context, runner Runner, repo string, branch string) (string, bool, error) {
	output, err := runner.Run(ctx, repo, "git", "worktree", "list", "--porcelain")
	if err != nil {
		return "", false, err
	}
	var currentPath string
	var currentBranch string
	flush := func() (string, bool) {
		if currentPath != "" && currentBranch == branch {
			return currentPath, true
		}
		return "", false
	}
	for _, line := range strings.Split(output, "\n") {
		if line == "" {
			if path, ok := flush(); ok {
				return path, true, nil
			}
			currentPath = ""
			currentBranch = ""
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			currentPath = value
		case "branch":
			currentBranch = strings.TrimPrefix(value, "refs/heads/")
		}
	}
	if path, ok := flush(); ok {
		return path, true, nil
	}
	return "", false, nil
}

func CreateSession(ctx context.Context, runner Runner, path string, sessionName string, switchClient bool) (Workspace, error) {
	return CreateSessionWithOptions(ctx, runner, CreateSessionOptions{Path: path, SessionName: sessionName, Switch: switchClient})
}

func CreateSessionWithOptions(ctx context.Context, runner Runner, options CreateSessionOptions) (Workspace, error) {
	if err := ctx.Err(); err != nil {
		return Workspace{}, err
	}
	release, lockErr := operationlock.Acquire(false)
	if lockErr != nil {
		return Workspace{}, lockErr
	}
	defer release()
	if err := runner.LookPath("tmux"); err != nil {
		return Workspace{}, fmt.Errorf("workspace session requires %q: %w", "tmux", err)
	}
	if strings.TrimSpace(options.Path) == "" {
		return Workspace{}, fmt.Errorf("workspace path is required")
	}
	path, err := filepath.Abs(options.Path)
	if err != nil {
		return Workspace{}, err
	}
	// Standalone worktree activation can also switch a live session or create
	// a sandbox. Match cleanup's canonical path lease through either return.
	releasePath, err := workspacelease.AcquireReferences(ctx, path)
	if err != nil {
		return Workspace{}, err
	}
	defer releasePath()
	releaseMutation, err := workspacelease.AcquireMutation(path)
	if err != nil {
		return Workspace{}, err
	}
	defer releaseMutation()
	repoConfig, err := loadRepoConfig(path)
	if err != nil {
		return Workspace{}, err
	}
	if err := pi.ValidateThinking(options.Thinking); err != nil {
		return Workspace{}, err
	}
	if err := sessionlayout.Validate(options.Tmux); err != nil {
		return Workspace{}, err
	}
	sandbox := workspaceSandboxConfig(repoConfig, options.Sandbox, options.SandboxKitName, options.SandboxKitPath, options.SandboxEnvFile, options.SandboxReadyCommand, options.AdditionalSandboxMounts)
	if err := sbxsettings.ValidateReadyCommand(sandbox.ReadyCommand); err != nil {
		return Workspace{}, err
	}
	sandboxName := strings.TrimSpace(options.SandboxName)
	if sandboxName != "" {
		sandbox.Enabled = true
	}
	sessionName := options.SessionName
	if sessionName == "" {
		sessionName = SessionName(filepath.Base(filepath.Dir(path)), filepath.Base(path))
	}
	if sandbox.Enabled && sandboxName == "" {
		sandboxName = SandboxName(filepath.Base(filepath.Dir(path)), filepath.Base(path))
	}
	if sandbox.Enabled {
		releaseSandbox, err := workspacelease.AcquireSandbox(sandboxName, false)
		if err != nil {
			return Workspace{}, err
		}
		defer releaseSandbox()
		releaseMutation, err := workspacelease.AcquireSandboxMutation(sandboxName)
		if err != nil {
			return Workspace{}, err
		}
		defer releaseMutation()
	}
	if err := validateSandboxDependencies(ctx, runner, sandbox.Enabled); err != nil {
		return Workspace{}, err
	}
	_, sessionErr := runner.Run(ctx, "", "tmux", "has-session", "-t", "="+sessionName)
	liveAdmission := sessionlease.New(false)
	defer liveAdmission.Close()
	var live sessionlease.Identity
	live, err = liveAdmission.Admit(ctx, runner, sessionlease.Request{Selector: "=" + sessionName, Name: sessionName, AllowMissing: sessionErr != nil})
	if err != nil {
		return Workspace{}, err
	}
	if sessionErr != nil && live.ID != "" {
		return Workspace{}, fmt.Errorf("tmux session changed before recovery; refresh and retry")
	}
	if sessionErr != nil {
		if err := validateSessionDependencies(runner, options.Tmux); err != nil {
			return Workspace{}, err
		}
	}
	createdSandbox := false
	if sandbox.Enabled && (sessionErr != nil || len(sandbox.ReadyCommand) > 0) {
		if exists, err := sandboxExists(ctx, runner, sandboxName); err != nil {
			return Workspace{}, err
		} else if !exists {
			envFile, err := resolveSandboxEnvFile(sandbox.EnvFile)
			if err != nil {
				return Workspace{}, err
			}
			if err := validateSandboxEnvFile(envFile); err != nil {
				return Workspace{}, err
			}
			// Planning is read-only. Admit all effective mounts (including a
			// linked worktree's external Git directory) before creating any
			// configured directory or provisioning the runtime. Keep that
			// shared deletion admission through readiness and final switching.
			mounts, err := sandboxMounts(ctx, runner, path, sandbox.AdditionalMounts)
			if err != nil {
				return Workspace{}, err
			}
			mountPaths := make([]string, 0, len(mounts))
			for _, mount := range mounts {
				mountPaths = append(mountPaths, strings.TrimSuffix(mount, ":ro"))
			}
			releaseMounts, err := workspacelease.AcquireReferences(ctx, mountPaths...)
			if err != nil {
				return Workspace{}, err
			}
			defer releaseMounts()
			for _, configured := range sandbox.AdditionalMounts {
				if strings.TrimSpace(configured) == "" {
					continue
				}
				mount := filepath.Clean(ExpandPath(strings.TrimSuffix(strings.TrimSpace(configured), ":ro")))
				if err := ctx.Err(); err != nil {
					return Workspace{}, err
				}
				if err := os.MkdirAll(mount, 0o755); err != nil {
					return Workspace{}, fmt.Errorf("create additional sandbox mount %s: %w", mount, err)
				}
			}
			if _, err := startSandboxWithMounts(ctx, runner, path, sandboxName, sandbox.Kit, envFile, mounts); err != nil {
				return Workspace{}, err
			}
			createdSandbox = true
		}
		if err := waitForSandboxReady(ctx, runner, path, &workspacegroup.Sandbox{Name: sandboxName, ReadyCommand: sandbox.ReadyCommand}); err != nil {
			// A provisioned runtime remains available for inspection and retry.
			return Workspace{}, err
		}
	}
	if sessionErr != nil {
		model := options.Model
		if strings.TrimSpace(repoConfig.Model) != "" {
			model = repoConfig.Model
		}
		thinking := options.Thinking
		if strings.TrimSpace(repoConfig.Thinking) != "" {
			thinking = repoConfig.Thinking
		}
		piSessionID := taskPiSessionID(sessionName, options.TaskLinkingKey)
		piArgsText := piArgsWithPrompt(piSessionID, sessionName, model, thinking, "", options.InitialPrompt)
		environment := options.Environment
		if sandbox.Enabled {
			guard, err := pi.RequireSandboxPath()
			if err != nil {
				return Workspace{}, fmt.Errorf("prepare required pi-sbx launch guard: %w", err)
			}
			piArgsText += " --extension " + shellQuote(guard)
			environment = make(map[string]string, len(options.Environment)+1)
			for key, value := range options.Environment {
				environment[key] = value
			}
			environment["PI_SBX_REQUIRED_SANDBOX"] = sandboxName
		}
		live, err = createTmuxWorkspace(ctx, runner, "", path, sessionName, options.Tmux, piArgsText, environment, liveAdmission)
		if err != nil {
			if createdSandbox {
				_, _ = stopSandbox(ctx, runner, path, sandboxName)
			}
			return Workspace{}, err
		}
	}
	if options.Switch {
		err = switchLiveSession(ctx, runner, "", liveAdmission, live)
		if err != nil {
			return Workspace{}, err
		}
	}
	return Workspace{Path: path, SessionName: sessionName, SandboxName: sandboxName}, nil
}

func RemoveSession(ctx context.Context, runner Runner, sessionName string) (Workspace, error) {
	if strings.TrimSpace(sessionName) == "" {
		return Workspace{}, fmt.Errorf("tmux session is required")
	}
	if _, err := runner.Run(ctx, "", "tmux", "has-session", "-t", sessionName); err != nil {
		return Workspace{SessionName: sessionName}, nil
	}
	if _, err := runner.Run(ctx, "", "tmux", "kill-session", "-t", sessionName); err != nil {
		return Workspace{}, err
	}
	return Workspace{SessionName: sessionName}, nil
}

func RemoveWorktree(ctx context.Context, runner Runner, path string, mode integration.CleanupMode) (Workspace, error) {
	defer phasetiming.Start(ctx, "worktree_removal")()
	if mode != integration.CleanupSafe && mode != integration.CleanupConfirmed && mode != integration.CleanupExpired {
		return Workspace{}, fmt.Errorf("invalid worktree cleanup mode")
	}
	if strings.TrimSpace(path) == "" {
		return Workspace{}, fmt.Errorf("workspace path is required")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return Workspace{}, err
	}
	status, err := runner.Run(ctx, "", "git", "-C", path, "status", "--porcelain")
	if ctx.Err() != nil {
		return Workspace{}, ctx.Err()
	}
	// Confirmation authorizes losing unknown local changes, not ownership.
	// Git still performs the actual worktree removal and can refuse it. Safe
	// cleanup and automatic expiry retain their existing inspection blockers.
	if err != nil && mode != integration.CleanupConfirmed {
		return Workspace{}, err
	}
	force := mode.DiscardChanges()
	if status != "" && !force {
		return Workspace{}, fmt.Errorf("workspace has local changes; force is required to clean it up")
	}
	args := []string{"-C", path, "worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	if _, err := runner.Run(ctx, "", "git", args...); err != nil {
		return Workspace{}, err
	}
	return Workspace{Path: path}, nil
}

func WorktreeName(workspaceName string) string {
	name := invalidWorkspaceNameCharacters.ReplaceAllString(workspaceName, "-")
	name = strings.Trim(name, "-_")
	if name == "" {
		return "workspace"
	}
	return name
}

func WorkspaceDirectoryName(workspaceName string) string {
	name := WorktreeName(workspaceName)
	if len(name) <= maxWorktreeDirectoryNameLength {
		return name
	}
	sum := sha1.Sum([]byte(name))
	hash := hex.EncodeToString(sum[:])[:worktreeDirectoryHashLength]
	prefixLength := maxWorktreeDirectoryNameLength - len(hash) - 2
	prefix := strings.TrimRight(name[:prefixLength], "-_")
	return prefix + "--" + hash
}

func WorktreeDirectoryName(repository string, workspaceName string) string {
	name := WorktreeName(filepath.Base(filepath.Clean(repository)) + "--" + workspaceName)
	if len(name) <= maxWorktreeDirectoryNameLength {
		return name
	}
	sum := sha1.Sum([]byte(name))
	hash := hex.EncodeToString(sum[:])[:worktreeDirectoryHashLength]
	prefixLength := maxWorktreeDirectoryNameLength - len(hash) - 2
	prefix := strings.TrimRight(name[:prefixLength], "-_")
	return prefix + "--" + hash
}

func BranchName(workspaceName string) string {
	name := WorktreeName(workspaceName)
	if name == "HEAD" {
		return "workspace-HEAD"
	}
	return name
}

func SessionName(repoName string, workspaceName string) string {
	return WorktreeName(repoName + "-" + workspaceName)
}

func SandboxName(repoName string, workspaceName string) string {
	slug := WorktreeName(workspaceName)
	hash := sandboxNameHash(repoName, workspaceName)
	suffixLength := 1 + len(hash)
	maxSlugLength := maxSandboxNameLength - suffixLength
	if len(slug) > maxSlugLength {
		slug = strings.Trim(slug[:maxSlugLength], "-_")
		if slug == "" {
			slug = "workspace"
		}
	}
	return slug + "-" + hash
}

func sandboxNameHash(repoName string, workspaceName string) string {
	sum := sha1.Sum([]byte(WorktreeName(repoName) + "\x00" + WorktreeName(workspaceName)))
	return hex.EncodeToString(sum[:])[:sandboxNameHashLength]
}

func copyConfiguredFiles(source string, target string, names []string) error {
	for _, name := range names {
		from := filepath.Join(source, name)
		to := filepath.Join(target, name)
		if _, err := os.Stat(to); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		info, err := os.Stat(from)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("configured copy path is not a file: %s", from)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := copyFile(from, to, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(source string, target string, mode os.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

func scheduleSetupCommands(ctx context.Context, runner Runner, path string, sessionName string, sandboxName string, commands []string) error {
	return scheduleSetupCommandsNamed(ctx, runner, path, sessionName, sandboxName, "setup", commands)
}

func scheduleSetupCommandsNamed(ctx context.Context, runner Runner, path string, sessionName string, sandboxName string, windowName string, commands []string) error {
	if len(commands) == 0 {
		return nil
	}
	if sandboxName != "" {
		if err := managedClient(runner).Preflight(ctx); err != nil {
			return err
		}
	}
	session := newWorkspaceSession(sessionName)
	defer session.close()
	return scheduleSetupCommandsNamedAfterPreflight(ctx, runner, path, sandboxName, windowName, commands, session)
}

// The caller has freshly preflighted the sandbox for this setup batch.
func scheduleSetupCommandsNamedAfterPreflight(ctx context.Context, runner Runner, path, sandboxName, windowName string, commands []string, session *workspaceSession) error {
	if err := session.admit(ctx, runner); err != nil {
		return err
	}
	args := []string{"new-window", "-t", session.identity.ID + ":", "-d", "-n", windowName, "-c", path, "-P", "-F", "#{window_id} #{pane_id}"}
	if sandboxName != "" {
		client := managedClient(runner)
		executable, err := client.ShellExecutable()
		if err != nil {
			return err
		}
		args = append(args, strings.Join([]string{
			executable + " exec -it --workdir",
			shellQuote(path),
			shellQuote(sandboxName),
			"sh -i",
		}, " "))
	}
	output, err := session.run(ctx, runner, path, args...)
	if err != nil {
		return err
	}
	_, paneID, err := parseTmuxIDs(output)
	if err != nil {
		return err
	}
	if _, err := session.run(ctx, runner, path, "set-option", "-p", "-t", paneID, "remain-on-exit", "off"); err != nil {
		return err
	}
	if _, err := session.run(ctx, runner, path, "send-keys", "-l", "-t", paneID, setupInteractiveCommand(commands)); err != nil {
		return err
	}
	_, err = session.run(ctx, runner, path, "send-keys", "-t", paneID, "Enter")
	return err
}

func setupInteractiveCommand(commands []string) string {
	steps := make([]string, 0, len(commands)+1)
	for _, command := range commands {
		steps = append(steps, "sh -lc "+shellQuote(command))
	}
	steps = append(steps, "exit")
	return strings.Join(steps, " && ")
}

func startSandboxWithMounts(ctx context.Context, runner Runner, path string, name string, kit SandboxKitConfig, envFile string, mounts []string) (string, error) {
	if err := validateSandboxEnvFile(envFile); err != nil {
		return "", err
	}
	args, err := sandboxCreateArgs(path, name, kit, envFile, mounts)
	if err != nil {
		return "", err
	}
	output, err := sbxclient.New(runner).Run(ctx, path, args...)
	if err != nil {
		if envFile != "" {
			return "", sandboxCreateDiagnostic(sbxCommandError(err), envFile)
		}
		return output, sbxCommandError(err)
	}
	return output, nil
}

func sandboxMounts(ctx context.Context, runner Runner, path string, additionalMounts []string) ([]string, error) {
	commonDir, err := runner.Run(ctx, path, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	commonDir = strings.TrimSpace(commonDir)
	if commonDir == "" {
		return nil, fmt.Errorf("git common directory is empty for workspace %s", path)
	}
	mounts := []string{path}
	if !pathContains(path, commonDir) {
		mounts = append(mounts, commonDir)
	}
	for _, configuredMount := range additionalMounts {
		mount := strings.TrimSpace(configuredMount)
		if mount == "" {
			continue
		}
		suffix := ""
		if strings.HasSuffix(mount, ":ro") {
			mount = strings.TrimSuffix(mount, ":ro")
			suffix = ":ro"
		}
		mount = filepath.Clean(ExpandPath(mount))
		if !filepath.IsAbs(mount) {
			return nil, fmt.Errorf("additional sandbox mount %q must be absolute or start with ~/", configuredMount)
		}
		if !containsPath(mounts, mount+suffix) {
			mounts = append(mounts, mount+suffix)
		}
	}
	return mounts, nil
}

func containsPath(paths []string, candidate string) bool {
	for _, path := range paths {
		if filepath.Clean(path) == candidate {
			return true
		}
	}
	return false
}

func pathContains(root string, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func stopSandbox(ctx context.Context, runner Runner, path string, name string) (string, error) {
	client := sbxclient.New(runner)
	if err := client.LookPath(); err != nil {
		return "", err
	}
	output, err := client.Run(ctx, "", "rm", "--force", name)
	if err != nil && strings.Contains(err.Error(), "not found") {
		return output, nil
	}
	if err != nil {
		return output, sbxCommandError(err)
	}
	return output, nil
}

func sandboxExists(ctx context.Context, runner Runner, name string) (bool, error) {
	sandboxes, err := listSandboxes(ctx, runner)
	if err != nil {
		return false, err
	}
	for _, sandbox := range sandboxes {
		if sandbox.Name == name {
			return true, nil
		}
	}
	return false, nil
}

func sbxCommandError(err error) error {
	if err == nil {
		return nil
	}
	if auth.IsRequired(err.Error()) {
		return fmt.Errorf("sbx is not signed in; run sbx login")
	}
	return err
}

func createTmuxWorkspace(ctx context.Context, runner Runner, cwd string, path string, sessionName string, cfg sessionlayout.Config, piArgsText string, environment map[string]string, admission *sessionlease.Set) (sessionlease.Identity, error) {
	return createTmuxWorkspaceWithGates(ctx, runner, cwd, path, sessionName, cfg, piArgsText, environment, false, admission)
}

// The caller owns admission through its last effect, not just construction.
// Return the emitted incarnation for that handoff; never resolve its name anew.
func createTmuxWorkspaceWithGates(ctx context.Context, runner Runner, cwd string, path string, sessionName string, cfg sessionlayout.Config, piArgsText string, environment map[string]string, early bool, admission *sessionlease.Set) (sessionlease.Identity, error) {
	cfg = sessionlayout.WithDefaults(cfg)
	if err := sessionlayout.Validate(cfg); err != nil {
		return sessionlease.Identity{}, err
	}

	live, err := admission.Admit(ctx, runner, sessionlease.Request{Selector: "=" + sessionName, Name: sessionName, AllowMissing: true})
	if err != nil {
		return sessionlease.Identity{}, err
	}
	if live.ID != "" {
		return sessionlease.Identity{}, fmt.Errorf("tmux session %s already exists; refresh before creating its layout", sessionName)
	}
	var createdExpected, createdID string
	cleanup := func(err error) (sessionlease.Identity, error) {
		if createdExpected != "" {
			// Cancellation between pane creation and gate registration must not
			// leave a live pane waiting on an unrecorded, unrecoverable gate.
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			// A failed/canceled admission unwinds its Set. Rollback must freshly
			// admit the identity emitted by this creation, never its reused name.
			rollback := sessionlease.New(false)
			defer rollback.Close()
			original, verifyErr := rollback.Admit(cleanupCtx, runner, sessionlease.Request{Selector: createdID, Name: sessionName, Expected: createdExpected})
			if verifyErr == nil {
				_, _ = runner.Run(cleanupCtx, cwd, "tmux", "kill-session", "-t", original.ID)
			}
		}
		return sessionlease.Identity{}, err
	}
	runAdmitted := func(args ...string) (string, error) {
		current, err := admission.Admit(ctx, runner, sessionlease.Request{Selector: live.ID, Name: live.Name, Expected: live.Key()})
		if err != nil {
			return "", err
		}
		live = current
		return runner.Run(ctx, cwd, "tmux", args...)
	}
	var piWindowID string
	var piPaneID string
	for windowIndex, window := range cfg.Windows {
		firstCommand, firstGate := workspacePaneCommand(path, window.Panes[0].Command, piArgsText, early)
		var output string
		var err error
		if windowIndex == 0 {
			args := []string{"new-session", "-d", "-s", sessionName, "-n", window.Name, "-c", path, "-P", "-F", "#{pid}:#{session_created}:#{session_id} #{window_id} #{pane_id}"}
			keys := make([]string, 0, len(environment))
			for key := range environment {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				args = append(args, "-e", key+"="+environment[key])
			}
			args = append(args, firstCommand)
			output, err = runner.Run(ctx, cwd, "tmux", args...)
			if err == nil {
				fields := strings.Fields(output)
				if len(fields) == 0 {
					return cleanup(fmt.Errorf("created tmux runtime identity is unavailable; inspect it before retrying"))
				}
				identity := strings.Split(fields[0], ":")
				if len(identity) != 3 {
					return cleanup(fmt.Errorf("created tmux runtime identity is unavailable; inspect it before retrying"))
				}
				createdExpected, createdID = "tmux:session:"+fields[0], identity[2]
				live, err = admission.Admit(ctx, runner, sessionlease.Request{Selector: createdID, Name: sessionName, Expected: createdExpected})
				output = strings.Join(fields[1:], " ")
			}
		} else {
			output, err = runAdmitted("new-window", "-t", live.ID+":", "-d", "-n", window.Name, "-c", path, "-P", "-F", "#{window_id} #{pane_id}", firstCommand)
		}
		if err != nil {
			return cleanup(err)
		}
		windowID, firstPaneID, err := parseTmuxIDs(output)
		if err != nil {
			return cleanup(err)
		}
		if firstGate != "" {
			if _, err := runAdmitted("set-option", "-p", "-t", firstPaneID, workspacePaneGateOption, firstGate); err != nil {
				return cleanup(err)
			}
		}
		if strings.Contains(window.Panes[0].Command, sessionlayout.PiArgsPlaceholder) {
			piWindowID = windowID
			piPaneID = firstPaneID
		}

		for _, pane := range window.Panes[1:] {
			command, gate := workspacePaneCommand(path, pane.Command, piArgsText, early)
			output, err := runAdmitted("split-window", "-d", "-t", firstPaneID, "-c", path, "-P", "-F", "#{window_id} #{pane_id}", command)
			if err != nil {
				return cleanup(err)
			}
			paneWindowID, paneID, err := parseTmuxIDs(output)
			if err != nil {
				return cleanup(err)
			}
			if gate != "" {
				if _, err := runAdmitted("set-option", "-p", "-t", paneID, workspacePaneGateOption, gate); err != nil {
					return cleanup(err)
				}
			}
			if strings.Contains(pane.Command, sessionlayout.PiArgsPlaceholder) {
				piWindowID = paneWindowID
				piPaneID = paneID
			}
		}
		layout, err := sessionlayout.NativeLayout(window.Layout)
		if err != nil {
			return cleanup(err)
		}
		if layout != "" {
			if _, err := runAdmitted("select-layout", "-t", windowID, layout); err != nil {
				return cleanup(err)
			}
		}
	}
	if _, err := runAdmitted("select-window", "-t", piWindowID); err != nil {
		return cleanup(err)
	}
	if _, err := runAdmitted("select-pane", "-t", piPaneID); err != nil {
		return cleanup(err)
	}
	return live, nil
}

func parseTmuxIDs(output string) (string, string, error) {
	fields := strings.Fields(output)
	if len(fields) != 2 || !strings.HasPrefix(fields[0], "@") || !strings.HasPrefix(fields[1], "%") {
		return "", "", fmt.Errorf("unexpected tmux pane output %q", output)
	}
	return fields[0], fields[1], nil
}

func expandPiArgs(command string, args string) string {
	return strings.ReplaceAll(command, sessionlayout.PiArgsPlaceholder, args)
}

func taskPiSessionID(sessionName string, taskLinkingKey string) string {
	taskLinkingKey = strings.TrimSpace(taskLinkingKey)
	if taskLinkingKey == "" {
		return sessionName
	}
	sum := sha1.Sum([]byte(taskLinkingKey))
	return "radar-task-" + hex.EncodeToString(sum[:])[:16]
}

func piArgsWithPrompt(sessionID string, name string, model string, thinking string, forkSession string, prompt string) string {
	args := []string{}
	if forkSession != "" {
		args = append(args, "--fork", shellQuote(forkSession))
	}
	if strings.TrimSpace(model) != "" {
		args = append(args, "--model", shellQuote(strings.TrimSpace(model)))
	}
	if strings.TrimSpace(thinking) != "" {
		args = append(args, "--thinking", shellQuote(strings.TrimSpace(thinking)))
	}
	args = append(args, "--session-id", shellQuote(sessionID), "--name", shellQuote(name))
	// Optional UI-only advice runs in Pi's actual environment (including custom
	// agent directories). Cache failures must not prevent the session starting.
	if hint, err := pi.InstallHintPath(); err == nil {
		args = append(args, "--extension", shellQuote(hint))
	}
	if strings.TrimSpace(prompt) != "" {
		args = append(args, shellQuote(strings.TrimSpace(prompt)))
	}
	return strings.Join(args, " ")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

// Check Radar's standard pane commands without trying to interpret arbitrary
// user shell programs. Custom commands remain the user's responsibility.
func validateSessionDependencies(runner Runner, cfg sessionlayout.Config) error {
	dependencies := []string{"tmux"}
	for _, window := range sessionlayout.WithDefaults(cfg).Windows {
		for _, pane := range window.Panes {
			fields := strings.Fields(pane.Command)
			if len(fields) > 0 && (fields[0] == "pi" || fields[0] == "nvim") {
				dependencies = append(dependencies, fields[0])
			}
		}
	}
	for _, dependency := range dependencies {
		if err := runner.LookPath(dependency); err != nil {
			return fmt.Errorf("workspace session requires %q: %w", dependency, err)
		}
	}
	return nil
}
