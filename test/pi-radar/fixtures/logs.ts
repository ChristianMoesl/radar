export function logFixture() {
  return {
    diagnostics_schema: 44, section: "logs", scope: "installation", private: true,
    available: true, evidence: "bounded_native_log_metadata_not_operation_history",
    warning: "Private installation-wide log metadata only. Raw messages/errors/values are withheld. Missing evidence and completed timings are not success; approval does not authorize publication.",
    logs: {
      entries: [] as any[], snapshot: "a".repeat(64), pagination_complete: true,
      window_truncated: false, partial_tail_withheld: false, scanned_bytes: 0,
      scanned_lines: 0, unparsed_lines: 0, query_unknown_lines: 0, matching_in_window: 0,
      limitations: [
        "private_installation_wide_log_not_workspace_health",
        "latest_1_MiB_of_configured_file_only_no_rotation_history",
        "native_wall_clock_seconds_timezone_and_historical_zone_unknown",
        "unparsed_or_missing_filter_evidence_is_unknown_not_absence",
        "free_form_messages_errors_values_and_raw_identities_withheld",
        "native_text_not_authenticated_or_atomic_operation_history",
        "timing_completion_is_not_success",
        "outcomes_targets_retries_and_live_locks_unknown_unless_separately_observed",
      ],
    },
  };
}

export function logEntryFixture() {
  return {
    id: "b".repeat(64), time: "2026-11-16 12:01:00", severity: "error",
    event: "operation_phase_completed", phase: "workspace_setup", duration_ms: 1.25,
    identities: [{ field: "provider", id: "c".repeat(64) }],
    outcome: "unknown_not_recorded", details_available: true,
  };
}

export function populatedLogFixture() {
  const data = logFixture();
  data.logs.entries.push(logEntryFixture());
  Object.assign(data.logs, { scanned_bytes: 1024, scanned_lines: 1, matching_in_window: 1 });
  return data;
}

export function logCursor(offset: number, snapshot = "a".repeat(64)) {
  return Buffer.from(`${snapshot}:${offset}`).toString("base64url");
}
