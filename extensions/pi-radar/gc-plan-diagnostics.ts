// Cached production planning facts, never provider preflight, execution eligibility or consent.
const object = (value: any, keys: string[]): value is Record<string, any> =>
 value !== null && typeof value === "object" && !Array.isArray(value) && Object.keys(value).every(key => keys.includes(key));
// DiagnosticText can replace every clipped byte before appending an ellipsis.
const text = (value: any, max = 1539): boolean => typeof value === "string" && Buffer.byteLength(value, "utf8") <= max;
const integer = (value: any): boolean => Number.isSafeInteger(value) && value >= 0;
const timestamp = (value: any): boolean => text(value, 35) && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(value) && !value.startsWith("0000-") && Number.isFinite(Date.parse(value)) && new Date(value).toISOString().slice(0, 19) === value.slice(0, 19);
const limitations = ["free_form_content_withheld", "runtime_not_probed", "provider_preview_not_run", "provider_freshness_not_established", "ownership_and_leases_not_checked", "candidate_is_not_execution_eligibility_or_consent", "pending_resource_refresh_may_change_plan", "text_fields_limited_to_512_bytes", "scope_selects_owning_task_including_related_resources"];
const retention = ["task_not_done", "retention_pending", "completion_time_missing_or_invalid", "retention_gate_passed", "agent_work_or_review_pending"];
type Query = { scope?: string; parent_id?: string; id?: string; limit?: number; cursor?: string };
const fail = (): never => { throw new Error("Invalid Radar GC plan metadata; no raw-state fallback or automatic retry"); };
function cursorOffset(value: any, snapshot: string): number {
 if (!text(value, 512) || !/^[A-Za-z0-9_-]+$/.test(value)) fail();
 const decoded = Buffer.from(value, "base64url").toString("utf8"), parts = decoded.split(":");
 if (Buffer.from(decoded).toString("base64url") !== value || parts.length !== 2 || parts[0] !== snapshot || !/^(?:0|[1-9][0-9]*)$/.test(parts[1])) fail();
 const offset = Number(parts[1]); if (!integer(offset)) fail(); return offset;
}
function validate(data: any, params: Query): void {
 const scope = params.scope ?? "origin", limit = params.limit ?? 20, evidence = "production_gc_plan_on_cached_inputs";
 if (!["origin", "feedback", "installation"].includes(scope) || !Number.isInteger(limit) || limit < 1 || limit > 50 || !object(data, ["diagnostics_schema", "section", "scope", "available", "feedback_workspace_id", "origin_workspace_id", "evidence", "reason", "inventory"]) || data.diagnostics_schema !== 44 || data.section !== "gc_plan" || data.scope !== scope || !text(data.feedback_workspace_id, 512) || !data.feedback_workspace_id || (data.origin_workspace_id !== undefined && (scope !== "origin" || !text(data.origin_workspace_id, 512) || !data.origin_workspace_id))) fail();
 if (data.available === false) {
  if (data.evidence !== "unavailable" || data.inventory !== undefined || !["origin_not_registered", "daemon_unavailable", "snapshot_changed_restart_pagination"].includes(data.reason) || (data.reason === "origin_not_registered" && (scope !== "origin" || data.origin_workspace_id !== undefined))) fail();
  return;
 }
 const page = data.inventory;
 if (data.available !== true || data.reason !== undefined || data.evidence !== evidence || (scope === "origin" && !data.origin_workspace_id) || !object(page, ["diagnostics_schema", "section", "evidence", "observed_at", "revision", "snapshot", "total", "items", "next_cursor", "pagination_complete", "resource_refresh_pending", "limitations"])) fail();
 if (page.diagnostics_schema !== 44 || page.section !== "gc_plan" || page.evidence !== evidence || !timestamp(page.observed_at) || !integer(page.revision) || typeof page.snapshot !== "string" || !/^[a-f0-9]{64}$/.test(page.snapshot) || !integer(page.total) || !Array.isArray(page.items) || page.items.length > limit || typeof page.pagination_complete !== "boolean" || typeof page.resource_refresh_pending !== "boolean" || !Array.isArray(page.limitations) || page.limitations.length !== limitations.length || new Set(page.limitations).size !== limitations.length || page.limitations.some((v: any) => !limitations.includes(v)) || Buffer.byteLength(JSON.stringify(page), "utf8") > 256 * 1024) fail();
 const offset = params.cursor ? cursorOffset(params.cursor, page.snapshot) : 0, end = offset + page.items.length;
 if (offset > page.total || !integer(end) || end > page.total || page.pagination_complete !== (end === page.total) || (params.id && page.total > 1)) fail();
 if (page.pagination_complete) { if (page.next_cursor !== undefined) fail(); }
 else if (page.items.length === 0 || cursorOffset(page.next_cursor, page.snapshot) !== end) fail();
 let previous = "";
 for (const row of page.items) {
  if (!object(row, ["id", "gc_plan"]) || typeof row.id !== "string" || !/^gc-plan:[a-f0-9]{64}$/.test(row.id) || row.id <= previous || (params.id && row.id !== params.id)) fail();
  previous = row.id;
  const view = row.gc_plan, gate = view?.gc_retention;
  if (!object(view, ["id", "record_id", "task_id", "decision", "path", "workspace_id", "next_stage", "expiry_at", "gc_retention", "evidence", "execution_eligibility", "occurrences"]) || view.id !== row.id || !text(view.record_id) || !view.record_id || !integer(view.task_id) || !integer(view.occurrences) || view.occurrences < 1 || view.evidence !== evidence || view.execution_eligibility !== "unknown_provider_ownership_lease_checks_not_run" || !["candidate", "outside_workspace_root", "no_workspace_candidates", ...retention.filter(v => v !== "retention_gate_passed")].includes(view.decision) || !object(gate, ["decision", "ready_at", "evidence"]) || !retention.includes(gate.decision) || gate.evidence !== "production_gc_retention_gate_only") fail();
  if (params.parent_id) {
   const bytes = Buffer.from(params.parent_id, "utf8"), parent = bytes.length > 512 ? bytes.subarray(0, 512).toString("utf8") + "…" : params.parent_id;
   if (view.record_id !== parent && String(view.task_id) !== params.parent_id) fail();
  }
  for (const key of ["path", "workspace_id"]) if (view[key] !== undefined && (!text(view[key]) || !view[key])) fail();
  if ((gate.ready_at !== undefined && !timestamp(gate.ready_at)) || (gate.ready_at !== undefined) !== ["retention_pending", "retention_gate_passed", "agent_work_or_review_pending"].includes(gate.decision) || (view.expiry_at !== undefined && !timestamp(view.expiry_at))) fail();
  // Validate the finite projection, not the planner's clock, location or eligibility rules.
  if (view.decision === "candidate") {
   if (!view.path || !["safe_cleanup", "runtime_retirement", "expired_cleanup"].includes(view.next_stage) || gate.decision !== "retention_gate_passed" || (view.next_stage === "safe_cleanup" ? view.workspace_id !== undefined || view.expiry_at !== undefined : view.workspace_id === undefined || view.expiry_at === undefined)) fail();
  } else {
   if (view.next_stage !== undefined || view.expiry_at !== undefined) fail();
   if (view.decision === "outside_workspace_root" && (!view.path || gate.decision !== "retention_gate_passed")) fail();
   if (view.decision === "no_workspace_candidates" && (view.path !== undefined || view.workspace_id !== undefined || gate.decision !== "retention_gate_passed")) fail();
   if (["task_not_done", "retention_pending", "agent_work_or_review_pending"].includes(view.decision) && (view.path !== undefined || view.workspace_id !== undefined || gate.decision !== view.decision)) fail();
  }
 }
}
export function parseGCPlan(stdout: string, params: Query): Record<string, any> {
 try {
  if (Buffer.byteLength(stdout, "utf8") > 300 * 1024) fail();
  const data = JSON.parse(stdout); validate(data, params); return data;
 } catch { return fail(); } // Never quote private JSON or substitute raw state on failure.
}
