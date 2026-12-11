package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"radar/internal/integration"
	agentsource "radar/internal/integration/agent"
	"radar/internal/protocol"
)

// The actual native Source/Manager/StartPlan runs here. Only its workspace
// prerequisite is a disposable fixture; it never creates real external resources.
type startAdapterWorkspace struct {
	binding           protocol.AgentWorkspaceBinding
	setup             integration.AgentStartSetupPreview
	sandbox           integration.AgentStartSandboxPreview
	readiness         integration.AgentStartReadinessPreview
	registry          integration.AgentStartRegistryPreview
	sharedDirectory   integration.AgentStartSharedDirectoryPreview
	note              integration.AgentStartNotePreview
	worktrees         integration.AgentStartWorktreePreview
	mounts            integration.AgentStartMountPreview
	ports             integration.AgentStartPortPreview
	captures, effects int
	complete          bool
}

func (w *startAdapterWorkspace) AgentWorkspace(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
	return w.binding, nil
}
func (*startAdapterWorkspace) PrepareAgentWorkspace(context.Context, integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
	panic("generic startup fallback")
}
func (w *startAdapterWorkspace) PrepareAgentWorkspaceStart(context.Context, integration.AgentWorkspaceRequest) (integration.AgentWorkspaceStartPlan, error) {
	w.captures++
	return startAdapterWorkspacePlan{w: w, expires: time.Now().Add(30 * time.Second), setup: w.setup, sandbox: w.sandbox, readiness: w.readiness, note: w.note, sharedDirectory: w.sharedDirectory, registry: w.registry, worktrees: w.worktrees, mounts: w.mounts, ports: w.ports}, nil
}

type startAdapterWorkspacePlan struct {
	w               *startAdapterWorkspace
	expires         time.Time
	setup           integration.AgentStartSetupPreview
	sandbox         integration.AgentStartSandboxPreview
	readiness       integration.AgentStartReadinessPreview
	registry        integration.AgentStartRegistryPreview
	sharedDirectory integration.AgentStartSharedDirectoryPreview
	note            integration.AgentStartNotePreview
	worktrees       integration.AgentStartWorktreePreview
	mounts          integration.AgentStartMountPreview
	ports           integration.AgentStartPortPreview
}

func (p startAdapterWorkspacePlan) Binding() protocol.AgentWorkspaceBinding          { return p.w.binding }
func (p startAdapterWorkspacePlan) ExpiresAt() time.Time                             { return p.expires }
func (p startAdapterWorkspacePlan) RetainedBytes() int                               { return 128 * 1024 }
func (p startAdapterWorkspacePlan) SetupPreview() integration.AgentStartSetupPreview { return p.setup }
func (p startAdapterWorkspacePlan) SandboxPreview() integration.AgentStartSandboxPreview {
	return p.sandbox
}
func (p startAdapterWorkspacePlan) ReadinessPreview() integration.AgentStartReadinessPreview {
	return p.readiness
}
func (p startAdapterWorkspacePlan) ObserveRegistry(context.Context) integration.AgentStartRegistryEvidence {
	return integration.AgentStartRegistryEvidence{}
}
func (p startAdapterWorkspacePlan) ObserveSandboxRuntime(context.Context) integration.AgentStartSandboxRuntimeEvidence {
	return integration.AgentStartSandboxRuntimeEvidence{}
}
func (p startAdapterWorkspacePlan) RegistryPreview() integration.AgentStartRegistryPreview {
	return p.registry
}
func (p startAdapterWorkspacePlan) SharedDirectoryPreview() integration.AgentStartSharedDirectoryPreview {
	return p.sharedDirectory
}
func (p startAdapterWorkspacePlan) NotePreview() integration.AgentStartNotePreview { return p.note }
func (p startAdapterWorkspacePlan) WorktreePreview() integration.AgentStartWorktreePreview {
	return p.worktrees
}
func (p startAdapterWorkspacePlan) MountPreview() integration.AgentStartMountPreview { return p.mounts }
func (p startAdapterWorkspacePlan) PortPreview() integration.AgentStartPortPreview   { return p.ports }
func (p startAdapterWorkspacePlan) Execute(ctx context.Context, complete func(context.Context, protocol.AgentWorkspaceBinding) error) (protocol.AgentWorkspaceBinding, error) {
	p.w.effects++
	if p.w.complete {
		return p.w.binding, complete(ctx, p.w.binding)
	}
	return p.w.binding, errors.New("PRIVATE workspace failure")
}

type startAdapterSource struct {
	*agentsource.Source
	prepares  int
	guardHook func()
	wrap      func(integration.AgentStartPlan) integration.AgentStartPlan
}

func (p *startAdapterSource) PrepareDiagnosticAgentStart(ctx context.Context, id string, binding protocol.AgentWorkspaceBinding, guard integration.AgentStartGuard) (integration.AgentStartPlan, error) {
	p.prepares++
	native, err := p.Source.PrepareDiagnosticAgentStart(ctx, id, binding, func(c context.Context, execute func() error) error {
		if p.guardHook != nil {
			p.guardHook()
		}
		return guard(c, execute)
	})
	if err == nil && p.wrap != nil {
		native = p.wrap(native)
	}
	return native, err
}

type startAdapterWrappedPlan struct {
	integration.AgentStartPlan
	expires  time.Time
	bytes    int
	after    func()
	suppress bool
	inspect  func(integration.AgentStartObservation) integration.AgentStartObservation
	preview  func(integration.AgentStartPreview) integration.AgentStartPreview
}

func (p startAdapterWrappedPlan) Preview() integration.AgentStartPreview {
	v := p.AgentStartPlan.Preview()
	if p.preview != nil {
		return p.preview(v)
	}
	return v
}

func (p startAdapterWrappedPlan) ExpiresAt() time.Time { return p.expires }
func (p startAdapterWrappedPlan) RetainedBytes() int   { return p.bytes }
func (p startAdapterWrappedPlan) Execute(ctx context.Context) error {
	err := p.AgentStartPlan.Execute(ctx)
	if p.after != nil {
		p.after()
	}
	if p.suppress {
		return nil
	}
	return err
}
func (p startAdapterWrappedPlan) Observation() integration.AgentStartObservation {
	o := p.AgentStartPlan.Observation()
	if p.inspect != nil {
		return p.inspect(o)
	}
	return o
}
func startAdapterFixture(t *testing.T, target string) (*Server, *manualAdapterSource, *startAdapterSource, *startAdapterWorkspace, protocol.DiagnosticMaintenanceRequest, string, *bool) {
	t.Helper()
	s, groups, _, q, file, pending := stopAdapterFixture(t, target)
	var raw map[string]json.RawMessage
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &raw) != nil {
		t.Fatal(err)
	}
	raw["desired"] = json.RawMessage("false")
	data, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(file), "config.json"), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	binding := protocol.AgentWorkspaceBinding{ID: target, Mode: "local"}
	for _, g := range groups.groups {
		if g.ID == target {
			binding.Path = g.Path
		}
	}
	w := &startAdapterWorkspace{binding: binding, setup: integration.AgentStartSetupPreview{Location: integration.AgentStartSetupNone}, sandbox: integration.AgentStartSandboxPreview{Effect: integration.AgentStartSandboxNone}}
	w.readiness, _ = integration.NewAgentStartReadinessPreview("", "", nil, 0)
	w.sharedDirectory, _ = integration.NewAgentStartSharedDirectoryPreview(binding.Path, "")
	w.registry = startAdapterRegistryFixture(t, binding)
	w.note, _ = integration.NewAgentStartNotePreview(binding.Path, integration.AgentStartNote{Effect: integration.AgentStartNoteNone})
	w.worktrees, _ = integration.NewAgentStartWorktreePreview(binding.Path, nil)
	p := &startAdapterSource{Source: agentsource.NewSource(w)}
	s.integrations = integration.NewRegistry(groups, p)
	q.Operation = "agent_start"
	return s, groups, p, w, q, file, pending
}

func TestDiagnosticAgentStartPrivateOriginalConfigAdmission(t *testing.T) {
	for _, kind := range []string{"capture_missing", "apply_changed", "approval_changed"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _, w, q, file, pending := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			config := filepath.Join(filepath.Dir(file), "config.json")
			if kind == "capture_missing" {
				if err := os.Remove(config); err != nil {
					t.Fatal(err)
				}
				if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, q.AgentID); err == nil {
					t.Fatal("missing config admitted")
				}
				if p := s.cleanupPlans[v.taskID]; p.id != v.planID {
					t.Fatal("failed config capture superseded original plan")
				}
			} else {
				change := func() {
					if err := os.WriteFile(config, []byte(`{"PRIVATE":"changed"}`), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if kind == "apply_changed" {
					change()
				}
				approvals := 0
				apply := startApply(q, v)
				approve := func(context.Context, diagnosticAgentStartView) error {
					approvals++
					if kind == "approval_changed" {
						change()
					}
					return nil
				}
				got, err := s.applyDiagnosticAgentStart(context.Background(), apply, q.AgentID, approve)
				if err == nil || got.dispatched || approvals != 1 {
					t.Fatal("changed config entered native dispatch", approvals, err)
				}
				if _, err := s.applyDiagnosticAgentStart(context.Background(), apply, q.AgentID, approve); err == nil || approvals != 1 {
					t.Fatal("changed config restored one-use approval")
				}
			}
			if w.effects != 0 || *pending || stopDesired(t, file) {
				t.Fatal("config refusal executed workspace, changed intent or invalidated publication")
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateOriginalLauncherAdmission(t *testing.T) {
	for _, kind := range []string{"capture_missing_node", "capture_relative_override", "apply_host_changed", "apply_node_changed", "approval_host_changed", "approval_node_changed"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _, w, q, file, pending := startAdapterFixture(t, "origin")
			t.Setenv("RADAR_AGENT_HOST", "/original/runner.js")
			v := mustStartPreview(t, s, q)
			change := func() {
				if strings.Contains(kind, "node_changed") {
					node, err := exec.LookPath("node")
					if err != nil {
						t.Fatal(err)
					}
					dir := t.TempDir()
					if err := os.Symlink(node, filepath.Join(dir, "node")); err != nil {
						t.Fatal(err)
					}
					t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
				} else {
					t.Setenv("RADAR_AGENT_HOST", "/replacement/runner.js")
				}
			}
			if strings.HasPrefix(kind, "capture_") {
				if kind == "capture_missing_node" {
					t.Setenv("PATH", t.TempDir())
				} else {
					t.Setenv("RADAR_AGENT_HOST", "relative/runner.js")
				}
				if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, q.AgentID); err == nil {
					t.Fatal("unavailable/unsafe launcher admitted")
				}
				if p := s.cleanupPlans[v.taskID]; p.id != v.planID {
					t.Fatal("failed launcher capture superseded original plan")
				}
			} else {
				if strings.HasPrefix(kind, "apply_") {
					change()
				}
				approvals := 0
				apply := startApply(q, v)
				approve := func(context.Context, diagnosticAgentStartView) error {
					approvals++
					if strings.HasPrefix(kind, "approval_") {
						change()
					}
					return nil
				}
				got, err := s.applyDiagnosticAgentStart(context.Background(), apply, q.AgentID, approve)
				if err == nil || got.dispatched || approvals != 1 {
					t.Fatal("changed launcher entered native dispatch", approvals, err)
				}
				if _, err := s.applyDiagnosticAgentStart(context.Background(), apply, q.AgentID, approve); err == nil || approvals != 1 {
					t.Fatal("changed launcher restored one-use approval")
				}
			}
			if w.effects != 0 || *pending || stopDesired(t, file) {
				t.Fatal("launcher refusal executed workspace, changed intent or invalidated publication")
			}
		})
	}
}

func allowDiagnosticStart(context.Context, diagnosticAgentStartView) error { return nil }
func startApply(q protocol.DiagnosticMaintenanceRequest, v diagnosticAgentStartView) protocol.DiagnosticMaintenanceRequest {
	q.Mode, q.PlanID = "apply", v.planID
	return q
}
func mustStartPreview(t *testing.T, s *Server, q protocol.DiagnosticMaintenanceRequest) diagnosticAgentStartView {
	t.Helper()
	v, err := s.prepareDiagnosticAgentStart(context.Background(), q, q.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestDiagnosticAgentStartPrivateExactScopeApprovalAndNativeFailure(t *testing.T) {
	for _, scope := range []string{"origin", "feedback", "installation"} {
		t.Run(scope, func(t *testing.T) {
			target := scope
			if scope == "installation" {
				target = "other"
			}
			s, _, p, w, q, file, pending := startAdapterFixture(t, target)
			q.Scope = scope
			if scope == "feedback" {
				q.Workspace = q.FeedbackWorkspace
			}
			if scope == "installation" {
				q.Workspace = ""
			}
			before := s.store.Revision()
			v := mustStartPreview(t, s, q)
			if v.desired || v.dispatched || v.scope != scope || v.workspace != target || v.agent != "worker" || v.taskID < 1 || !hexPlanID(v.planID) || v.observation != (integration.AgentStartObservation{}) || w.effects != 0 || p.prepares != 1 || w.captures != 1 || s.store.Revision() != before || *pending || stopDesired(t, file) {
				t.Fatal("effectful or wrong preview", v)
			}
			retained := s.cleanupPlans[v.taskID]
			if retained.agentStart == nil || retained.payload != nil || retained.diagnostic != nil || !retained.expires.Equal(retained.agentStart.native.ExpiresAt()) {
				t.Fatal("second cache/fake cleanup/extended expiry")
			}
			for _, private := range []any{v, retained.agentStart, retained.agentStart.native} {
				raw, _ := json.Marshal(private)
				if string(raw) != "{}" {
					t.Fatal("private authority serialized", string(raw))
				}
			}
			approvals := 0
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(ctx context.Context, shown diagnosticAgentStartView) error {
				approvals++
				if shown != v || w.effects != 0 || len(s.cleanupPlans) != 0 {
					t.Fatal("approval not fresh/exact/consumed", shown)
				}
				if d, ok := ctx.Deadline(); !ok || d.After(retained.expires) || time.Until(d) > 15*time.Second {
					t.Fatal("approval extended deadline")
				}
				shown.agent, shown.workspace, shown.planID = "other", "other", "other"
				return nil
			})
			if err != nil || approvals != 1 || !got.dispatched || got.agent != "worker" || got.workspace != target || got.problem != "native_error" || got.outcome != "unverified_may_be_partial" || !*pending || stopDesired(t, file) || w.effects != 1 || w.captures != 1 || p.prepares != 1 || got.observation.Registration != integration.AgentStartRegistrationOriginal || got.observation.Runner != integration.AgentStartRunnerAbsent {
				t.Fatal("native failure/state not independent", got, err)
			}
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(context.Context, diagnosticAgentStartView) error { t.Error("approval replayed"); return nil }); err == nil {
				t.Fatal("lost reply replayed")
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateConsumesBeforeEveryRefusal(t *testing.T) {
	for _, kind := range []string{"scope", "feedback", "parent", "agent", "operation", "mode", "schema", "expired", "revision", "pending", "cancelled", "absolute_expiry", "hidden", "registration", "ref", "active-refresh", "nil_approval", "denied"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, _, w, q, file, pending := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			q = startApply(q, v)
			id := "worker"
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			approval := func(context.Context, diagnosticAgentStartView) error {
				calls++
				if kind == "denied" {
					return errors.New("PRIVATE denied")
				}
				return nil
			}
			switch kind {
			case "scope":
				q.Scope, q.Workspace = "installation", ""
			case "feedback":
				q.FeedbackWorkspace = q.Workspace
			case "parent":
				q.ParentID = "other"
			case "agent":
				id = "other"
			case "operation":
				q.Operation = "cleanup"
			case "mode":
				q.Mode = "preview"
			case "schema":
				q.Schema--
			case "expired":
				p := s.cleanupPlans[v.taskID]
				p.expires = time.Now().Add(-time.Second)
				s.cleanupPlans[v.taskID] = p
			case "revision":
				s.store.NotifyChange()
			case "pending":
				*pending = true
			case "cancelled":
				cancel()
			case "absolute_expiry":
				ctx = startAdapterDeadlineContext{Context: ctx, at: time.Now().Add(-time.Second)}
			case "hidden":
				groups.hidden.Store(true)
			case "registration":
				groups.groups[0].SessionName = "PRIVATE changed"
			case "ref":
				groups.transform = func(tasks []protocol.Task) []protocol.Task {
					tasks[0].SourceRefs[0].Metadata = map[string]string{}
					return tasks
				}
			case "active-refresh":
				s.refreshPlan = &diagnosticRefreshPlan{view: protocol.DiagnosticMaintenance{Status: "running"}}
			case "nil_approval":
				approval = nil
			}
			if _, err := s.applyDiagnosticAgentStart(ctx, q, id, approval); err == nil || strings.Contains(err.Error(), "PRIVATE") || stopDesired(t, file) || len(s.cleanupPlans) != 0 || w.effects != 0 {
				t.Fatal("refusal retained admission or executed", err)
			}
			if kind == "denied" && calls != 1 || kind != "denied" && calls != 0 {
				t.Fatal("approval before exact admission", calls)
			}
		})
	}
}

type startAdapterDeadlineContext struct {
	context.Context
	at time.Time
}

func (c startAdapterDeadlineContext) Deadline() (time.Time, bool) { return c.at, true }
func TestDiagnosticAgentStartPrivateRevalidatesAfterApprovalAndNativeReads(t *testing.T) {
	for _, boundary := range []string{"approval", "native_guard"} {
		for _, kind := range []string{"pending", "revision", "registration", "hidden", "cancelled", "native_registration"} {
			t.Run(boundary+"/"+kind, func(t *testing.T) {
				s, groups, p, w, q, file, pending := startAdapterFixture(t, "origin")
				v := mustStartPreview(t, s, q)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				calls := 0
				drift := func() {
					calls++
					switch kind {
					case "pending":
						*pending = true
					case "revision":
						s.store.NotifyChange()
					case "registration":
						groups.groups[0].SessionName = "PRIVATE drift"
					case "hidden":
						groups.hidden.Store(true)
					case "cancelled":
						cancel()
					case "native_registration":
						data, err := os.ReadFile(file)
						if err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(file, append(data, '\n'), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				approval := allowDiagnosticStart
				if boundary == "approval" {
					approval = func(context.Context, diagnosticAgentStartView) error { drift(); return nil }
				} else {
					p.guardHook = drift
				}
				got, err := s.applyDiagnosticAgentStart(ctx, startApply(q, v), "worker", approval)
				dispatched := boundary == "native_guard" && kind == "native_registration"
				if (err == nil) != dispatched || calls != 1 || w.effects != 0 || stopDesired(t, file) || len(s.cleanupPlans) != 0 {
					t.Fatal("stale approval reached native effects", calls, got, err)
				}
				if dispatched && (!got.dispatched || got.problem != "native_error" || got.observation != (integration.AgentStartObservation{}) || !*pending) {
					t.Fatal("callback entry confused with effects", got)
				}
			})
		}
	}
}
func TestDiagnosticAgentStartPrivatePartialIntentAndHandlerIndependence(t *testing.T) {
	for _, kind := range []string{"partial_intent", "nil_handler_original", "cancel_after_native", "cancel_during_inspection", "private_observation", "stale_observation", "panic_after_native", "panic_during_inspection"} {
		t.Run(kind, func(t *testing.T) {
			s, _, p, w, q, file, pending := startAdapterFixture(t, "origin")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "partial_intent" {
				w.complete = true
				// Retain the same valid launcher selection, then let its missing
				// fixture script fail after desired persistence and child launch.
				t.Setenv("RADAR_AGENT_HOST", filepath.Join(t.TempDir(), "missing-runner.cjs"))
			}
			inspections := 0
			p.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
				wrap := startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes(), suppress: kind == "nil_handler_original"}
				switch kind {
				case "cancel_after_native":
					wrap.after = cancel
				case "panic_after_native":
					wrap.after = func() { panic("PRIVATE panic") }
				}
				wrap.inspect = func(o integration.AgentStartObservation) integration.AgentStartObservation {
					inspections++
					switch kind {
					case "cancel_during_inspection":
						cancel()
					case "panic_during_inspection":
						panic("PRIVATE inspection panic")
					case "private_observation":
						o.Runner = "PRIVATE payload"
					case "stale_observation":
						o.ObservedAt = time.Now().Add(-time.Minute)
					}
					return o
				}
				return wrap
			}
			v := mustStartPreview(t, s, q)
			var got diagnosticAgentStartView
			var err error
			panicked := false
			func() {
				defer func() {
					if recover() != nil {
						panicked = true
					}
				}()
				got, err = s.applyDiagnosticAgentStart(ctx, startApply(q, v), "worker", allowDiagnosticStart)
			}()
			if !*pending || len(s.cleanupPlans) != 0 || w.effects != 1 || stopDesired(t, file) != (kind == "partial_intent") {
				t.Fatal("lost partial state/invalidation", got, err)
			}
			_, _, ops, _ := s.store.OperationInspectionSnapshot()
			if len(ops) != 1 || ops[0].Kind != "agent-start" || ops[0].FinishedAt == "" {
				t.Fatal("lost operation", ops)
			}
			if kind == "panic_after_native" || kind == "panic_during_inspection" {
				if !panicked || ops[0].Status != "failed" {
					t.Fatal("panic claimed success", ops)
				}
				return
			}
			if panicked || err != nil || !got.dispatched {
				t.Fatal("missing finite dispatch result", got, err)
			}
			if kind == "nil_handler_original" {
				if got.problem != "none" || got.outcome != "native_handler_returned_unverified" || got.observation.Registration != integration.AgentStartRegistrationOriginal || ops[0].Status != "succeeded" {
					t.Fatal("handler inferred resource success", got)
				}
			} else if got.problem == "none" || got.outcome != "unverified_may_be_partial" || ops[0].Status != "failed" {
				t.Fatal("failure became success", got)
			}
			switch kind {
			case "partial_intent":
				if got.observation.Registration != integration.AgentStartRegistrationDesired || got.observation.Runner != integration.AgentStartRunnerAbsent {
					t.Fatal("partial intent not independently observed", got)
				}
			case "cancel_after_native", "cancel_during_inspection", "private_observation", "stale_observation":
				if got.observation != (integration.AgentStartObservation{}) {
					t.Fatal("unsafe observations retained", got)
				}
			}
			if kind == "cancel_after_native" && inspections != 0 {
				t.Fatal("cancelled inspection ran")
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateRefusesWrongExactRefAndProvider(t *testing.T) {
	for _, kind := range []string{"foreign_agent", "duplicate_ref", "id", "entity", "metadata", "workspace", "mode", "hidden", "oversized", "feedback", "origin_relation", "missing_provider", "duplicate_provider"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, p, w, q, file, pending := startAdapterFixture(t, "origin")
			switch kind {
			case "hidden":
				groups.hidden.Store(true)
			case "feedback":
				groups.groups[1].Registered = false
			case "origin_relation":
				groups.groups[1].FeedbackOrigin = groups.groups[2].Path
			case "missing_provider":
				s.integrations = integration.NewRegistry(groups)
			case "duplicate_provider":
				s.integrations = integration.NewRegistry(groups, p, p)
			default:
				groups.transform = func(tasks []protocol.Task) []protocol.Task {
					r := tasks[0].SourceRefs[0]
					m := map[string]string{}
					for k, v := range r.Metadata {
						m[k] = v
					}
					r.Metadata = m
					switch kind {
					case "foreign_agent":
						r.AgentID = "other"
					case "duplicate_ref":
						tasks[0].SourceRefs = append(tasks[0].SourceRefs, r)
					case "id":
						r.ID = "other"
					case "entity":
						r.EntityID = "other"
					case "metadata":
						r.Metadata["agent_id"] = "other"
					case "workspace":
						r.Metadata["workspace_id"] = "other"
					case "mode":
						r.Metadata["execution"] = "sbx"
					case "oversized":
						r.Metadata["private"] = strings.Repeat("x", 64*1024)
					}
					tasks[0].SourceRefs[0] = r
					return tasks
				}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || p.prepares != 0 || w.effects != 0 || *pending || stopDesired(t, file) || len(s.cleanupPlans) != 0 {
				t.Fatal("unsafe scope reached provider", err, p.prepares)
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateRetentionAndSupersession(t *testing.T) {
	for _, kind := range []string{"zero_bytes", "oversized_native", "expired_native", "extended_native", "oversized_context"} {
		t.Run(kind, func(t *testing.T) {
			s, groups, p, _, q, _, _ := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			if kind == "oversized_context" {
				groups.groups[0].NotePath = strings.Repeat("x", 300*1024)
			} else {
				p.wrap = func(native integration.AgentStartPlan) integration.AgentStartPlan {
					wrap := startAdapterWrappedPlan{AgentStartPlan: native, expires: native.ExpiresAt(), bytes: native.RetainedBytes()}
					switch kind {
					case "zero_bytes":
						wrap.bytes = 0
					case "oversized_native":
						wrap.bytes = maxCleanupPlanBytes + 1
					case "expired_native":
						wrap.expires = time.Now().Add(-time.Second)
					case "extended_native":
						wrap.expires = time.Now().Add(time.Minute)
					}
					return wrap
				}
			}
			if _, err := s.prepareDiagnosticAgentStart(context.Background(), q, "worker"); err == nil || len(s.cleanupPlans) != 1 || s.cleanupPlans[v.taskID].id != v.planID {
				t.Fatal("bad retention superseded valid plan", err)
			}
		})
	}
	s, _, _, _, q, _, _ := startAdapterFixture(t, "origin")
	v := mustStartPreview(t, s, q)
	cleanup := protocol.CleanupPreview{TaskID: v.taskID, Targets: []protocol.CleanupTarget{{Source: "git", Kind: "worktree", ResourceID: "other"}}}
	issued, err := s.issueCleanupPlan(context.Background(), cleanup, v.revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil {
		t.Fatal("cleanup did not supersede startup")
	}
	v = mustStartPreview(t, s, q)
	if _, err := s.takeCleanupPlan(&issued); err == nil {
		t.Fatal("startup did not supersede cleanup")
	}
	// A generic cleanup apply with the startup identity consumes but cannot execute it.
	forged := cleanup
	forged.PlanID = v.planID
	if _, err := s.takeCleanupPlan(&forged); err == nil || len(s.cleanupPlans) != 0 {
		t.Fatal("startup replayed as cleanup")
	}
	v = mustStartPreview(t, s, q)
	for id := v.taskID + 1; len(s.cleanupPlans) < maxCleanupPlans; id++ {
		s.cleanupPlans[id] = nativeCleanupPlan{id: strings.Repeat("a", 64), revision: v.revision, expires: time.Now().Add(time.Minute)}
	}
	cleanup.TaskID = 999999
	if _, err := s.issueCleanupPlan(context.Background(), cleanup, v.revision); err == nil {
		t.Fatal("shared capacity bypassed")
	}
	latest := mustStartPreview(t, s, q)
	if latest.planID == v.planID || len(s.cleanupPlans) != maxCleanupPlans {
		t.Fatal("same-task supersession failed")
	}
}
func TestDiagnosticAgentStartPrivateCannotExecuteBeforeApplyOrAfterApprovalPanic(t *testing.T) {
	for _, kind := range []string{"detached_native", "approval_panic", "concurrent_apply"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _, w, q, file, pending := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			p := s.cleanupPlans[v.taskID].agentStart
			switch kind {
			case "detached_native":
				if err := p.native.Execute(context.Background()); err == nil {
					t.Fatal("native executed before approval")
				}
				if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil {
					t.Fatal("preconsumed native replayed")
				}
			case "approval_panic":
				panicked := false
				func() {
					defer func() { panicked = recover() != nil }()
					_, _ = s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(context.Context, diagnosticAgentStartView) error { panic("PRIVATE approval") })
				}()
				if !panicked {
					t.Fatal("fixture did not panic")
				}
			case "concurrent_apply":
				entered, release := make(chan struct{}), make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", func(context.Context, diagnosticAgentStartView) error {
						close(entered)
						<-release
						return errors.New("denied")
					})
					if err == nil {
						t.Error("denied became success")
					}
				}()
				<-entered
				if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil {
					t.Error("concurrent apply entered")
				}
				close(release)
				wg.Wait()
			}
			if w.effects != 0 || *pending || stopDesired(t, file) || len(s.cleanupPlans) != 0 || p.active.Load() {
				t.Fatal("refusal/panic retained authority")
			}
			if _, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", allowDiagnosticStart); err == nil {
				t.Fatal("refused plan replayed")
			}
		})
	}
}
func TestDiagnosticAgentStartPrivateProjectionFiniteAndTransportUnsupported(t *testing.T) {
	started, expires := time.Now().Add(-time.Second), time.Now().Add(29*time.Second)
	valid := integration.AgentStartObservation{ObservedAt: time.Now(), Registration: integration.AgentStartRegistrationDesired, Runner: integration.AgentStartRunnerPresent}
	for _, kind := range []string{"zero", "registration", "runner", "stale", "future", "expired", "year"} {
		t.Run(kind, func(t *testing.T) {
			o := valid
			switch kind {
			case "zero":
				o = integration.AgentStartObservation{}
			case "registration":
				o.Registration = "PRIVATE"
			case "runner":
				o.Runner = "PRIVATE"
			case "stale":
				o.ObservedAt = started.Add(-time.Nanosecond)
			case "future":
				o.ObservedAt = time.Now().Add(time.Second)
			case "expired":
				o.ObservedAt = expires.Add(time.Nanosecond)
			case "year":
				o.ObservedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
			}
			if projectAgentStartObservation(o, started, expires) != (integration.AgentStartObservation{}) {
				t.Fatal("invalid provider evidence escaped")
			}
		})
	}
	for _, r := range []integration.AgentStartRegistrationState{"", integration.AgentStartRegistrationDesired, integration.AgentStartRegistrationOriginal} {
		for _, runner := range []integration.AgentStartRunnerState{"", integration.AgentStartRunnerPresent, integration.AgentStartRunnerAbsent} {
			o := valid
			o.Registration, o.Runner = r, runner
			if projectAgentStartObservation(o, started, expires) != o {
				t.Fatal("finite evidence lost")
			}
		}
	}
	s, _, p, w, q, file, pending := startAdapterFixture(t, "origin")
	response := refreshRPC(t, s, protocol.Request{Method: "diagnostics-maintenance", Maintenance: &q})
	if response.OK || p.prepares != 0 || w.effects != 0 || *pending || stopDesired(t, file) || len(s.cleanupPlans) != 0 {
		t.Fatal("private startup unexpectedly enabled RPC")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(file), "runner.log")); !os.IsNotExist(err) {
		t.Fatal("unsupported RPC prepared runner", err)
	}
}

func TestDiagnosticAgentStartPrivateAbsoluteExpiryAtAdmissionBoundaries(t *testing.T) {
	for _, boundary := range []string{"publication_before_approval", "approval", "native_guard", "observation"} {
		t.Run(boundary, func(t *testing.T) {
			s, _, provider, w, q, file, pending := startAdapterFixture(t, "origin")
			v := mustStartPreview(t, s, q)
			p := s.cleanupPlans[v.taskID].agentStart
			approvals := 0
			expire := func() { p.expires = time.Now().Add(-time.Second) }
			approval := func(context.Context, diagnosticAgentStartView) error {
				approvals++
				if boundary == "approval" {
					expire()
				}
				return nil
			}
			if boundary == "native_guard" {
				provider.guardHook = expire
			}
			if boundary == "publication_before_approval" {
				s.SetResourcePublication(func() { *pending = true }, func() protocol.Response { expire(); return protocol.Response{} })
			}
			if boundary == "observation" {
				// A late absolute native expiry with no cancellation notification must
				// withhold even otherwise finite evidence without a second inspection.
				provider.wrap = nil
				p.native = startAdapterWrappedPlan{AgentStartPlan: p.native, expires: p.native.ExpiresAt(), bytes: p.native.RetainedBytes(), inspect: func(o integration.AgentStartObservation) integration.AgentStartObservation { expire(); return o }}
			}
			got, err := s.applyDiagnosticAgentStart(context.Background(), startApply(q, v), "worker", approval)
			if len(s.cleanupPlans) != 0 || stopDesired(t, file) || p.active.Load() {
				t.Fatal("absolute expiry left authority/effects", got, err)
			}
			if boundary == "observation" {
				if err != nil || !got.dispatched || got.problem != "cancelled_or_timed_out" || got.observation != (integration.AgentStartObservation{}) || w.effects != 1 || !*pending || approvals != 1 {
					t.Fatal("late expiry certified evidence", got, err)
				}
			} else if err == nil || w.effects != 0 || approvals != map[bool]int{true: 0, false: 1}[boundary == "publication_before_approval"] {
				t.Fatal("expired admission executed", got, err, approvals)
			}
		})
	}
}
