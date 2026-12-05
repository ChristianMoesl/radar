// Package diagnostics projects bounded, allowlisted observations. It never
// implicitly collects providers, starts runtimes, reads private logs or executes maintenance.
package diagnostics

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"radar/internal/agentservice"
	"radar/internal/integration"
	"radar/internal/protocol"
	"radar/internal/state"
	"radar/internal/workspacegc"
)

const maxPageBytes = 256 * 1024
const maxChildren = protocol.DiagnosticChildLimit

func Read(store *state.Store, req protocol.DiagnosticsRequest, pending bool, providers integration.Registry) (protocol.DiagnosticsPage, error) {
	if req.CleanupMode != "" || req.WorkspaceID != "" {
		return protocol.DiagnosticsPage{}, fmt.Errorf("cleanup selectors require explicit cleanup preview")
	}
	if req.Section == "workspace_policy" {
		return workspacePolicy(store, req, pending, providers)
	}
	if req.Section != "tasks" && req.Section != "workspaces" && req.Section != "workspace_resources" && req.Section != "source_refs" && req.Section != "bindings" && req.Section != "agents" && req.Section != "agent_schedules" && req.Section != "gc_plan" && req.Section != "integrations" && req.Section != "operations" {
		return protocol.DiagnosticsPage{}, fmt.Errorf("unsupported diagnostic inventory")
	}
	if req.Limit == 0 {
		req.Limit = 20
	}
	if req.Limit < 1 || req.Limit > 50 || len(req.Cursor) > 512 || len(req.ID) > 512 || len(req.ParentID) > 512 || len(req.State) > 64 || len(req.Workspace) > 4096 {
		return protocol.DiagnosticsPage{}, fmt.Errorf("diagnostic selector exceeds bounds")
	}
	if req.ParentID != "" && req.Section != "source_refs" && req.Section != "bindings" && req.Section != "workspace_resources" && req.Section != "agent_schedules" && req.Section != "gc_plan" {
		return protocol.DiagnosticsPage{}, fmt.Errorf("parent_id requires source_refs, bindings, workspace_resources, agent_schedules or gc_plan")
	}
	if req.Section == "workspace_resources" && req.State != "" {
		return protocol.DiagnosticsPage{}, fmt.Errorf("state filters retained task lifecycle, not workspace resources")
	}
	if (req.Section == "agents" || req.Section == "agent_schedules") && req.State != "" {
		return protocol.DiagnosticsPage{}, fmt.Errorf("state filters retained task lifecycle, not agent runner state")
	}
	if req.Workspace != "" && !filepath.IsAbs(req.Workspace) {
		return protocol.DiagnosticsPage{}, fmt.Errorf("diagnostic scope must be absolute")
	}
	if req.Section == "operations" {
		if req.State != "" {
			return protocol.DiagnosticsPage{}, fmt.Errorf("state filters retained task lifecycle, not operations")
		}
		records, refs, operations, revision := store.OperationInspectionSnapshot()
		return paginate(req, operationItems(req, records, refs, operations), revision, pending, "volatile_current_daemon_managed_operation_observations")
	}
	if req.Section == "integrations" {
		if req.State != "" {
			return protocol.DiagnosticsPage{}, fmt.Errorf("state filters retained task lifecycle, not integrations")
		}
		refs, statuses, attempts, revision := store.SourceInspectionSnapshot()
		items, err := integrationItems(req, refs, statuses, attempts, providers)
		if err != nil {
			return protocol.DiagnosticsPage{}, err
		}
		return paginate(req, items, revision, pending, "registered_capabilities_with_cached_installation_status_and_scoped_retained_refs")
	}
	records, refs, revision := store.InspectionSnapshot()
	byRecord := map[string][]state.SourceRefRecord{}
	for _, ref := range refs {
		byRecord[ref.TaskRecordID] = append(byRecord[ref.TaskRecordID], ref)
	}
	for id := range byRecord {
		sort.Slice(byRecord[id], func(i, j int) bool { return byRecord[id][i].ID < byRecord[id][j].ID })
	}
	items := []protocol.DiagnosticItem{}
	evidence := "cached_daemon_state"
	now := time.Now()
	if req.Section == "tasks" {
		linking := state.LinkingInputs(records, refs)
		for _, record := range records {
			if req.ID != "" && req.ID != record.ID && req.ID != strconv.Itoa(record.NumericID) {
				continue
			}
			if req.State != "" && req.State != record.State {
				continue
			}
			if req.Workspace != "" && !recordInWorkspace(byRecord[record.ID], req.Workspace) {
				continue
			}
			task := taskView(record, byRecord[record.ID], linking[record.ID], now)
			items = append(items, protocol.DiagnosticItem{ID: task.RecordID, Task: &task})
		}
	} else if req.Section == "gc_plan" {
		var err error
		items, err = gcPlanItems(req, records, refs, now, providers)
		if err != nil {
			return protocol.DiagnosticsPage{}, err
		}
		evidence = "production_gc_plan_on_cached_inputs"
	} else if req.Section == "agents" {
		agents, err := agentservice.DiagnosticAgents(req.Workspace, req.ID)
		if err != nil {
			return protocol.DiagnosticsPage{}, fmt.Errorf("agent registration diagnostics unavailable")
		}
		ids := make([]string, 0, len(agents))
		for _, agent := range agents {
			ids = append(ids, agent.ID)
		}
		supervision := providers.DiagnosticAgentSupervision(ids)
		for _, agent := range agents {
			if view, ok := supervision[agent.ID]; ok {
				agent.SupervisionEvidence = "current_daemon_retry_and_schedule_errors"
				agent.Supervision = &view
			}
			items = append(items, protocol.DiagnosticItem{ID: agent.ID, Agent: &agent})
		}
		evidence = "fresh_registration_persisted_checkpoints_and_available_daemon_supervision"
	} else if req.Section == "agent_schedules" {
		schedules, err := agentservice.DiagnosticAgentSchedules(req.Workspace, req.ParentID, req.ID)
		if err != nil {
			return protocol.DiagnosticsPage{}, fmt.Errorf("agent schedule checkpoint diagnostics unavailable")
		}
		for _, schedule := range schedules {
			items = append(items, protocol.DiagnosticItem{ID: schedule.ID, AgentSchedule: &schedule})
		}
		evidence = "fresh_schedule_checkpoints_runtime_errors_unknown"
	} else if req.Section == "source_refs" || req.Section == "bindings" {
		items = referenceItems(req, records, refs, byRecord)
	} else {
		var err error
		items, evidence, err = workspaceItems(req, records, byRecord, now, providers)
		if err != nil {
			return protocol.DiagnosticsPage{}, err
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return paginate(req, items, revision, pending, evidence)
}

func taskView(record state.TaskRecord, refs []state.SourceRefRecord, linking state.LinkingEvidence, now time.Time) protocol.DiagnosticTask {
	task := productionTask(record, refs)
	inputs := state.LifecycleInputs(record, refs)
	view := protocol.DiagnosticTask{RecordID: clip(record.ID), TaskID: record.NumericID, State: clip(record.State), DoneAt: clip(record.DoneAt), UpdatedAt: clip(record.UpdatedAt), Activity: protocol.SourceRefsActivity(task.SourceRefs).String(), Review: record.AgentReviewPending, Acknowledged: record.Ack.Cursor != "", DecisionReasonAvailable: record.Reason != "", SourceCount: len(refs), Sources: []protocol.DiagnosticRef{}}
	decision := state.InspectLifecycle(record, refs)
	view.Lifecycle = protocol.DiagnosticLifecycle{
		Evidence: "production_lifecycle_evaluation_on_cached_inputs",
		Decision: decision.Decision, SourceState: decision.SourceState,
		WorkItemInputs: decision.WorkItemInputs, DoneWorkItemInputs: decision.DoneWorkItemInputs,
		FallbackWorkItemInputs: decision.FallbackWorkItemInputs, AuthoritativeRefs: decision.AuthoritativeRefs,
		ActivityHolds: decision.ActivityHolds, ReviewHolds: decision.ReviewHolds,
		RecordedReviewPending: decision.RecordedReviewPending, NextReviewPending: decision.NextReviewPending,
	}
	for _, record := range refs {
		if record.Active {
			view.Review = view.Review || record.Snapshot.AgentReview
		}
		if len(view.Sources) == maxChildren {
			view.Truncated = true
			continue
		}
		view.Sources = append(view.Sources, sourceView(record, view.RecordID, view.TaskID, inputs[record.ID]))
	}
	view.AuthoredIdentityCount = linking.AuthoredIdentities
	view.LinkingComponentRecords = linking.ConnectedRecords
	view.LinkingBlocked = linking.Blocked
	view.GCRetention = gcRetentionView(record, refs, now)
	return view
}

func gcRetentionView(record state.TaskRecord, refs []state.SourceRefRecord, now time.Time) protocol.DiagnosticGCRetention {
	gate := workspacegc.InspectRetention(record, refs, now)
	view := protocol.DiagnosticGCRetention{Decision: gate.Decision, Evidence: "production_gc_retention_gate_only"}
	if !gate.ReadyAt.IsZero() {
		view.ReadyAt = gate.ReadyAt.UTC().Format(time.RFC3339Nano)
	}
	return view
}

func productionTask(record state.TaskRecord, refs []state.SourceRefRecord) protocol.Task {
	task := protocol.Task{ID: record.NumericID, Attention: record.State, DoneAt: record.DoneAt}
	for _, ref := range refs {
		if ref.Active {
			task.SourceRefs = append(task.SourceRefs, ref.Snapshot)
		}
	}
	return task
}

func recordInWorkspace(refs []state.SourceRefRecord, path string) bool {
	for _, record := range refs {
		ref := record.Snapshot
		for _, candidate := range []string{ref.Path, ref.Metadata["workspace_path"]} {
			if candidate == "" {
				continue
			}
			rel, err := filepath.Rel(filepath.Clean(path), filepath.Clean(candidate))
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
				return true
			}
		}
	}
	return false
}

func clip(value string) string { return protocol.DiagnosticText(value) }

func paginate(req protocol.DiagnosticsRequest, items []protocol.DiagnosticItem, revision int64, pending bool, evidence string) (protocol.DiagnosticsPage, error) {
	cursor := req.Cursor
	req.Cursor = ""
	raw, _ := json.Marshal(struct {
		Request  protocol.DiagnosticsRequest
		Items    []protocol.DiagnosticItem
		Revision int64
		Pending  bool
		Evidence string
	}{req, items, revision, pending, evidence})
	hash := sha256.Sum256(raw)
	snapshot := hex.EncodeToString(hash[:])
	offset := 0
	if cursor != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(cursor)
		// Match the version-matched receiving contracts: newline/unused-bit
		// aliases are not canonical native continuations, even if they decode.
		if err != nil || base64.RawURLEncoding.EncodeToString(decoded) != cursor {
			return protocol.DiagnosticsPage{}, fmt.Errorf("invalid diagnostic cursor")
		}
		parts := strings.Split(string(decoded), ":")
		if len(parts) != 2 || parts[0] != snapshot {
			return protocol.DiagnosticsPage{}, fmt.Errorf("diagnostic snapshot changed; restart pagination")
		}
		offset, err = strconv.Atoi(parts[1])
		if err != nil || offset < 0 || offset > len(items) || strconv.Itoa(offset) != parts[1] {
			return protocol.DiagnosticsPage{}, fmt.Errorf("invalid diagnostic cursor offset")
		}
	}
	page := protocol.DiagnosticsPage{Schema: protocol.DiagnosticsVersion, Section: req.Section, Evidence: evidence, ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), Revision: revision, Snapshot: snapshot, Total: len(items), ResourceRefreshPending: pending, Limitations: []string{"free_form_content_withheld", "runtime_not_probed", "cleanup_planner_not_run", "provider_freshness_not_established", "text_fields_limited_to_512_bytes", "nested_lists_limited_to_16_entries", "historical_manual_intent_not_reconstructed", "registration_paths_are_not_observed_resource_presence"}}
	if req.Section == "repository_policy" {
		page.Limitations = []string{"explicit_exact_registered_member_repository_configuration_only", "current_declarations_not_historical_recipe_or_effective_policy", "no_global_merge_referenced_file_runtime_provider_or_executor_calls", "absent_configuration_is_not_unavailable_repository", "private_values_paths_commands_and_file_hashes_withheld", "snapshot_binds_public_shape_not_private_configuration", "point_in_time_file_and_registration_checks_not_future_reservation"}
	}
	if req.Section == "recreation_preview" {
		page.Limitations = protocol.DiagnosticRecreationPreviewLimitations()
	}
	if req.Section == "workspace_policy" {
		page.Limitations = []string{"exact_registered_workspace_recipe_only", "not_current_repository_or_global_effective_policy", "historical_setting_origins_unknown", "runtime_presence_configuration_and_health_not_probed", "ownership_leases_and_execution_eligibility_not_checked", "no_repository_or_referenced_file_reads_or_maintenance", "private_recipe_values_paths_and_commands_withheld", "snapshot_binds_public_shape_not_private_recipe_values", "single_registration_snapshot_not_future_state_reservation"}
	}
	if req.Section == "gc_plan" {
		page.Limitations = []string{"free_form_content_withheld", "runtime_not_probed", "provider_preview_not_run", "provider_freshness_not_established", "ownership_and_leases_not_checked", "candidate_is_not_execution_eligibility_or_consent", "pending_resource_refresh_may_change_plan", "text_fields_limited_to_512_bytes", "scope_selects_owning_task_including_related_resources"}
	}
	if req.Section == "agents" {
		page.Limitations = []string{"registration_and_checkpoints_are_not_runner_liveness", "current_daemon_id_keyed_retry_and_schedule_error_memory_only", "no_retry_record_is_not_success_health_or_stopped_state", "busy_missing_or_ambiguous_supervisor_is_unknown", "observed_at_is_page_capture_not_retry_or_runner_observation_time", "registrations_checkpoints_and_supervision_are_not_atomic", "no_pre_restart_history_or_registration_lifetime_attestation", "retry_not_before_is_not_a_scheduled_execution_guarantee", "stopped_registration_still_holds_ownership", "no_runner_runtime_lease_network_probe_or_maintenance", "private_errors_definitions_and_payloads_withheld", "nested_lists_limited_to_16_entries", "text_fields_limited_to_512_bytes"}
	}
	if req.Section == "integrations" {
		page.Limitations = []string{"cached_status_is_installation_wide_not_workspace_health", "workspace_scope_selects_only_related_retained_refs", "ref_observation_time_is_not_collection_attempt_or_success", "current_daemon_completed_attempts_are_not_reconciliation_publication_or_business_success", "no_active_attempt_or_pre_restart_history", "attempts_do_not_establish_live_access_or_cache_freshness", "effective_enablement_auth_tools_and_rate_limits_unknown", "registered_capability_is_not_execution_permission", "no_provider_status_collection_auth_rate_limit_probe_or_refresh", "raw_provider_details_withheld", "text_fields_limited_to_512_bytes"}
	}
	if req.Section == "operations" {
		page.Limitations = []string{"volatile_current_daemon_only_no_pre_restart_history", "active_plus_latest_64_terminal_or_reported_observations_not_complete_history", "observed_at_is_snapshot_read_time_not_operation_time", "workspace_scope_uses_cached_retained_refs_not_verified_ownership", "task_scope_can_include_effects_in_other_workspaces", "client_reports_are_unverified_not_daemon_execution", "handler_success_is_not_resource_verification_or_reconciliation", "cleanup_target_summary_is_first_16_original_ordinals_not_provider_internal_effects", "dispatch_qualified_outcomes_require_valid_same_operation_native_boundaries", "dispatch_count_is_provider_cleanup_calls_not_resource_outcomes", "opaque_target_ids_are_operation_local_not_preview_or_replay_tokens", "running_counts_retries_and_lock_waits_unknown", "completed_cleanup_phases_only_no_active_phase_progress", "phase_aggregates_overlap_and_sum_individually_truncated_milliseconds", "missing_phase_evidence_is_unknown_not_zero_or_complete_coverage", "handler_timing_excludes_pre_start_queue_and_post_return_reconciliation", "wall_timestamps_may_jump_elapsed_uses_monotonic_clock", "missing_or_invalid_timing_is_unknown_not_zero", "untracked_gc_runtime_and_remote_operations_not_covered", "no_replay_refresh_probe_or_maintenance", "raw_errors_paths_payloads_and_target_details_withheld"}
	}
	if req.Section == "runtime_probe" {
		page.Limitations = []string{"explicit_registered_runtime_listing_and_bounded_agent_registrations_only", "cached_identity_is_not_registration_ownership", "registered_agent_count_is_not_runtime_ownership_or_execution_eligibility", "stopped_registrations_still_hold_ownership", "unavailable_registered_ownership_has_no_count", "leases_not_checked", "unregistered_runtimes_not_classified", "no_startup_refresh_login_or_maintenance", "provider_errors_and_unrelated_listing_rows_withheld", "unknown_is_not_absence", "presence_is_not_health_or_execution_eligibility", "text_fields_limited_to_512_bytes", "each_page_repeats_the_bounded_probe"}
	}
	if req.Section == "agent_probe" {
		page.Limitations = []string{"explicit_exact_registered_agent_socket_only", "matching_hello_is_not_work_execution_or_runtime_health", "snapshot_is_live_point_in_time_not_business_success", "unreachable_is_unknown_not_stopped_or_absent", "stopped_registration_still_holds_ownership", "workspace_runtime_and_leases_not_probed", "no_checkpoint_fallback", "no_startup_refresh_login_or_maintenance", "private_runner_payloads_and_errors_withheld"}
	}
	if req.Section == "cleanup_preview" {
		page.Limitations = []string{"explicit_exact_retained_task_manual_cleanup_proposal_only", "scope_selects_task_entire_related_resource_bundle_including_other_workspaces", "native_provider_reads_and_git_fetch_prune_may_refresh_reference_metadata", "no_cleanup_execution_or_apply_authority", "cached_task_inputs_with_native_point_in_time_checks", "each_page_repeats_native_preview_with_fresh_approval", "snapshot_is_not_an_executable_plan_or_consent", "registered_owner_counts_are_per_target_not_bundle_permission", "runtime_ownership_activity_and_fresh_execution_guards_not_run", "expiry_policy_and_automatic_eligibility_not_evaluated", "raw_paths_messages_names_and_operations_withheld", "at_most_256_active_refs_and_512_targets", "unknown_safety_notices_remain_unknown", "explicit_existing_inode_exclusive_lease_probes_may_transiently_contend", "missing_lease_file_is_unknown_not_no_leases", "lease_observations_are_point_in_time_not_reservations_or_holder_identity", "observed_lease_inode_or_contention_drift_invalidates_preview"}
	}
	if req.Section == "cleanup_preview" && req.CleanupMode == "expired" {
		for i, limitation := range page.Limitations {
			switch limitation {
			case "explicit_exact_retained_task_manual_cleanup_proposal_only":
				page.Limitations[i] = "explicit_exact_registered_expired_workspace_cleanup_proposal_only"
			case "scope_selects_task_entire_related_resource_bundle_including_other_workspaces":
				page.Limitations[i] = "effects_selected_by_production_gc_candidate_provider_reads_cover_owning_task"
			case "expiry_policy_and_automatic_eligibility_not_evaluated":
				page.Limitations[i] = "production_cached_expiry_gate_and_native_expiring_blockers_not_execution_eligibility"
			}
		}
	}
	if req.Section == "retirement_preview" {
		page.Limitations = []string{"explicit_exact_workspace_retirement_proposal_only", "cached_gc_candidate_with_fresh_native_registration_path_checks", "runtime_presence_and_state_not_probed", "registered_agent_ownership_counts_are_not_runtime_ownership_or_execution_permission", "stopped_registered_agents_block_retirement", "unavailable_owner_evidence_has_no_count", "runtime_ownership_activity_and_leases_require_fresh_execution_guards", "proposed_runtime_stops_may_interrupt_commands_and_services", "tmux_removal_may_lose_terminal_processes_and_contents", "no_git_fetch_refresh_login_locks_or_mutation", "preview_is_not_execution_eligibility_freshness_token_or_consent", "pending_resource_refresh_may_change_plan", "private_provider_operations_and_errors_withheld"}
	}
	end := min(offset+req.Limit, len(items))
	for {
		page.Items = items[offset:end]
		page.Complete = end == len(items)
		page.NextCursor = ""
		if !page.Complete {
			page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(snapshot + ":" + strconv.Itoa(end)))
		}
		output, _ := json.Marshal(page)
		pageBound := maxPageBytes
		if req.Section == "cleanup_preview" || req.Section == "operations" {
			pageBound = 32 * 1024
		}
		if len(output) <= pageBound {
			return page, nil
		}
		end--
		if end <= offset {
			return protocol.DiagnosticsPage{}, fmt.Errorf("diagnostic item exceeds output bound")
		}
	}
}
