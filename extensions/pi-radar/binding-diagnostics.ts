// Authored binding declarations are cached linking evidence, never live access or consent.
const object = (value: any, keys: string[]): value is Record<string, any> =>
  value !== null && typeof value === "object" && !Array.isArray(value) && Object.keys(value).every(key => keys.includes(key));
// DiagnosticText can replace every sliced byte and append a UTF-8 ellipsis.
const text = (value: any, max = 1539): boolean => typeof value === "string" && Buffer.byteLength(value, "utf8") <= max;
const integer = (value: any): boolean => Number.isSafeInteger(value) && value >= 0;
const limitations = [
  "free_form_content_withheld", "runtime_not_probed", "cleanup_planner_not_run",
  "provider_freshness_not_established", "text_fields_limited_to_512_bytes",
  "nested_lists_limited_to_16_entries", "historical_manual_intent_not_reconstructed",
  "registration_paths_are_not_observed_resource_presence",
];
type Query = { scope?: string; parent_id?: string; id?: string; limit?: number; cursor?: string };
const fail = (): never => { throw new Error("Invalid Radar binding metadata; no raw-state fallback or automatic retry"); };
function cursorOffset(value: any, snapshot: string): number {
  if (!text(value, 512) || !/^[A-Za-z0-9_-]+$/.test(value)) fail();
  const decoded = Buffer.from(value, "base64url").toString("utf8");
  if (Buffer.from(decoded).toString("base64url") !== value) fail();
  const parts = decoded.split(":");
  if (parts.length !== 2 || parts[0] !== snapshot || !/^(?:0|[1-9][0-9]*)$/.test(parts[1])) fail();
  const offset = Number(parts[1]);
  if (!integer(offset)) fail();
  return offset;
}
function validateInventory(data: any, params: Query): void {
  const scope = params.scope ?? "origin", evidence = "cached_daemon_state", limit = params.limit ?? 20;
  if (!["origin", "feedback", "installation"].includes(scope) || !Number.isInteger(limit) || limit < 1 || limit > 50 || !object(data, ["diagnostics_schema", "section", "scope", "available", "feedback_workspace_id", "origin_workspace_id", "evidence", "reason", "inventory"]) || data.diagnostics_schema !== 44 || data.section !== "bindings" || data.scope !== scope || !text(data.feedback_workspace_id, 512) || !data.feedback_workspace_id || (data.origin_workspace_id !== undefined && (scope !== "origin" || !text(data.origin_workspace_id, 512) || !data.origin_workspace_id))) fail();
  if (data.available === false) {
    if (data.evidence !== "unavailable" || data.inventory !== undefined || !["origin_not_registered", "daemon_unavailable", "snapshot_changed_restart_pagination"].includes(data.reason) || (data.reason === "origin_not_registered" && (scope !== "origin" || data.origin_workspace_id !== undefined))) fail();
    return;
  }
  const page = data.inventory;
  if (data.available !== true || data.reason !== undefined || data.evidence !== evidence || (scope === "origin" && !data.origin_workspace_id) || !object(page, ["diagnostics_schema", "section", "evidence", "observed_at", "revision", "snapshot", "total", "items", "next_cursor", "pagination_complete", "resource_refresh_pending", "limitations"])) fail();
  if (page.diagnostics_schema !== 44 || page.section !== "bindings" || page.evidence !== evidence || !text(page.observed_at, 35) || !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(page.observed_at) || page.observed_at.startsWith("0000-") || !Number.isFinite(Date.parse(page.observed_at)) || new Date(page.observed_at).toISOString().slice(0, 19) !== page.observed_at.slice(0, 19) || !integer(page.revision) || typeof page.snapshot !== "string" || !/^[a-f0-9]{64}$/.test(page.snapshot) || !integer(page.total) || !Array.isArray(page.items) || page.items.length > limit || typeof page.pagination_complete !== "boolean" || typeof page.resource_refresh_pending !== "boolean" || !Array.isArray(page.limitations) || page.limitations.length !== limitations.length || new Set(page.limitations).size !== limitations.length || page.limitations.some((value: any) => !limitations.includes(value)) || Buffer.byteLength(JSON.stringify(page), "utf8") > 256 * 1024) fail();
  const offset = params.cursor ? cursorOffset(params.cursor, page.snapshot) : 0, end = offset + page.items.length;
  if (offset > page.total || !integer(end) || end > page.total || page.pagination_complete !== (end === page.total) || (params.id && page.total > 1)) fail();
  if (page.pagination_complete) {
    if (page.next_cursor !== undefined) fail();
  } else if (page.items.length === 0 || cursorOffset(page.next_cursor, page.snapshot) !== end) fail();
  let previous = "";
  for (const row of page.items) {
    if (!object(row, ["id", "binding"]) || typeof row.id !== "string" || !/^binding:[a-f0-9]{64}$/.test(row.id) || row.id <= previous || (params.id && row.id !== params.id)) fail();
    previous = row.id;
    const binding = row.binding;
    if (!object(binding, ["id", "source_ref_id", "record_id", "task_id", "source", "kind", "target_id", "key", "work_item", "occurrences"]) || binding.id !== row.id || typeof binding.source_ref_id !== "string" || !/^ref:[a-f0-9]{64}$/.test(binding.source_ref_id) || (params.parent_id && binding.source_ref_id !== params.parent_id) || ["source", "kind", "target_id"].some(key => !text(binding[key])) || typeof binding.work_item !== "boolean" || !integer(binding.occurrences) || binding.occurrences < 1) fail();
    for (const key of ["record_id", "key"]) if (binding[key] !== undefined && (!text(binding[key]) || !binding[key])) fail();
    if (binding.task_id !== undefined && (!integer(binding.task_id) || binding.task_id < 1)) fail();
  }
}
export function parseBindingDiagnostics(stdout: string, params: Query): Record<string, any> {
  try {
    if (Buffer.byteLength(stdout, "utf8") > 300 * 1024) fail();
    const data = JSON.parse(stdout);
    validateInventory(data, params);
    return data;
  } catch { return fail(); } // Never quote private JSON or substitute raw state on failure.
}
