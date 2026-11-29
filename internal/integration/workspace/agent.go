package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"radar/internal/config"
	"radar/internal/integration"
	"radar/internal/integration/workspace/group"
	"radar/internal/protocol"
)

// The intent lives beside the native store, not in the disposable workspace.
// Persist it before provisioning so an interrupted add reuses the same note,
// workspace and sandbox. Existing explicit bindings have no ownership intent.
type agentWorkspaceIntent struct {
	Version int                            `json:"version"`
	AgentID string                         `json:"agent_id"`
	Root    string                         `json:"root"`
	Binding protocol.AgentWorkspaceBinding `json:"binding"`
	Note    *DesiredWorkspaceNote          `json:"note"`
}

func decodeAgentWorkspaceNote(data []byte) (DesiredWorkspaceNote, error) {
	var note DesiredWorkspaceNote
	// Reuse the native metadata member rules, including decoded escaped keys.
	// Private extension subtrees are not workspace identity or note authority.
	if !unambiguousRecreationMetadataObject(data, "create", "title", "path", "linking_key") || json.Unmarshal(data, &note) != nil {
		return DesiredWorkspaceNote{}, fmt.Errorf("invalid or ambiguous agent workspace note; preserve agent data")
	}
	return note, nil
}

func decodeAgentWorkspaceIntent(data []byte) (agentWorkspaceIntent, error) {
	var intent agentWorkspaceIntent
	unavailable := func() (agentWorkspaceIntent, error) {
		return agentWorkspaceIntent{}, fmt.Errorf("invalid or ambiguous agent workspace ownership intent; preserve agent data")
	}
	if !unambiguousRecreationMetadataObject(data, "version", "agent_id", "root", "binding", "note") {
		return unavailable()
	}
	var members map[string]json.RawMessage
	if json.Unmarshal(data, &members) != nil || !unambiguousRecreationMetadataObject(members["binding"], "id", "path", "mode", "sandbox") {
		return unavailable()
	}
	if _, err := decodeAgentWorkspaceNote(members["note"]); err != nil {
		return unavailable()
	}
	if json.Unmarshal(data, &intent) != nil {
		return unavailable()
	}
	return intent, nil
}

// AgentWorkspaceNote returns the existing dedicated-workspace ownership proof
// for dashboard presentation. Explicit bindings have no intent. This read-only
// inspection never provisions, repairs, migrates or rewrites retained work.
func AgentWorkspaceNote(id, dataDir string, binding protocol.AgentWorkspaceBinding) (*DesiredWorkspaceNote, error) {
	data, err := readAgentWorkspaceIntent(filepath.Join(dataDir, "workspace.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	intent, err := decodeAgentWorkspaceIntent(data)
	if err != nil {
		return nil, err
	}
	if intent.Version != 1 || intent.AgentID != id || intent.Binding != binding || binding.ID == "" || intent.Root == "" || intent.Note == nil || intent.Note.Path == "" || intent.Note.LinkingKey == "" {
		return nil, fmt.Errorf("agent workspace ownership identity changed")
	}
	// Registry writes are atomic. Read the existing snapshot directly so a
	// missing/changed root cannot create even a directory or advisory lock.
	data, err = os.ReadFile(workspacegroup.Path(intent.Root))
	if err != nil {
		return nil, err
	}
	var registry workspacegroup.Registry
	if err := json.Unmarshal(data, &registry); err != nil {
		return nil, err
	}
	if registry.Version != workspacegroup.Version {
		return nil, fmt.Errorf("unsupported workspace registration version")
	}
	registered, found := workspacegroup.FindByID(registry, binding.ID)
	if !found || workspaceBinding(registered) != binding || registered.TaskLinkingKey != "radar.agent:"+id || !sameCleanPath(registered.NotePath, intent.Note.Path) || registered.NoteKey() != intent.Note.LinkingKey {
		return nil, fmt.Errorf("agent-owned workspace registration changed or is unavailable")
	}
	return intent.Note, nil
}

func (s Source) PrepareAgentWorkspace(ctx context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
	options, err := s.createOptions(integration.ManagedWorkspaceRequest{PrepareOnly: true, Name: "agent-" + req.ID, TaskLinkingKey: "radar.agent:" + req.ID})
	if err != nil {
		return protocol.AgentWorkspaceBinding{}, integration.WorkspaceReconcilePlan{}, err
	}
	cfg, err := config.Load()
	if err != nil {
		return protocol.AgentWorkspaceBinding{}, integration.WorkspaceReconcilePlan{}, err
	}
	return prepareAgentWorkspace(ctx, ExecRunner{}, options, req, cfg.Workspace.AutoConfirm)
}

func prepareAgentWorkspace(ctx context.Context, runner Runner, options CreateOptions, req integration.AgentWorkspaceRequest, autoConfirm bool) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
	return prepareAgentWorkspaceRetained(ctx, runner, options, req, autoConfirm, nil)
}

func prepareAgentWorkspaceRetained(ctx context.Context, runner Runner, options CreateOptions, req integration.AgentWorkspaceRequest, autoConfirm bool, retained *agentWorkspaceStartCapture) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
	fail := func(err error) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
		return protocol.AgentWorkspaceBinding{}, integration.WorkspaceReconcilePlan{}, err
	}
	if req.Complete != nil && req.Expected == nil {
		return fail(fmt.Errorf("agent runner completion requires its expected workspace binding"))
	}
	intentPath := filepath.Join(req.DataDir, "workspace.json")
	var intent agentWorkspaceIntent
	var data []byte
	var err error
	if retained != nil {
		if !retained.current(ctx) {
			return fail(agentWorkspaceStartUnavailable())
		}
		data, err = readAgentWorkspaceIntentBounded(intentPath, agentWorkspaceStartLimit)
	} else {
		data, err = readAgentWorkspaceIntent(intentPath)
	}
	owned := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}
	// Keep the ORIGINAL private bytes for this call. Planning and runtime
	// observations can outlive the first ownership read; never recapture a
	// changed file as fresh authority or repair it from the decoded intent.
	checkIntent := func() error {
		if (retained == nil || retained.current(ctx)) && unchangedAgentWorkspaceIntent(intentPath, data) {
			return nil
		}
		return fmt.Errorf("agent workspace ownership intent changed or unavailable; refusing preparation")
	}
	if owned {
		intent, err = decodeAgentWorkspaceIntent(data)
		if err != nil {
			return fail(err)
		}
		if intent.Version != 1 || intent.AgentID != req.ID || intent.Root == "" || intent.Binding.ID == "" || intent.Binding.Path == "" || intent.Note == nil || intent.Note.Path == "" || intent.Note.LinkingKey == "" {
			return fail(fmt.Errorf("invalid or unsupported agent workspace intent; preserve agent data"))
		}
		if req.Path != "" && !sameCleanPath(req.Path, intent.Binding.Path) {
			return fail(fmt.Errorf("agent already owns workspace %s; refusing to rebind retained work", intent.Binding.Path))
		}
		if req.Expected != nil && intent.Binding != *req.Expected {
			return fail(fmt.Errorf("agent workspace ownership binding changed; refusing recovery"))
		}
		options.WorkspaceRoot, options.Path, options.Note = intent.Root, intent.Binding.Path, intent.Note
	} else if req.Path != "" {
		binding, err := agentWorkspace(ctx, runner, req.Path, options.Sandbox)
		if err != nil {
			return fail(err)
		}
		if err := verifyExecutionBinding(binding, req.Expected); err != nil {
			return fail(err)
		}
		if req.Preview {
			return fail(fmt.Errorf("an explicitly bound workspace is not agent-managed; use workspace reconciliation"))
		}
		if req.Complete != nil {
			if err := ctx.Err(); err != nil {
				return fail(err)
			}
			if err := req.Complete(ctx, binding); err != nil {
				return fail(err)
			}
			if err := ctx.Err(); err != nil {
				return fail(err)
			}
		}
		return binding, integration.WorkspaceReconcilePlan{}, nil
	} else if req.Expected != nil {
		return fail(fmt.Errorf("agent workspace ownership intent is missing; refusing to provision a replacement"))
	}
	options.PrepareOnly, options.Switch = true, false
	options.Name, options.TaskLinkingKey = "agent-"+req.ID, "radar.agent:"+req.ID
	if len(req.Note) != 0 {
		note, err := decodeAgentWorkspaceNote(req.Note)
		if err != nil {
			return fail(err)
		}
		if owned && (note.Path != intent.Note.Path || note.LinkingKey != intent.Note.LinkingKey) {
			return fail(fmt.Errorf("prepared note differs from agent workspace ownership intent"))
		}
		options.Note = &note
	}
	if owned {
		_, registered, found, err := RegisteredWorkspace(intent.Binding.Path, intent.Root)
		if err != nil {
			return fail(err)
		}
		if !found && req.Expected != nil {
			return fail(fmt.Errorf("agent-owned workspace registration is missing; refusing replacement"))
		}
		if found {
			binding := workspaceBinding(registered)
			if binding != intent.Binding || registered.TaskLinkingKey != options.TaskLinkingKey || (registered.NotePath != "" && !sameCleanPath(registered.NotePath, intent.Note.Path)) {
				return fail(fmt.Errorf("agent-owned workspace identity changed; refusing recovery"))
			}
			if info, err := os.Stat(registered.Path); err != nil || !info.IsDir() {
				return fail(fmt.Errorf("agent-owned workspace anchor is missing: %s", registered.Path))
			}
		} else {
			if intent.Binding.Mode == "sbx" && !options.Sandbox {
				return fail(fmt.Errorf("agent workspace requires SBX; refusing host fallback"))
			}
			// The initial add retained intent before native bundle admission,
			// but never registered its anchor. Keep the exact original Path;
			// choosing a new default could rebind a collision-qualified intent.
			options.agentCreationRecovery = true
		}
	}
	var binding protocol.AgentWorkspaceBinding
	var public integration.WorkspaceReconcilePlan
	admit := func(plan ReconcileWorkspacePlan) error {
		if err := checkIntent(); err != nil {
			return err
		}
		binding = workspaceBinding(plan.group)
		if owned && binding != intent.Binding {
			return fmt.Errorf("agent workspace plan changes its ownership binding")
		}
		// Native planning can read a newer registry than the ownership check.
		// Never adopt its changed note association as the retained identity.
		if owned && (!sameCleanPath(plan.group.NotePath, intent.Note.Path) || plan.group.NoteKey() != intent.Note.LinkingKey) {
			return fmt.Errorf("agent-owned workspace canonical note identity changed; refusing recovery")
		}
		if plan.group.TaskLinkingKey != options.TaskLinkingKey {
			return fmt.Errorf("workspace is not owned by this agent")
		}
		relative, err := filepath.Rel(binding.Path, req.DataDir)
		if err != nil {
			return err
		}
		if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative) {
			return fmt.Errorf("durable agent data must be outside its disposable workspace")
		}
		public = integrationPlan(plan)
		public.AutoConfirm = autoConfirm
		if req.Preview {
			return nil
		}
		if req.PlanID != "" && req.PlanID != plan.PlanID {
			return fmt.Errorf("agent workspace plan changed; preview it again")
		}
		if !autoConfirm && len(plan.Changes) > 0 && req.PlanID == "" {
			return fmt.Errorf("agent workspace confirmation required; use agent add/start --preview and supply the accepted --plan-id and --prepared-note")
		}
		if !owned {
			intent = agentWorkspaceIntent{Version: 1, AgentID: req.ID, Root: plan.root, Binding: binding, Note: plan.Note}
			// Derive the expected publication from the accepted plan, not a
			// later filesystem read that could already belong to another owner.
			data, err = json.MarshalIndent(intent, "", "  ")
			if err != nil {
				return err
			}
			if err := saveAgentWorkspaceIntent(intentPath, intent); err != nil {
				return err
			}
			owned = true
		}
		return checkIntent()
	}
	if req.Preview {
		plan, request, err := planCreate(ctx, runner, options)
		if err != nil {
			return fail(err)
		}
		if err := admit(plan); err != nil {
			return fail(err)
		}
		if retained != nil {
			retained.native = creationPlanCapture{plan: plan, request: request}
		}
		return binding, public, nil
	}
	complete := func(ctx context.Context, plan ReconcileWorkspacePlan) error {
		// Compare the complete private applied plan in the native persisted
		// representation, not a public digest or a newly trusted baseline.
		expected, err := workspacegroup.RegistrationSnapshot(plan.group)
		if err != nil {
			return err
		}
		validate := func() error {
			if _, err := activationRegistration(ctx, plan.root, binding.Path, expected); err != nil {
				return err
			}
			return checkIntent()
		}
		if err := validate(); err != nil {
			return err
		}
		// exec starts a stopped SBX in place; do not replace it just to resume
		// it. The original current/desired bundle admission is still held.
		if binding.Mode == "sbx" {
			if _, err := managedClient(runner).Run(ctx, binding.Path, "exec", "--workdir", binding.Path, binding.Sandbox, "true"); err != nil {
				return fmt.Errorf("start agent workspace sandbox: %w", err)
			}
		}
		if err := validate(); err != nil {
			return err
		}
		verified, err := agentWorkspace(ctx, runner, binding.Path, options.Sandbox)
		if err != nil {
			return err
		}
		if err := verifyExecutionBinding(verified, &binding); err != nil {
			return err
		}
		if err := validate(); err != nil {
			return err
		}
		binding = verified
		if req.Complete != nil {
			if err := req.Complete(ctx, binding); err != nil {
				return err
			}
			if err := validate(); err != nil {
				return err
			}
		}
		return nil
	}
	// Plan and accept once, apply the SAME native plan/request, and finish
	// resumption/verification without dropping native locks or bundle leases.
	var expected *creationPlanCapture
	if retained != nil {
		expected = &retained.native
	}
	if _, err := createWithRetainedAdmission(ctx, runner, options, expected, admit, complete); err != nil {
		return fail(err)
	}
	return binding, public, nil
}

// Initial inspection and preparation must not follow a symlink (including a
// dangling one mistaken for absent ownership) or wait on a special file. Bound
// this snapshot by its initial size, without introducing a persisted size limit.
func readAgentWorkspaceIntent(path string) ([]byte, error) {
	return readAgentWorkspaceIntentBounded(path, 0)
}

// A nonzero bound belongs only to retained admission, never the persisted
// ownership schema or ordinary preparation/read-only inspection.
func readAgentWorkspaceIntentBounded(path string, limit int64) ([]byte, error) {
	unavailable := func() ([]byte, error) {
		return nil, fmt.Errorf("agent workspace ownership intent unavailable; preserve agent data")
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		return unavailable()
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() < 0 || before.Size() == 1<<63-1 || (limit > 0 && before.Size() > limit) {
		return unavailable()
	}
	data, err := io.ReadAll(io.LimitReader(file, before.Size()+1))
	after, statErr := os.Lstat(path)
	if err != nil || statErr != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) ||
		before.Size() != int64(len(data)) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return unavailable()
	}
	return data, nil
}

// Rechecks never follow a substituted leaf symlink or wait on a FIFO, and read
// at most the original byte length plus one. No new persisted size limit is
// imposed. This is an in-call comparison, not an atomic filesystem reservation.
func unchangedAgentWorkspaceIntent(path string, expected []byte) bool {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return expected == nil && errors.Is(err, os.ErrNotExist)
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	before, err := file.Stat()
	if expected == nil || err != nil || !before.Mode().IsRegular() || before.Size() != int64(len(expected)) {
		return false
	}
	current, err := io.ReadAll(io.LimitReader(file, int64(len(expected))+1))
	after, statErr := os.Lstat(path)
	return err == nil && statErr == nil && after.Mode().IsRegular() && os.SameFile(before, after) &&
		before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) && bytes.Equal(current, expected)
}

func workspaceBinding(registered workspacegroup.Workspace) protocol.AgentWorkspaceBinding {
	binding := protocol.AgentWorkspaceBinding{ID: registered.ID, Path: registered.Path, Mode: "local"}
	if registered.Sandbox != nil {
		binding.Mode, binding.Sandbox = "sbx", registered.Sandbox.Name
	}
	return binding
}

func saveAgentWorkspaceIntent(path string, intent agentWorkspaceIntent) error {
	data, err := json.MarshalIndent(intent, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".workspace-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	// Publish once: another daemon must not overwrite this agent's identity.
	if err := os.Link(file.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
