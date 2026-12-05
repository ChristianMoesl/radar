import { bindingCursor, bindingFixture, sourceRefFixture } from "./bindings.ts";
export const taskCursor = bindingCursor;
export function taskFixture(scope = "origin"): any {
 const data = bindingFixture(scope), ref = sourceRefFixture().inventory.items[0].source_ref;
 data.section = data.inventory.section = "tasks";
 data.inventory.items = [{ id: "record", task: {
  record_id: "record", task_id: 7, state: "done", done_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", activity: "idle", review: false, acknowledged: true, decision_reason_available: true,
  authored_identity_count: 1, linking_component_records: 2, linking_blocked: true,
  gc_retention: { decision: "retention_gate_passed", ready_at: "2026-01-02T00:00:00Z", evidence: "production_gc_retention_gate_only" },
  lifecycle: { evidence: "production_lifecycle_evaluation_on_cached_inputs", decision: "source_completion_ready", source_state: "done", work_item_inputs: 1, done_work_item_inputs: 1, fallback_work_item_inputs: 0, authoritative_refs: 1, activity_holds: 0, review_holds: 0, recorded_review_pending: false, next_review_pending: false },
  source_count: 1, sources: [ref], truncated: false,
 } }];
 return data;
}
