import { bindingCursor, bindingFixture } from "./bindings.ts";
export const gcPlanCursor = bindingCursor;
export function gcPlanFixture(scope = "origin"): any {
 const data = bindingFixture(scope), id = "gc-plan:" + "c".repeat(64);
 data.section = data.inventory.section = "gc_plan";
 data.evidence = data.inventory.evidence = "production_gc_plan_on_cached_inputs";
 data.inventory.limitations = ["free_form_content_withheld", "runtime_not_probed", "provider_preview_not_run", "provider_freshness_not_established", "ownership_and_leases_not_checked", "candidate_is_not_execution_eligibility_or_consent", "pending_resource_refresh_may_change_plan", "text_fields_limited_to_512_bytes", "scope_selects_owning_task_including_related_resources"];
 data.inventory.items = [{ id, gc_plan: { id, record_id: "record", task_id: 7, decision: "candidate", path: "/registered/workspace", workspace_id: "workspace", next_stage: "runtime_retirement", expiry_at: "2026-01-08T00:00:00Z", gc_retention: { decision: "retention_gate_passed", ready_at: "2026-01-02T00:00:00Z", evidence: "production_gc_retention_gate_only" }, evidence: data.evidence, execution_eligibility: "unknown_provider_ownership_lease_checks_not_run", occurrences: 2 } }];
 return data;
}
