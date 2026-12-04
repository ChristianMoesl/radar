// These are checkpoint observations, never runner liveness, event execution or consent.
const object = (value: any, keys: string[]): value is Record<string, any> =>
  value !== null && typeof value === "object" && !Array.isArray(value) && Object.keys(value).every(key => keys.includes(key));
// Native DiagnosticText can expand each sliced byte to a replacement character.
const text = (value: any, max = 1539): boolean => typeof value === "string" && value.length > 0 && Buffer.byteLength(value, "utf8") <= max;
const integer = (value: any): boolean => Number.isSafeInteger(value) && value >= 0;
const time = (value: any): boolean => text(value, 35) && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(value) && Number.isFinite(Date.parse(value)) && new Date(value).toISOString().slice(0, 19) === value.slice(0, 19);

// Both the truncated agent summary and complete inventory use the native
// DiagnosticAgentSchedule projection; do not evolve two receiving contracts.
export function validateAgentSchedule(schedule: any, fail: () => never): void {
  if (!object(schedule, ["id", "name", "enabled", "time", "timezone", "weekdays", "next_due", "pending_at", "last_missed_at", "last_admission", "delivery_problem"]) || !text(schedule.id) || !text(schedule.name, 64) || !/^[a-z0-9_-]+$/.test(schedule.name) || typeof schedule.enabled !== "boolean" || typeof schedule.delivery_problem !== "boolean" || typeof schedule.time !== "string" || !/^(?:[01][0-9]|2[0-3]):[0-5][0-9]$/.test(schedule.time) || !text(schedule.timezone) || !Array.isArray(schedule.weekdays) || schedule.weekdays.length < 1 || schedule.weekdays.length > 7 || new Set(schedule.weekdays).size !== schedule.weekdays.length || schedule.weekdays.some((day: unknown) => typeof day !== "string" || !["sun", "mon", "tue", "wed", "thu", "fri", "sat"].includes(day))) fail();
  for (const key of ["next_due", "pending_at", "last_missed_at"]) if (schedule[key] !== undefined && !time(schedule[key])) fail();
  if (schedule.last_admission !== undefined) {
    const admission = schedule.last_admission;
    if (!object(admission, ["scheduled_at", "accepted_at", "task_id", "catch_up"]) || !time(admission.scheduled_at) || !time(admission.accepted_at) || !integer(admission.task_id) || admission.task_id < 1 || typeof admission.catch_up !== "boolean") fail();
  }
}

const limitations = [
  "free_form_content_withheld", "runtime_not_probed", "cleanup_planner_not_run",
  "provider_freshness_not_established", "text_fields_limited_to_512_bytes",
  "nested_lists_limited_to_16_entries", "historical_manual_intent_not_reconstructed",
  "registration_paths_are_not_observed_resource_presence",
];
type Query = { scope?: string; parent_id?: string; id?: string; limit?: number; cursor?: string };
const fail = (): never => { throw new Error("Invalid Radar agent schedule metadata; no checkpoint fallback or automatic retry"); };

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
  const scope = params.scope ?? "origin", evidence = "fresh_schedule_checkpoints_runtime_errors_unknown";
  if (!object(data, ["diagnostics_schema", "section", "scope", "available", "feedback_workspace_id", "origin_workspace_id", "evidence", "reason", "inventory"]) || data.diagnostics_schema !== 44 || data.section !== "agent_schedules" || data.scope !== scope || !text(data.feedback_workspace_id, 512) || (data.origin_workspace_id !== undefined && (scope !== "origin" || !text(data.origin_workspace_id, 512)))) fail();
  if (data.available === false) {
    if (data.evidence !== "unavailable" || data.inventory !== undefined || !["origin_not_registered", "daemon_unavailable", "snapshot_changed_restart_pagination"].includes(data.reason) || (data.reason === "origin_not_registered" && (scope !== "origin" || data.origin_workspace_id !== undefined))) fail();
    return;
  }
  const page = data.inventory;
  if (data.available !== true || data.reason !== undefined || data.evidence !== evidence || (scope === "origin" && !text(data.origin_workspace_id, 512)) || !object(page, ["diagnostics_schema", "section", "evidence", "observed_at", "revision", "snapshot", "total", "items", "next_cursor", "pagination_complete", "resource_refresh_pending", "limitations"])) fail();
  if (page.diagnostics_schema !== 44 || page.section !== "agent_schedules" || page.evidence !== evidence || !time(page.observed_at) || page.observed_at.startsWith("0000-") || !integer(page.revision) || !text(page.snapshot, 64) || !/^[a-f0-9]{64}$/.test(page.snapshot) || !integer(page.total) || !Array.isArray(page.items) || page.items.length > (params.limit ?? 20) || page.items.length > 50 || typeof page.pagination_complete !== "boolean" || typeof page.resource_refresh_pending !== "boolean" || !Array.isArray(page.limitations) || page.limitations.length !== limitations.length || new Set(page.limitations).size !== limitations.length || page.limitations.some((value: any) => !limitations.includes(value)) || Buffer.byteLength(JSON.stringify(page), "utf8") > 256 * 1024) fail();
  const offset = params.cursor ? cursorOffset(params.cursor, page.snapshot) : 0;
  const end = offset + page.items.length;
  if (offset > page.total || !integer(end) || end > page.total || page.pagination_complete !== (end === page.total) || (params.id && page.total > 1)) fail();
  if (page.pagination_complete) {
    if (page.next_cursor !== undefined) fail();
  } else if (page.items.length === 0 || cursorOffset(page.next_cursor, page.snapshot) !== end) fail();
  let previous = "";
  const names = new Set<string>();
  for (const row of page.items) {
    if (!object(row, ["id", "agent_schedule"]) || typeof row.id !== "string" || !/^agent-schedule:[a-f0-9]{64}$/.test(row.id) || row.id <= previous || (params.id && row.id !== params.id)) fail();
    previous = row.id;
    const entry = row.agent_schedule;
    if (!object(entry, ["id", "agent_id", "schedule"]) || entry.id !== row.id || typeof entry.agent_id !== "string" || !/^[a-z0-9][a-z0-9_-]{0,63}$/.test(entry.agent_id) || (params.parent_id && entry.agent_id !== params.parent_id)) fail();
    validateAgentSchedule(entry.schedule, fail);
    const key = `${entry.agent_id}:${entry.schedule.name}`;
    if (names.has(key)) fail();
    names.add(key);
  }
}

export function parseAgentSchedules(stdout: string, params: Query): Record<string, any> {
  try {
    if (Buffer.byteLength(stdout, "utf8") > 300 * 1024) fail();
    const data = JSON.parse(stdout);
    validateInventory(data, params);
    return data;
  } catch { return fail(); } // JSON parser errors must not quote private checkpoint output.
}
