// Retained tasks, references and authored bindings are cached evidence, never live access or consent.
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
type Query = { scope?: string; parent_id?: string; id?: string; state?: string; limit?: number; cursor?: string };
const clipped = (value: string): string => { const bytes = Buffer.from(value, "utf8"); return bytes.length > 512 ? bytes.subarray(0, 512).toString("utf8") + "…" : value; };
const timestamp = (value: any): boolean => text(value, 35) && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(value) && !value.startsWith("0000-") && Number.isFinite(Date.parse(value)) && new Date(value).toISOString().slice(0, 19) === value.slice(0, 19);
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
function validateInventory(data: any, params: Query, section: "bindings" | "source_refs" | "tasks" = "bindings"): void {
  const scope = params.scope ?? "origin", evidence = "cached_daemon_state", limit = params.limit ?? 20;
  if (!["origin", "feedback", "installation"].includes(scope) || !Number.isInteger(limit) || limit < 1 || limit > 50 || !object(data, ["diagnostics_schema", "section", "scope", "available", "feedback_workspace_id", "origin_workspace_id", "evidence", "reason", "inventory"]) || data.diagnostics_schema !== 44 || data.section !== section || data.scope !== scope || !text(data.feedback_workspace_id, 512) || !data.feedback_workspace_id || (data.origin_workspace_id !== undefined && (scope !== "origin" || !text(data.origin_workspace_id, 512) || !data.origin_workspace_id))) fail();
  if (data.available === false) {
    if (data.evidence !== "unavailable" || data.inventory !== undefined || !["origin_not_registered", "daemon_unavailable", "snapshot_changed_restart_pagination"].includes(data.reason) || (data.reason === "origin_not_registered" && (scope !== "origin" || data.origin_workspace_id !== undefined))) fail();
    return;
  }
  const page = data.inventory;
  if (data.available !== true || data.reason !== undefined || data.evidence !== evidence || (scope === "origin" && !data.origin_workspace_id) || !object(page, ["diagnostics_schema", "section", "evidence", "observed_at", "revision", "snapshot", "total", "items", "next_cursor", "pagination_complete", "resource_refresh_pending", "limitations"])) fail();
  if (page.diagnostics_schema !== 44 || page.section !== section || page.evidence !== evidence || !timestamp(page.observed_at) || !integer(page.revision) || typeof page.snapshot !== "string" || !/^[a-f0-9]{64}$/.test(page.snapshot) || !integer(page.total) || !Array.isArray(page.items) || page.items.length > limit || typeof page.pagination_complete !== "boolean" || typeof page.resource_refresh_pending !== "boolean" || !Array.isArray(page.limitations) || page.limitations.length !== limitations.length || new Set(page.limitations).size !== limitations.length || page.limitations.some((value: any) => !limitations.includes(value)) || Buffer.byteLength(JSON.stringify(page), "utf8") > 256 * 1024) fail();
  const offset = params.cursor ? cursorOffset(params.cursor, page.snapshot) : 0, end = offset + page.items.length;
  if (offset > page.total || !integer(end) || end > page.total || page.pagination_complete !== (end === page.total) || (section !== "tasks" && params.id && page.total > 1)) fail();
  if (page.pagination_complete) {
    if (page.next_cursor !== undefined) fail();
  } else if (page.items.length === 0 || cursorOffset(page.next_cursor, page.snapshot) !== end) fail();
  let previous = "";
  for (const row of page.items) {
    if (section === "tasks") {
      // Native display IDs are clipped before sorting; distinct long IDs can coincide.
      if (!object(row, ["id", "task"]) || !text(row.id) || !row.id || Buffer.compare(Buffer.from(row.id), Buffer.from(previous)) < 0) fail();
      previous = row.id; validateTask(row, params); continue;
    }
    const reference = section === "source_refs";
    if (!object(row, ["id", reference ? "source_ref" : "binding"]) || typeof row.id !== "string" || !(reference ? /^ref:[a-f0-9]{64}$/ : /^binding:[a-f0-9]{64}$/).test(row.id) || row.id <= previous || (params.id && row.id !== params.id)) fail();
    previous = row.id;
    if (reference) { validateReference(row, params); continue; }
    const binding = row.binding;
    if (!object(binding, ["id", "source_ref_id", "record_id", "task_id", "source", "kind", "target_id", "key", "work_item", "occurrences"]) || binding.id !== row.id || typeof binding.source_ref_id !== "string" || !/^ref:[a-f0-9]{64}$/.test(binding.source_ref_id) || (params.parent_id && binding.source_ref_id !== params.parent_id) || ["source", "kind", "target_id"].some(key => !text(binding[key])) || typeof binding.work_item !== "boolean" || !integer(binding.occurrences) || binding.occurrences < 1) fail();
    for (const key of ["record_id", "key"]) if (binding[key] !== undefined && (!text(binding[key]) || !binding[key])) fail();
    if (binding.task_id !== undefined && (!integer(binding.task_id) || binding.task_id < 1)) fail();
  }
}
function validateReference(row: any, params: Query): void {
  const ref = row.source_ref;
  if (!object(ref, ["id", "provider_id", "record_id", "task_id", "lifecycle_input", "source", "kind", "role", "lifecycle", "authority", "active", "observed_at", "path", "workspace_id", "agent_id", "signal", "activity", "authored", "review", "muted", "binding_count", "binding_problem", "cleanup_problem_count"]) || ref.id !== row.id || ["provider_id", "source", "kind"].some(key => !text(ref[key])) || !["", "authoritative", "informational"].includes(ref.role) || !["", "work_item", "workspace", "resource"].includes(ref.lifecycle) || !["", "primary", "contributing", "none"].includes(ref.authority) || !["idle", "busy", "waiting"].includes(ref.activity)) fail();
  for (const key of ["lifecycle_input", "active", "authored", "review", "muted", "binding_problem"]) if (typeof ref[key] !== "boolean") fail();
  for (const key of ["binding_count", "cleanup_problem_count"]) if (!integer(ref[key])) fail();
  for (const key of ["record_id", "observed_at", "path", "workspace_id", "agent_id", "signal"]) if (ref[key] !== undefined && (!text(ref[key]) || !ref[key])) fail();
  if (ref.task_id !== undefined && (!integer(ref.task_id) || ref.task_id < 1)) fail();
  // Native parent selection accepts the full retained record identity or its numeric task ID.
  // Only the recorded text projection is clipped; opaque ref IDs remain exact selectors.
  if (params.parent_id) {
    const bytes = Buffer.from(params.parent_id, "utf8");
    const parent = bytes.length > 512 ? bytes.subarray(0, 512).toString("utf8") + "…" : params.parent_id;
    if (ref.record_id !== parent && (ref.task_id === undefined || String(ref.task_id) !== params.parent_id)) fail();
  }
}
function validateTask(row: any, params: Query): void {
  const task = row.task, lifecycle = task?.lifecycle, gate = task?.gc_retention;
  if (!object(task, ["gc_retention", "authored_identity_count", "linking_component_records", "linking_blocked", "lifecycle", "record_id", "task_id", "state", "done_at", "updated_at", "activity", "review", "acknowledged", "decision_reason_available", "source_count", "sources", "truncated"]) || task.record_id !== row.id || !text(task.state) || !["idle", "busy", "waiting"].includes(task.activity)) fail();
  for (const key of ["task_id", "authored_identity_count", "linking_component_records", "source_count"]) if (!integer(task[key])) fail();
  for (const key of ["linking_blocked", "review", "acknowledged", "decision_reason_available", "truncated"]) if (typeof task[key] !== "boolean") fail();
  // Recorded timestamps may be malformed; the production gate, not Pi, evaluates them.
  for (const key of ["done_at", "updated_at"]) if (task[key] !== undefined && (!text(task[key]) || !task[key])) fail();
  if ((params.id && task.record_id !== clipped(params.id) && String(task.task_id) !== params.id) || (params.state && task.state !== clipped(params.state))) fail();
  if (!Array.isArray(task.sources) || task.sources.length !== Math.min(task.source_count, 16) || task.truncated !== (task.source_count > 16)) fail();
  for (const ref of task.sources) {
    if (typeof ref?.id !== "string" || !/^ref:[a-f0-9]{64}$/.test(ref.id)) fail();
    validateReference({ id: ref.id, source_ref: ref }, {});
    // Native sourceView clips the already-projected task identity once more.
    if (ref.record_id !== clipped(task.record_id) || ref.task_id !== (task.task_id || undefined)) fail();
  }
  if (!object(lifecycle, ["evidence", "decision", "source_state", "work_item_inputs", "done_work_item_inputs", "fallback_work_item_inputs", "authoritative_refs", "activity_holds", "review_holds", "recorded_review_pending", "next_review_pending"]) || lifecycle.evidence !== "production_lifecycle_evaluation_on_cached_inputs" || !["no_work_item_inputs", "work_item_not_done", "activity_or_review_pending", "durable_review_pending", "source_completion_ready"].includes(lifecycle.decision) || typeof lifecycle.recorded_review_pending !== "boolean" || typeof lifecycle.next_review_pending !== "boolean") fail();
  for (const key of ["work_item_inputs", "done_work_item_inputs", "fallback_work_item_inputs", "authoritative_refs", "activity_holds", "review_holds"]) if (!integer(lifecycle[key]) || lifecycle[key] > task.source_count) fail();
  if (lifecycle.done_work_item_inputs > lifecycle.work_item_inputs || lifecycle.fallback_work_item_inputs > lifecycle.work_item_inputs || lifecycle.work_item_inputs > lifecycle.authoritative_refs || lifecycle.activity_holds > lifecycle.authoritative_refs || lifecycle.review_holds > lifecycle.authoritative_refs || lifecycle.source_state !== (lifecycle.decision === "no_work_item_inputs" ? "unchanged" : lifecycle.decision === "source_completion_ready" ? "done" : "active")) fail();
  const ready = ["retention_pending", "retention_gate_passed", "agent_work_or_review_pending"];
  if (!object(gate, ["decision", "ready_at", "evidence"]) || gate.evidence !== "production_gc_retention_gate_only" || !["task_not_done", "completion_time_missing_or_invalid", ...ready].includes(gate.decision) || (gate.ready_at !== undefined) !== ready.includes(gate.decision) || (gate.ready_at !== undefined && !timestamp(gate.ready_at))) fail();
  // Do not recompute lifecycle/linking/retention from a possibly truncated source list.
}
export function parseTaskDiagnostics(stdout: string, params: Query): Record<string, any> {
  try {
    if (Buffer.byteLength(stdout, "utf8") > 300 * 1024) fail();
    const data = JSON.parse(stdout); validateInventory(data, params, "tasks"); return data;
  } catch { throw new Error("Invalid Radar task metadata; no raw-state fallback or automatic retry"); }
}
export function parseSourceRefDiagnostics(stdout: string, params: Query): Record<string, any> {
  try {
    if (Buffer.byteLength(stdout, "utf8") > 300 * 1024) fail();
    const data = JSON.parse(stdout);
    validateInventory(data, params, "source_refs");
    return data;
  } catch { throw new Error("Invalid Radar source-reference metadata; no raw-state fallback or automatic retry"); }
}
export function parseBindingDiagnostics(stdout: string, params: Query): Record<string, any> {
  try {
    if (Buffer.byteLength(stdout, "utf8") > 300 * 1024) fail();
    const data = JSON.parse(stdout);
    validateInventory(data, params);
    return data;
  } catch { return fail(); } // Never quote private JSON or substitute raw state on failure.
}
