package protocol

import (
	"encoding/hex"
	"encoding/json"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DiagnosticAgentStart is a finite response contract, not enabled startup
// routing, complete effect disclosure, consent or work/resource proof. Startup
// remains unsupported until fresh exact-target approval/outcome binding exists.
// Captured running/desired facts are explicitly before execution.
type DiagnosticAgentStart struct {
	Schema                 int                             `json:"diagnostics_schema"`
	Operation              string                          `json:"operation"`
	Mode                   string                          `json:"mode"`
	Scope                  string                          `json:"scope"`
	RecordID               string                          `json:"record_id"`
	TaskID                 int                             `json:"task_id"`
	AgentID                string                          `json:"agent_id"`
	FeedbackWorkspaceID    string                          `json:"feedback_workspace_id"`
	ScopeWorkspaceID       string                          `json:"scope_workspace_id,omitempty"`
	AgentWorkspaceID       string                          `json:"agent_workspace_id"`
	Evidence               string                          `json:"evidence"`
	PlanID                 string                          `json:"plan_id"`
	ExpiresAt              string                          `json:"expires_at"`
	Revision               int64                           `json:"revision"`
	DesiredBefore          bool                            `json:"desired_before"`
	RunningBefore          bool                            `json:"running_before"`
	DispatchEvidence       string                          `json:"dispatch_evidence"`
	Problem                string                          `json:"problem"`
	Outcome                string                          `json:"outcome"`
	OperationID            string                          `json:"operation_id,omitempty"`
	ResourceRefreshPending bool                            `json:"resource_refresh_pending"`
	Observation            DiagnosticAgentStartObservation `json:"observation"`
	Effects                DiagnosticAgentStartEffects     `json:"effects"`
	Limitations            []string                        `json:"limitations"`
}

// Independently read point-in-time evidence, never inferred from handler return.
// No private paths, PIDs, hashes, checkpoints or provider strings cross the wire.
type DiagnosticAgentStartObservation struct {
	Evidence            string `json:"evidence"`
	Registration        string `json:"registration"`
	Runner              string `json:"runner"`
	RunnerLog           string `json:"runner_log"`
	SharedDirectory     string `json:"shared_directory"`
	Registry            string `json:"registry"`
	ListenerDirectory   string `json:"listener_directory"`
	NoteLink            string `json:"note_link"`
	WorktreeDirectories string `json:"worktree_directories"`
	SandboxRuntime      string `json:"sandbox_runtime"`
	ObservedAt          string `json:"observed_at,omitempty"`
}

func UnknownDiagnosticAgentStartObservation() DiagnosticAgentStartObservation {
	return DiagnosticAgentStartObservation{Evidence: "unknown_not_observed", Registration: "unknown", Runner: "unknown", RunnerLog: "unknown", SharedDirectory: "unknown", Registry: "unknown", ListenerDirectory: "unknown", NoteLink: "unknown", WorktreeDirectories: "unknown", SandboxRuntime: "unknown"}
}

func validDiagnosticAgentStartObservation(v DiagnosticAgentStart) bool {
	o := v.Observation
	if o.Evidence == "unknown_not_observed" {
		return o == UnknownDiagnosticAgentStartObservation()
	}
	if v.Mode != "apply" || v.Problem == "cancelled_or_timed_out" || o.Evidence != "bounded_native_start_reads" ||
		(o.Registration != "unknown" && o.Registration != "matching_desired_definition" && o.Registration != "original_preserved") ||
		(o.Runner != "unknown" && o.Runner != "matching_listener_present" && o.Runner != "no_listener_and_no_live_observed_owner") {
		return false
	}
	switch o.RunnerLog {
	case "unknown":
	case "original_regular_log_retained":
		if v.Effects.RunnerLog != "append_original" {
			return false
		}
	case "accepted_created_log_present", "original_log_absence_preserved":
		if v.Effects.RunnerLog != "exclusive_create" {
			return false
		}
	default:
		return false
	}
	switch o.SharedDirectory {
	case "unknown":
	case "private_directory_pair_present":
		if v.Effects.SharedDirectory != "ensure_private" {
			return false
		}
	default:
		return false
	}
	switch o.Registry {
	case "unknown", "planned_final_registry_record_present":
	default:
		return false
	}
	switch o.ListenerDirectory {
	case "unknown", "listener_directory_present":
	default:
		return false
	}
	switch o.NoteLink {
	case "unknown":
	case "planned_note_link_and_regular_target_present":
		if v.Effects.Note == "none" {
			return false
		}
	default:
		return false
	}
	switch o.SandboxRuntime {
	case "unknown":
	case "original_sandbox_lifetime_running":
		if v.Effects.WorkspaceMode != "sbx" || (v.Effects.Sandbox != "retain" && v.Effects.Sandbox != "resume") {
			return false
		}
	default:
		return false
	}
	switch o.WorktreeDirectories {
	case "unknown":
	case "planned_worktree_directories_present":
		if v.Effects.Worktrees == 0 {
			return false
		}
	default:
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, o.ObservedAt)
	expires, expiryErr := time.Parse(time.RFC3339Nano, v.ExpiresAt)
	return err == nil && expiryErr == nil && at.Year() >= 1 && len(o.ObservedAt) <= 35 && at.UTC().Format(time.RFC3339Nano) == o.ObservedAt &&
		!at.Before(expires.Add(-30*time.Second)) && !at.After(expires) && !at.After(time.Now())
}

func DiagnosticAgentStartLimitations() []string {
	return []string{
		"one_exact_current_task_agent_ref_and_registered_feedback_scope_no_subset",
		"preview_retains_original_native_stopped_registration_owner_and_full_workspace_plan_without_effects",
		"running_false_and_desired_before_are_capture_facts_not_post_apply_state",
		"effect_categories_and_counts_only_original_selectors_commands_arguments_and_records_stay_private",
		"prospective_effect_summary_not_complete_disclosure_consent_or_resource_outcomes",
		"apply_may_prepare_resources_persist_desired_true_and_launch_original_native_runner",
		"latest_per_task_shared_maintenance_plan_one_use_original_native_30_second_expiry",
		"plan_identity_is_freshness_not_user_consent",
		"fresh_interactive_exact_target_effect_approval_and_public_startup_routing_not_enabled",
		"captured_final_guard_rechecks_scope_revision_publication_and_native_identity_after_approval",
		"point_in_time_guards_not_atomic_filesystem_or_collection_transactions_or_peer_pid_attestation",
		"resource_registry_intent_or_runner_effects_may_precede_failure_cancellation_or_lost_reply_no_rollback_or_safe_retry",
		"native_callback_and_handler_return_not_completed_startup_loaded_definition_or_resource_outcome",
		"observation_independently_reads_matching_native_registration_listener_observed_owner_liveness_and_runner_log_target",
		"runner_log_metadata_not_contents_append_success_byte_attribution_or_completed_startup",
		"runner_log_only_drift_or_unavailable_metadata_does_not_erase_other_independent_observations",
		"shared_directory_immediate_pair_identity_and_0700_permission_metadata_not_creation_ownership_contents_mount_access_or_future_stability",
		"shared_directory_unknown_is_independent_not_absence_handler_failure_or_safe_retry",
		"registry_final_normalized_record_equality_not_native_write_attribution_completed_checkpoints_setup_or_declared_resource_outcomes",
		"registry_unknown_is_independent_not_absence_handler_failure_or_safe_retry_no_private_records_selectors_or_metadata",
		"listener_directory_stable_immediate_pair_metadata_not_creation_private_permissions_all_ancestors_listener_readiness_or_future_stability",
		"listener_directory_unknown_is_independent_not_absence_handler_failure_or_safe_retry",
		"note_link_and_regular_target_stable_immediate_metadata_not_contents_linking_key_title_authoring_ownership_or_sandbox_access",
		"note_link_unknown_is_independent_not_absence_handler_failure_repair_or_safe_retry",
		"worktree_directory_metadata_for_all_original_ensure_targets_not_git_checkout_branch_repository_copy_setup_ownership_or_sandbox_access",
		"worktree_directories_unknown_is_independent_not_known_empty_absence_handler_failure_or_safe_retry",
		"original_retained_or_resumed_sandbox_lifetime_running_not_creation_resume_attribution_ownership_mounts_ports_readiness_or_work",
		"sandbox_runtime_unknown_is_independent_not_absence_handler_failure_or_safe_retry_create_recreate_outcomes_unverified",
		"original_directory_and_leaf_identity_checks_point_in_time_not_atomic_or_later_freshness",
		"unknown_observations_never_inferred_from_handler_success_or_capture_facts",
		"observed_no_listener_and_no_live_owner_not_pid_incarnation_completed_work_lease_release_or_resource_absence",
		"resource_refresh_pending_requires_independent_recollection_not_verified_resource_outcomes",
		"no_automatic_replay_retry_silent_replan_initial_add_restart_stop_remove_or_sandbox_control",
		"current_daemon_managed_handler_evidence_not_complete_or_durable_history",
		"private_paths_commands_recipes_pids_runtime_names_checkpoints_tokens_errors_and_provider_payloads_withheld",
	}
}

var diagnosticAgentStartID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func ValidDiagnosticAgentStart(v DiagnosticAgentStart, q DiagnosticMaintenanceRequest) bool {
	text := func(s string) bool { return s != "" && len(s) <= 512 && DiagnosticText(s) == s }
	expires, err := time.Parse(time.RFC3339Nano, v.ExpiresAt)
	_, hexErr := hex.DecodeString(v.PlanID)
	if q.Schema != DiagnosticsVersion || q.Operation != "agent_start" || !diagnosticAgentStartID.MatchString(q.AgentID) || (q.Scope != "origin" && q.Scope != "feedback" && q.Scope != "installation") || v.Schema != DiagnosticsVersion || v.Operation != "agent_start" || v.Mode != q.Mode || v.Scope != q.Scope || v.RunningBefore || !text(v.RecordID) || v.TaskID < 1 || int64(v.TaskID) > 9007199254740991 || (q.ParentID != v.RecordID && q.ParentID != strconv.Itoa(v.TaskID)) || v.AgentID != q.AgentID || !text(v.FeedbackWorkspaceID) || !text(v.AgentWorkspaceID) || v.Evidence != "native_exact_agent_start_plan_not_consent" || len(v.PlanID) != 64 || v.PlanID != strings.ToLower(v.PlanID) || hexErr != nil || err != nil || expires.Year() < 1 || len(v.ExpiresAt) > 35 || expires.UTC().Format(time.RFC3339Nano) != v.ExpiresAt || v.Revision < 0 || v.Revision > 9007199254740991 || !reflect.DeepEqual(v.Limitations, DiagnosticAgentStartLimitations()) {
		return false
	}
	if q.Scope == "installation" {
		if v.ScopeWorkspaceID != "" {
			return false
		}
	} else if !text(v.ScopeWorkspaceID) || v.ScopeWorkspaceID != v.AgentWorkspaceID || q.Scope == "feedback" && v.FeedbackWorkspaceID != v.ScopeWorkspaceID {
		return false
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) > 32*1024 || !validDiagnosticAgentStartObservation(v) || !validDiagnosticAgentStartEffects(v.Effects) {
		return false
	}
	if q.Mode == "preview" {
		return q.PlanID == "" && v.Outcome == "not_attempted" && v.Problem == "none" && v.DispatchEvidence == "not_dispatched" && v.OperationID == "" && !v.ResourceRefreshPending && expires.After(time.Now()) && !expires.After(time.Now().Add(35*time.Second))
	}
	if q.Mode != "apply" || q.PlanID != v.PlanID || !text(v.OperationID) || !v.ResourceRefreshPending || v.DispatchEvidence != "native_start_callback_entered_not_process_outcome" {
		return false
	}
	if v.Outcome == "native_handler_returned_unverified" {
		return v.Problem == "none"
	}
	return v.Outcome == "unverified_may_be_partial" && (v.Problem == "native_error" || v.Problem == "cancelled_or_timed_out")
}
