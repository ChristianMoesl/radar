package protocol

import "encoding/json"

const Version = "0.1.0"

type Request struct {
	WatchDaemonID    string                        `json:"watch_daemon_id,omitempty"`
	Maintenance      *DiagnosticMaintenanceRequest `json:"maintenance,omitempty"`
	ResourceMutation *ResourceMutation             `json:"resource_mutation,omitempty"`
	Diagnostics      *DiagnosticsRequest           `json:"diagnostics,omitempty"`
	Agent            *AgentRequest                 `json:"agent,omitempty"`
	Method           string                        `json:"method"`
	TaskID           int                           `json:"task_id,omitempty"`
	TaskMutation     *TaskMutation                 `json:"task_mutation,omitempty"`
	Cleanup          *CleanupPreview               `json:"cleanup,omitempty"`
	TaskDeletion     *TaskDeletionPreview          `json:"task_deletion,omitempty"`
}

type TaskMutation struct {
	NotePath string `json:"note_path,omitempty"`
	TaskID   int    `json:"task_id,omitempty"`
	Title    string `json:"title,omitempty"`
	Priority string `json:"priority,omitempty"`
}

// CurrentContext contains client-side hints that the daemon can use when an
// action should target the current shell/tmux context instead of the first
// matching source ref on a task.
type CurrentContext struct {
	CWD         string `json:"cwd,omitempty"`
	Worktree    string `json:"worktree,omitempty"`
	SessionName string `json:"session_name,omitempty"`
	SessionID   string `json:"session_id,omitempty"`
}

func (c CurrentContext) Empty() bool {
	return c.CWD == "" && c.Worktree == "" && c.SessionName == "" && c.SessionID == ""
}

type CleanupTarget struct {
	Presentation      CleanupPresentation `json:"presentation"`
	SourceRefID       string              `json:"source_ref_id"`
	Source            string              `json:"source"`
	Kind              string              `json:"kind"`
	Title             string              `json:"title,omitempty"`
	Description       string              `json:"description,omitempty"`
	ResourceRole      string              `json:"resource_role,omitempty"`
	ResourceID        string              `json:"resource_id,omitempty"`
	Path              string              `json:"path,omitempty"`
	ProvidesWorkspace bool                `json:"provides_workspace,omitempty"`
	WorkspaceID       string              `json:"workspace_id,omitempty"`
	Branch            string              `json:"branch,omitempty"`
	Safety            []CleanupSafety     `json:"safety,omitempty"`
	Operation         map[string]string   `json:"operation,omitempty"`
}

// CleanupPresentation is provider-owned display metadata, not an execution plan.
// Label and Detail identify resources that deserve individual rows in the summary.
// Resources without a Label are counted together, unless they carry safety notices.
type CleanupPresentation struct {
	Singular string `json:"singular"`
	Plural   string `json:"plural"`
	Label    string `json:"label,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

type CleanupSafety struct {
	// Summary is a short effect label; Message retains the full explanation for details.
	Summary         string `json:"summary,omitempty"`
	Kind            string `json:"kind"`
	Message         string `json:"message"`
	BlocksAutomatic bool   `json:"blocks_automatic,omitempty"`
	// Expires identifies local-data warnings, never structural safety failures.
	Expires bool `json:"expires,omitempty"`
}

type CleanupPreview struct {
	// PlanID binds an exact one-use daemon preview, never user consent. Native
	// in-process planners leave it empty; the daemon issues and consumes it.
	PlanID    string          `json:"plan_id,omitempty"`
	TaskID    int             `json:"task_id"`
	TaskTitle string          `json:"task_title"`
	Targets   []CleanupTarget `json:"targets"`
}

type CleanupResult struct {
	// In-process native executor observation only. Requests/JSON cannot supply it.
	ExecutionObservation   *OperationCleanupExecution `json:"-"`
	OperationID            string                     `json:"operation_id,omitempty"`
	ResourceRefreshPending bool                       `json:"resource_refresh_pending,omitempty"`
	TaskID                 int                        `json:"task_id"`
	Targets                []CleanupTarget            `json:"targets"`
}

type GarbageCollectionItem struct {
	TaskID int    `json:"task_id"`
	Path   string `json:"path"`
	Reason string `json:"reason,omitempty"`
}

type GarbageCollectionResult struct {
	Retired                []GarbageCollectionItem `json:"retired,omitempty"`
	ResourceRefreshPending bool                    `json:"resource_refresh_pending,omitempty"`
	Deleted                []GarbageCollectionItem `json:"deleted"`
	Skipped                []GarbageCollectionItem `json:"skipped"`
}

type Summary struct {
	Muted       int `json:"muted"`
	Immediate   int `json:"immediate"`
	Attention   int `json:"attention"`
	InProgress  int `json:"in_progress"`
	Done        int `json:"done"`
	LowPriority int `json:"low_priority"`
}

type SourceStatus struct {
	Name           string `json:"name"`
	Status         string `json:"status"`
	Detail         string `json:"detail,omitempty"`
	SourceRefCount int    `json:"source_ref_count,omitempty"`
}

type SourceRefRole string

const (
	SourceRefRoleAuthoritative SourceRefRole = "authoritative"
	SourceRefRoleInformational SourceRefRole = "informational"
)

type SourceRefLifecycle string

const (
	SourceRefLifecycleWorkItem  SourceRefLifecycle = "work_item"
	SourceRefLifecycleWorkspace SourceRefLifecycle = "workspace"
	SourceRefLifecycleResource  SourceRefLifecycle = "resource"
)

type SourceRefAuthority string

const (
	SourceRefAuthorityPrimary      SourceRefAuthority = "primary"
	SourceRefAuthorityContributing SourceRefAuthority = "contributing"
	SourceRefAuthorityNone         SourceRefAuthority = "none"
)

type SourceRefPresentation struct {
	// Hidden retains a source observation that has no independent display contribution.
	Hidden        bool   `json:"hidden,omitempty"`
	Label         string `json:"label,omitempty"`
	PreferTitle   bool   `json:"prefer_title,omitempty"`
	TitleOrder    *int   `json:"title_order,omitempty"`
	WorkspaceName string `json:"workspace_name,omitempty"`
	// WorkspaceNoteLinkConflict marks a verified occupied local note path, not an expiry hold.
	WorkspaceNoteLinkConflict bool `json:"workspace_note_link_conflict,omitempty"`
	// PortForwards are configured mappings, not evidence that a service is listening.
	PortForwards []PortForward `json:"port_forwards,omitempty"`
}

type PortForward struct {
	HostPort    int `json:"host_port"`
	SandboxPort int `json:"sandbox_port"`
}

type SourceRefAcknowledgement struct {
	Cursor               string `json:"cursor,omitempty"`
	Blocking             bool   `json:"blocking,omitempty"`
	FallbackSignal       string `json:"fallback_signal,omitempty"`
	FallbackReason       string `json:"fallback_reason,omitempty"`
	HideWhenAcknowledged bool   `json:"hide_when_acknowledged,omitempty"`
}

type SourceRef struct {
	// ActionableSignals identifies provider-owned action occurrences, considered
	// only with an actionable contribution (including a pending handoff write).
	// These are never polling timestamps, titles or generic resource activity.
	ActionableSignals []string `json:"actionable_signals,omitempty"`
	// LowPriorityBaseline is authored SQLite intent, never note metadata or an
	// acknowledgement. Keys are stable source-ref IDs; values are occurrences
	// explicitly deferred when the user last selected Low.
	LowPriorityBaseline map[string][]string `json:"low_priority_baseline,omitempty"`
	AgentID             string              `json:"agent_id,omitempty"`
	// AgentReview is an authored hold: completion waits for explicit Done.
	AgentReview  bool            `json:"agent_review,omitempty"`
	BindingError string          `json:"binding_error,omitempty"`
	Muted        bool            `json:"muted,omitempty"`
	Bindings     []SourceBinding `json:"bindings,omitempty"`
	BindingKey   string          `json:"binding_key,omitempty"`
	// CleanupIssues is the latest local collection snapshot of automatic-cleanup safety checks.
	CleanupIssues       []string                  `json:"cleanup_issues,omitempty"`
	ID                  string                    `json:"id"`
	Activity            Activity                  `json:"activity,omitempty"`
	InUse               bool                      `json:"in_use,omitempty"`
	Authored            bool                      `json:"authored,omitempty"`
	Source              string                    `json:"source"`
	SourceLabel         string                    `json:"source_label,omitempty"`
	Kind                string                    `json:"kind"`
	Role                SourceRefRole             `json:"role"`
	Title               string                    `json:"title,omitempty"`
	Repo                string                    `json:"repo,omitempty"`
	URL                 string                    `json:"url,omitempty"`
	Path                string                    `json:"path,omitempty"`
	ProvidesWorkspace   bool                      `json:"provides_workspace,omitempty"`
	WorkspaceAnchorPath string                    `json:"workspace_anchor_path,omitempty"`
	WorkspaceEntry      bool                      `json:"workspace_entry,omitempty"`
	WorkspaceID         string                    `json:"workspace_id,omitempty"`
	Branch              string                    `json:"branch,omitempty"`
	Status              string                    `json:"status,omitempty"`
	Signal              string                    `json:"signal,omitempty"`
	CanonicalKey        string                    `json:"canonical_key,omitempty"`
	LinkingKeys         []string                  `json:"linking_keys,omitempty"`
	EntityID            string                    `json:"entity_id,omitempty"`
	Lifecycle           SourceRefLifecycle        `json:"lifecycle,omitempty"`
	Authority           SourceRefAuthority        `json:"authority,omitempty"`
	RetainInactive      bool                      `json:"retain_inactive,omitempty"`
	Presentation        SourceRefPresentation     `json:"presentation,omitempty"`
	DisplayOrder        int                       `json:"display_order,omitempty"`
	Acknowledgement     *SourceRefAcknowledgement `json:"acknowledgement,omitempty"`

	// FallbackLinkTarget is a provider source-ref ID, not an ordinary join key.
	// State may try it in place of inferred keys only after a primary link conflict.
	FallbackLinkTarget  string            `json:"fallback_link_target,omitempty"`
	FallbackLinkApplied bool              `json:"fallback_link_applied,omitempty"`
	FallbackLinkBlocked bool              `json:"fallback_link_blocked,omitempty"`
	Metadata            map[string]string `json:"metadata,omitempty"`

	// WorkflowState is a provider-owned stable lifecycle value, never display text,
	// attention, comments, checks, or other presentation/activity metadata.
	WorkflowState string `json:"workflow_state,omitempty"`
}

// IsDurableAgent identifies registrations shown separately from task rows.
func (ref SourceRef) IsDurableAgent() bool {
	return ref.Source == "agent" && ref.Kind == "agent" && ref.AgentID != ""
}

type Task struct {
	// Priority is the retained authored preference, not the effective category.
	Priority string `json:"priority,omitempty"`
	// AgentReviewPending means the canonical handoff write must be retried.
	AgentReviewPending bool `json:"agent_review_pending,omitempty"`
	// LocalAgentReview is the persisted handoff for a source-only task.
	LocalAgentReview bool `json:"local_agent_review,omitempty"`
	// ManualDone distinguishes source-only local completion from source closure.
	ManualDone bool `json:"manual_done,omitempty"`
	// AttentionSourceRefID identifies the effective signal, not a filtered-out raw one.
	AttentionSourceRefID string `json:"attention_source_ref_id,omitempty"`
	// TrackingOnly retains hidden authored history for source resolvers, not discovery.
	TrackingOnly          bool              `json:"-"`
	Muted                 bool              `json:"muted,omitempty"`
	ID                    int               `json:"id"`
	TargetTaskID          int               `json:"-"`
	Activity              Activity          `json:"activity,omitempty"`
	Kind                  string            `json:"kind"`
	Title                 string            `json:"title"`
	Repo                  string            `json:"repo,omitempty"`
	URL                   string            `json:"url,omitempty"`
	Attention             string            `json:"attention"`
	Reason                string            `json:"reason"`
	DoneAt                string            `json:"done_at,omitempty"`
	SourceRefs            []SourceRef       `json:"source_refs,omitempty"`
	Metadata              map[string]string `json:"metadata,omitempty"`
	AcknowledgementCursor string            `json:"acknowledgement_cursor,omitempty"`
}

type Response struct {
	DiagnosticAgentStart    *DiagnosticAgentStart    `json:"diagnostic_agent_start,omitempty"`
	DiagnosticAgentRemove   *DiagnosticAgentRemove   `json:"diagnostic_agent_remove,omitempty"`
	DiagnosticAgentStop     *DiagnosticAgentStop     `json:"diagnostic_agent_stop,omitempty"`
	DiagnosticRecreation    *DiagnosticRecreation    `json:"diagnostic_recreation,omitempty"`
	DiagnosticExpiry        *DiagnosticExpiry        `json:"diagnostic_expiry,omitempty"`
	DiagnosticRetirement    *DiagnosticRetirement    `json:"diagnostic_retirement,omitempty"`
	DiagnosticCleanup       *DiagnosticCleanup       `json:"diagnostic_cleanup,omitempty"`
	Maintenance             *DiagnosticMaintenance   `json:"maintenance,omitempty"`
	CleanupCheck            *DiagnosticCleanupCheck  `json:"cleanup_check,omitempty"`
	OperationID             string                   `json:"operation_id,omitempty"`
	Operations              []ManagedOperation       `json:"operations,omitempty"`
	DiagnosticOverview      *DiagnosticOverview      `json:"diagnostic_overview,omitempty"`
	Diagnostics             *DiagnosticsPage         `json:"diagnostics,omitempty"`
	ResourceRefreshPending  bool                     `json:"resource_refresh_pending,omitempty"`
	AgentErrorCode          int                      `json:"agent_error_code,omitempty"`
	AgentResult             json.RawMessage          `json:"agent_result,omitempty"`
	PID                     int                      `json:"pid,omitempty"`
	OK                      bool                     `json:"ok"`
	Error                   string                   `json:"error,omitempty"`
	Revision                int64                    `json:"revision,omitempty"`
	DaemonID                string                   `json:"daemon_id,omitempty"`
	Version                 string                   `json:"version,omitempty"`
	Summary                 *Summary                 `json:"summary,omitempty"`
	Tasks                   []Task                   `json:"tasks,omitempty"`
	Task                    *Task                    `json:"task,omitempty"`
	Sources                 []SourceStatus           `json:"sources,omitempty"`
	CleanupPreview          *CleanupPreview          `json:"cleanup_preview,omitempty"`
	CleanupResult           *CleanupResult           `json:"cleanup_result,omitempty"`
	TaskDeletionPreview     *TaskDeletionPreview     `json:"task_deletion_preview,omitempty"`
	TaskDeletionResult      *TaskDeletionResult      `json:"task_deletion_result,omitempty"`
	GarbageCollectionResult *GarbageCollectionResult `json:"garbage_collection_result,omitempty"`
}

func (r Response) MarshalJSON() ([]byte, error) {
	fields := map[string]any{"ok": r.OK}
	if r.DiagnosticAgentStart != nil {
		fields["diagnostic_agent_start"] = r.DiagnosticAgentStart
	}
	if r.DiagnosticAgentRemove != nil {
		fields["diagnostic_agent_remove"] = r.DiagnosticAgentRemove
	}
	if r.DiagnosticAgentStop != nil {
		fields["diagnostic_agent_stop"] = r.DiagnosticAgentStop
	}
	if r.DiagnosticExpiry != nil {
		fields["diagnostic_expiry"] = r.DiagnosticExpiry
	}
	if r.DiagnosticRetirement != nil {
		fields["diagnostic_retirement"] = r.DiagnosticRetirement
	}
	if r.DiagnosticRecreation != nil {
		fields["diagnostic_recreation"] = r.DiagnosticRecreation
	}
	if r.DiagnosticCleanup != nil {
		fields["diagnostic_cleanup"] = r.DiagnosticCleanup
	}
	if r.CleanupCheck != nil {
		fields["cleanup_check"] = r.CleanupCheck
	}
	if r.Maintenance != nil {
		fields["maintenance"] = r.Maintenance
	}
	if r.OperationID != "" {
		fields["operation_id"] = r.OperationID
	}
	if r.Operations != nil {
		fields["operations"] = r.Operations
	}
	if r.DiagnosticOverview != nil {
		fields["diagnostic_overview"] = r.DiagnosticOverview
	}
	if r.Diagnostics != nil {
		fields["diagnostics"] = r.Diagnostics
	}
	if r.ResourceRefreshPending {
		fields["resource_refresh_pending"] = true
	}
	if r.AgentErrorCode != 0 {
		fields["agent_error_code"] = r.AgentErrorCode
	}
	if r.AgentResult != nil {
		fields["agent_result"] = r.AgentResult
	}
	if r.PID != 0 {
		fields["pid"] = r.PID
	}
	if r.Error != "" {
		fields["error"] = r.Error
	}
	if r.Revision != 0 {
		fields["revision"] = r.Revision
	}
	if r.DaemonID != "" {
		fields["daemon_id"] = r.DaemonID
	}
	if r.Version != "" {
		fields["version"] = r.Version
	}
	if r.Summary != nil {
		fields["summary"] = r.Summary
	}
	if r.Tasks != nil {
		fields["tasks"] = r.Tasks
	}
	if r.Task != nil {
		fields["task"] = r.Task
	}
	if r.Sources != nil {
		fields["sources"] = r.Sources
	}
	if r.CleanupPreview != nil {
		fields["cleanup_preview"] = r.CleanupPreview
	}
	if r.CleanupResult != nil {
		fields["cleanup_result"] = r.CleanupResult
	}
	if r.TaskDeletionPreview != nil {
		fields["task_deletion_preview"] = r.TaskDeletionPreview
	}
	if r.TaskDeletionResult != nil {
		fields["task_deletion_result"] = r.TaskDeletionResult
	}
	if r.GarbageCollectionResult != nil {
		fields["garbage_collection_result"] = r.GarbageCollectionResult
	}
	return json.Marshal(fields)
}
