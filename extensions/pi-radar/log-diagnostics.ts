import { parseDiagnosticJSON } from "./diagnostic-json.ts";

// Match the existing native redacted projection, never a raw-log fallback.
// This validates evidence and bounds, not log authenticity or resource success.
const limitations = [
  "private_installation_wide_log_not_workspace_health",
  "latest_1_MiB_of_configured_file_only_no_rotation_history",
  "native_wall_clock_seconds_timezone_and_historical_zone_unknown",
  "unparsed_or_missing_filter_evidence_is_unknown_not_absence",
  "free_form_messages_errors_values_and_raw_identities_withheld",
  "native_text_not_authenticated_or_atomic_operation_history",
  "timing_completion_is_not_success",
  "outcomes_targets_retries_and_live_locks_unknown_unless_separately_observed",
];
const warning = "Private installation-wide log metadata only. Raw messages/errors/values are withheld. Missing evidence and completed timings are not success; approval does not authorize publication.";
const events = [
  "unparsed_details_withheld", "unclassified_details_withheld", "operation_phase_completed",
  "source_collection_finished", "source_collection_skipped", "source_reconciliation_finished",
  "collection_event_persistence_reported_failure", "sbx_collection_reported_failure",
  "github_merged_review_collection_reported_failure", "github_pull_request_collection_reported_failure",
  "github_tracked_collection_reported_failure", "github_rate_limit_pause_reported",
  "workspace_gc_reported_deletion", "workspace_gc_skipped", "garbage_collection_reported_failure",
  "reset_reported_failure", "request_received", "collection_superseded", "server_listening",
  "accept_reported_failure", "invalid_request", "client_read_reported_failure",
];
const phases = [
  "cleanup_preview", "cleanup_execution", "cleanup_bundle_preflight", "cleanup_runtime",
  "cleanup_worktree", "cleanup_anchor", "cleanup_resource", "cleanup_response",
  "operation_lock_wait", "note_lock_wait", "workspace_planning", "worktrees",
  "port_reconciliation", "workspace_setup", "workspace_apply", "workspace_create",
  "worktree_removal", "branch_publication_verification", "managed_worktree_removal",
  "cleanup_protected_scan", "cleanup_member_scan", "sandbox_readiness", "sbx_ls",
  "sbx_version", "sbx_rm", "sbx_create", "sbx_exec",
];
const identityFields = ["source", "provider", "task", "task_id", "entity", "entity_id", "path", "workspace", "workspace_id", "agent", "agent_id", "operation", "operation_id", "correlation", "correlation_id"];
const identityKinds: Record<string, string> = Object.fromEntries(identityFields.map(field => [field,
  ["source", "provider"].includes(field) ? "provider" : ["operation", "operation_id", "correlation", "correlation_id"].includes(field) ? "operation" : "entity",
]));
type Query = { limit?: number; cursor?: string; since?: string; until?: string; severity?: string; provider?: string; entity?: string; operation?: string };

export function parseLogDiagnostics(output: string, query: Query): Record<string, unknown> {
  // JSON parser/exec errors can quote private stdout. Never surface their text.
  try {
    const data: unknown = parseDiagnosticJSON(output, 32 * 1024);
    validate(data, query);
    return data;
  } catch {
    throw new Error("Invalid or unavailable Radar log metadata; no raw-log fallback or automatic retry");
  }
}

function validate(data: unknown, query: Query): asserts data is Record<string, unknown> {
  function fail(): never { throw new Error(); }
  const object = (v: unknown, allowed: string[]): v is Record<string, any> => !!v && typeof v === "object" && !Array.isArray(v) && Object.keys(v).every(key => allowed.includes(key));
  const integer = (v: unknown, max = 1024 * 1024): v is number => Number.isSafeInteger(v) && (v as number) >= 0 && (v as number) <= max;
  const hash = (v: unknown): v is string => typeof v === "string" && /^[a-f0-9]{64}$/.test(v);
  const wallTime = (v: unknown): v is string => typeof v === "string" && /^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/.test(v) && Number.isFinite(Date.parse(v.replace(" ", "T") + "Z")) && new Date(v.replace(" ", "T") + "Z").toISOString().slice(0, 19).replace("T", " ") === v;
  const offset = (cursor: unknown, snapshot: string): number => {
    if (typeof cursor !== "string" || cursor.length > 512 || !/^[A-Za-z0-9_-]+$/.test(cursor)) fail();
    const decoded = Buffer.from(cursor, "base64url").toString("utf8");
    if (Buffer.from(decoded).toString("base64url") !== cursor || !decoded.startsWith(snapshot + ":")) fail();
    const position = decoded.slice(65);
    if (!/^(0|[1-9]\d*)$/.test(position) || !integer(Number(position))) fail();
    return Number(position);
  };
  if (!object(data, ["diagnostics_schema", "section", "scope", "private", "available", "evidence", "reason", "warning", "logs"]) || data.diagnostics_schema !== 44 || data.section !== "logs" || data.scope !== "installation" || data.private !== true) fail();
  if (data.available === false) {
    if (data.evidence !== "unavailable" || data.reason !== "snapshot_changed_restart_pagination" || data.logs !== undefined || data.warning !== undefined) fail();
    return;
  }
  if (data.available !== true || data.evidence !== "bounded_native_log_metadata_not_operation_history" || data.warning !== warning || data.reason !== undefined) fail();
  const page = data.logs;
  if (!object(page, ["entries", "snapshot", "next_cursor", "pagination_complete", "window_truncated", "partial_tail_withheld", "scanned_bytes", "scanned_lines", "unparsed_lines", "query_unknown_lines", "matching_in_window", "limitations"]) || Buffer.byteLength(JSON.stringify(page), "utf8") > 30 * 1024 || !hash(page.snapshot) || !Array.isArray(page.entries) || page.entries.length > (query.limit ?? 20)) fail();
  for (const key of ["pagination_complete", "window_truncated", "partial_tail_withheld"]) if (typeof page[key] !== "boolean") fail();
  for (const key of ["scanned_bytes", "scanned_lines", "unparsed_lines", "query_unknown_lines", "matching_in_window"]) if (!integer(page[key])) fail();
  if (page.scanned_lines > page.scanned_bytes || page.unparsed_lines > page.scanned_lines || page.query_unknown_lines + page.matching_in_window > page.scanned_lines || (page.window_truncated && page.scanned_bytes !== 1024 * 1024) || (page.partial_tail_withheld && page.scanned_bytes === 0) || JSON.stringify(page.limitations) !== JSON.stringify(limitations)) fail();
  if (![query.since, query.until, query.severity, query.provider, query.entity, query.operation].some(Boolean) && page.query_unknown_lines !== 0) fail();
  const start = query.cursor === undefined ? 0 : offset(query.cursor, page.snapshot);
  const end = start + page.entries.length;
  if (start > page.matching_in_window || end > page.matching_in_window || page.pagination_complete !== (end === page.matching_in_window)) fail();
  if (page.pagination_complete ? page.next_cursor !== undefined : page.entries.length === 0 || offset(page.next_cursor, page.snapshot) !== end) fail();
  const ids = new Set<string>();
  for (const entry of page.entries) {
    if (!object(entry, ["id", "time", "severity", "event", "phase", "duration_ms", "identities", "outcome", "details_available"]) || !hash(entry.id) || ids.has(entry.id) || !events.includes(entry.event) || entry.outcome !== "unknown_not_recorded" || typeof entry.details_available !== "boolean" || !Array.isArray(entry.identities) || entry.identities.length > identityFields.length) fail();
    ids.add(entry.id);
    if (entry.time !== undefined && !wallTime(entry.time)) fail();
    if (entry.severity !== undefined && (!["debug", "info", "warn", "error"].includes(entry.severity) || entry.time === undefined)) fail();
    if (entry.event === "unparsed_details_withheld" && entry.severity !== undefined) fail();
    if (entry.event !== "unparsed_details_withheld" && (entry.time === undefined || entry.severity === undefined || !entry.details_available)) fail();
    if (!entry.details_available && (entry.time !== undefined || entry.severity !== undefined)) fail();
    if (entry.phase !== undefined && (entry.event !== "operation_phase_completed" || !phases.includes(entry.phase))) fail();
    if (entry.duration_ms !== undefined && (!["operation_phase_completed", "source_collection_finished", "source_collection_skipped", "source_reconciliation_finished"].includes(entry.event) || typeof entry.duration_ms !== "number" || !Number.isFinite(entry.duration_ms) || entry.duration_ms < 0 || entry.duration_ms > Number(2n ** 63n - 1n) / 1e6)) fail();
    let previous = -1;
    for (const identity of entry.identities) {
      if (!object(identity, ["field", "id"]) || !hash(identity.id)) fail();
      const index = identityFields.indexOf(identity.field);
      if (index <= previous) fail();
      previous = index;
    }
    if (["unparsed_details_withheld", "unclassified_details_withheld"].includes(entry.event) && (entry.identities.length !== 0 || entry.phase !== undefined || entry.duration_ms !== undefined)) fail();
    if ((query.since !== undefined && (entry.time === undefined || entry.time < query.since)) || (query.until !== undefined && (entry.time === undefined || entry.time > query.until)) || (query.severity !== undefined && entry.severity !== query.severity)) fail();
    for (const kind of ["provider", "entity", "operation"] as const) {
      if (query[kind] !== undefined && !entry.identities.some((identity: Record<string, string>) => identityKinds[identity.field] === kind && identity.id === query[kind])) fail();
    }
  }
}
