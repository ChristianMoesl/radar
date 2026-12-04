export const scheduleLimitations = [
  "free_form_content_withheld", "runtime_not_probed", "cleanup_planner_not_run",
  "provider_freshness_not_established", "text_fields_limited_to_512_bytes",
  "nested_lists_limited_to_16_entries", "historical_manual_intent_not_reconstructed",
  "registration_paths_are_not_observed_resource_presence",
];

export const scheduleCursor = (offset: number, snapshot = "b".repeat(64)) =>
  Buffer.from(`${snapshot}:${offset}`).toString("base64url");

export function scheduleFixture(scope = "origin"): any {
  const id = "agent-schedule:" + "a".repeat(64);
  const evidence = "fresh_schedule_checkpoints_runtime_errors_unknown";
  return {
    diagnostics_schema: 44, section: "agent_schedules", scope, available: true,
    feedback_workspace_id: "feedback", ...(scope === "origin" ? { origin_workspace_id: "origin" } : {}), evidence,
    inventory: {
      diagnostics_schema: 44, section: "agent_schedules", evidence,
      observed_at: "2026-11-18T12:00:00.123456789Z", revision: 1, snapshot: "b".repeat(64), total: 1,
      items: [{ id, agent_schedule: { id, agent_id: "stopped", schedule: {
        id: "native-schedule", name: "morning", enabled: false, time: "09:30", timezone: "Europe/Vienna",
        weekdays: ["mon", "fri"], next_due: "2026-11-19T08:30:00Z", pending_at: "2026-11-18T08:30:00Z",
        last_missed_at: "2026-11-17T08:30:00Z", delivery_problem: true,
        last_admission: { scheduled_at: "2026-11-16T08:30:00Z", accepted_at: "2026-11-16T08:30:01Z", task_id: 7, catch_up: true },
      } } }],
      pagination_complete: true, resource_refresh_pending: false, limitations: [...scheduleLimitations],
    },
  };
}
