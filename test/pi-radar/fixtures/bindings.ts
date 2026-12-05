export const bindingLimitations = [
  "free_form_content_withheld", "runtime_not_probed", "cleanup_planner_not_run",
  "provider_freshness_not_established", "text_fields_limited_to_512_bytes",
  "nested_lists_limited_to_16_entries", "historical_manual_intent_not_reconstructed",
  "registration_paths_are_not_observed_resource_presence",
];
export const bindingParent = "ref:" + "b".repeat(64);
export function bindingCursor(offset: number, snapshot = "a".repeat(64)): string {
  return Buffer.from(`${snapshot}:${offset}`).toString("base64url");
}
export function bindingFixture(scope = "origin"): any {
  const id = "binding:" + "c".repeat(64), evidence = "cached_daemon_state";
  return {
    diagnostics_schema: 44, section: "bindings", scope, available: true,
    feedback_workspace_id: "feedback", ...(scope === "origin" ? { origin_workspace_id: "origin" } : {}), evidence,
    inventory: {
      diagnostics_schema: 44, section: "bindings", evidence,
      observed_at: "2026-11-18T09:00:00.123456789Z", revision: 1, snapshot: "a".repeat(64), total: 1,
      items: [{ id, binding: { id, source_ref_id: bindingParent, record_id: "record", task_id: 7,
        source: "jira", kind: "issue", target_id: "ABC-123", key: "ABC-123", work_item: true, occurrences: 2 } }],
      pagination_complete: true, resource_refresh_pending: false, limitations: [...bindingLimitations],
    },
  };
}

export function sourceRefFixture(scope = "origin"): any {
  const data = bindingFixture(scope), id = "ref:" + "c".repeat(64);
  data.section = data.inventory.section = "source_refs";
  data.inventory.items = [{ id, source_ref: { id, provider_id: "jira:ABC-123", record_id: "record", task_id: 7,
    lifecycle_input: true, source: "jira", kind: "issue", role: "authoritative", lifecycle: "work_item",
    authority: "primary", active: true, observed_at: "2026-11-18T09:00:00Z", path: "/work/origin",
    workspace_id: "origin", agent_id: "worker", signal: "done", activity: "idle", authored: true,
    review: false, muted: false, binding_count: 2, binding_problem: false, cleanup_problem_count: 0 } }];
  return data;
}
