// Registered relationships and cached retention are not observed runtimes or cleanup consent.
const object = (value: any, keys: string[]): value is Record<string, any> =>
 value !== null && typeof value === "object" && !Array.isArray(value) && Object.keys(value).every(key => keys.includes(key));
// Native byte clipping may replace each invalid byte before appending an ellipsis.
const text = (value: any, max = 1539): boolean => typeof value === "string" && Buffer.byteLength(value, "utf8") <= max;
const integer = (value: any): boolean => Number.isSafeInteger(value) && value >= 0;
const timestamp = (value: any): boolean => text(value, 35) && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(value) && !value.startsWith("0000-") && Number.isFinite(Date.parse(value)) && new Date(value).toISOString().slice(0, 19) === value.slice(0, 19);
const limitations = ["free_form_content_withheld", "runtime_not_probed", "cleanup_planner_not_run", "provider_freshness_not_established", "text_fields_limited_to_512_bytes", "nested_lists_limited_to_16_entries", "historical_manual_intent_not_reconstructed", "registration_paths_are_not_observed_resource_presence"];
const evidence = ["fresh_registration_with_cached_task_ownership_including_history", "fresh_registration_with_cached_task_ownership_agent_ownership_unavailable"];
type Query = { scope?: string; parent_id?: string; id?: string; limit?: number; cursor?: string };
const fail = (): never => { throw new Error("Invalid Radar workspace resource metadata; no raw-state fallback or automatic retry"); };
function cursorOffset(value: any, snapshot: string): number {
 if (!text(value, 512) || !/^[A-Za-z0-9_-]+$/.test(value)) fail();
 const decoded = Buffer.from(value, "base64url").toString("utf8"), parts = decoded.split(":");
 if (Buffer.from(decoded).toString("base64url") !== value || parts.length !== 2 || parts[0] !== snapshot || !/^(?:0|[1-9][0-9]*)$/.test(parts[1])) fail();
 const offset = Number(parts[1]); if (!integer(offset)) fail(); return offset;
}
function validate(data: any, params: Query): void {
 const scope = params.scope ?? "origin", limit = params.limit ?? 20;
 if (!["origin", "feedback", "installation"].includes(scope) || !Number.isInteger(limit) || limit < 1 || limit > 50 || !object(data, ["diagnostics_schema", "section", "scope", "available", "feedback_workspace_id", "origin_workspace_id", "evidence", "reason", "inventory"]) || data.diagnostics_schema !== 44 || data.section !== "workspace_resources" || data.scope !== scope || !text(data.feedback_workspace_id, 512) || !data.feedback_workspace_id || (data.origin_workspace_id !== undefined && (scope !== "origin" || !text(data.origin_workspace_id, 512) || !data.origin_workspace_id))) fail();
 if (data.available === false) {
  if (data.evidence !== "unavailable" || data.inventory !== undefined || !["origin_not_registered", "daemon_unavailable", "snapshot_changed_restart_pagination"].includes(data.reason) || (data.reason === "origin_not_registered" && (scope !== "origin" || data.origin_workspace_id !== undefined))) fail();
  return;
 }
 const page = data.inventory;
 if (data.available !== true || data.reason !== undefined || !evidence.includes(data.evidence) || (scope === "origin" && !data.origin_workspace_id) || !object(page, ["diagnostics_schema", "section", "evidence", "observed_at", "revision", "snapshot", "total", "items", "next_cursor", "pagination_complete", "resource_refresh_pending", "limitations"])) fail();
 if (page.diagnostics_schema !== 44 || page.section !== "workspace_resources" || page.evidence !== data.evidence || !timestamp(page.observed_at) || !integer(page.revision) || typeof page.snapshot !== "string" || !/^[a-f0-9]{64}$/.test(page.snapshot) || !integer(page.total) || !Array.isArray(page.items) || page.items.length > limit || typeof page.pagination_complete !== "boolean" || typeof page.resource_refresh_pending !== "boolean" || !Array.isArray(page.limitations) || page.limitations.length !== limitations.length || new Set(page.limitations).size !== limitations.length || page.limitations.some((v: any) => !limitations.includes(v)) || Buffer.byteLength(JSON.stringify(page), "utf8") > 256 * 1024) fail();
 const offset = params.cursor ? cursorOffset(params.cursor, page.snapshot) : 0, end = offset + page.items.length;
 if (offset > page.total || !integer(end) || end > page.total || page.pagination_complete !== (end === page.total) || (params.id && page.total > 1)) fail();
 if (page.pagination_complete) { if (page.next_cursor !== undefined) fail(); }
 else if (page.items.length === 0 || cursorOffset(page.next_cursor, page.snapshot) !== end) fail();
 let previous = "";
 for (const row of page.items) {
  if (!object(row, ["id", "workspace_resource"]) || typeof row.id !== "string" || !/^workspace-resource:[a-f0-9]{64}$/.test(row.id) || row.id <= previous || (params.id && row.id !== params.id)) fail();
  previous = row.id;
  const view = row.workspace_resource, fields: Record<string, string[]> = { member: ["member"], mount: ["mount"], port: ["port"], task_owner: ["record_id", "task"], agent_owner: ["agent_id"] };
  if (!object(view, ["id", "workspace_id", "kind", "evidence", "occurrences", "member", "mount", "port", "record_id", "task", "agent_id"]) || view.id !== row.id || !text(view.workspace_id) || !view.workspace_id || typeof view.kind !== "string" || !Object.hasOwn(fields, view.kind) || !integer(view.occurrences) || view.occurrences < 1) fail();
  if (params.parent_id) {
   const bytes = Buffer.from(params.parent_id, "utf8"), parent = bytes.length > 512 ? bytes.subarray(0, 512).toString("utf8") + "…" : params.parent_id;
   if (view.workspace_id !== parent) fail();
  }
  if (view.evidence !== (view.kind === "task_owner" ? "cached_task_ownership_including_history" : "fresh_registration")) fail();
  for (const key of ["member", "mount", "port", "record_id", "task", "agent_id"]) if ((view[key] !== undefined) !== fields[view.kind].includes(key)) fail();
  if (view.kind === "member" && (!object(view.member, ["path", "repository"]) || !text(view.member.path) || !text(view.member.repository))) fail();
  if (view.kind === "mount" && (!object(view.mount, ["path", "read_only"]) || !text(view.mount.path) || typeof view.mount.read_only !== "boolean")) fail();
  // These are native configured integers, not a network-validity or listening-service claim.
  if (view.kind === "port" && (!object(view.port, ["host_port", "sandbox_port"]) || !Number.isSafeInteger(view.port.host_port) || !Number.isSafeInteger(view.port.sandbox_port))) fail();
  if (view.kind === "agent_owner" && (page.evidence !== evidence[0] || !text(view.agent_id) || !view.agent_id)) fail();
  if (view.kind === "task_owner") {
   const task = view.task, gate = task?.gc_retention;
   if (!text(view.record_id) || !view.record_id || !object(task, ["gc_retention", "task_id", "state", "done_at", "expiry_at", "activity", "review"]) || !integer(task.task_id) || !text(task.state) || !["idle", "busy", "waiting"].includes(task.activity) || typeof task.review !== "boolean" || !object(gate, ["decision", "ready_at", "evidence"]) || gate.evidence !== "production_gc_retention_gate_only" || !["task_not_done", "retention_pending", "completion_time_missing_or_invalid", "retention_gate_passed", "agent_work_or_review_pending"].includes(gate.decision)) fail();
   for (const [value, key] of [[task, "done_at"], [task, "expiry_at"], [gate, "ready_at"]]) if (value[key] !== undefined && (!text(value[key]) || !value[key])) fail();
   if ((task.expiry_at !== undefined && !timestamp(task.expiry_at)) || (gate.ready_at !== undefined && !timestamp(gate.ready_at))) fail();
   if ((task.state !== "done") !== (gate.decision === "task_not_done") || (gate.ready_at !== undefined) !== ["retention_pending", "retention_gate_passed", "agent_work_or_review_pending"].includes(gate.decision)) fail();
  }
 }
}
export function parseWorkspaceResources(stdout: string, params: Query): Record<string, any> {
 try {
  if (Buffer.byteLength(stdout, "utf8") > 300 * 1024) fail();
  const data = JSON.parse(stdout); validate(data, params); return data;
 } catch { return fail(); } // Never quote private JSON or substitute raw registration on failure.
}
