import assert from "node:assert/strict";
import { test } from "node:test";
import { parseWorkspaceResources } from "../../extensions/pi-radar/workspace-resource-diagnostics.ts";
import { resourceCursor, resourceFixture } from "./fixtures/workspace-resources.ts";
const parse = (data: any, query: any = {}) => parseWorkspaceResources(JSON.stringify(data), query);
function resource(kind = "mount", scope = "origin"): any {
 const data = resourceFixture(scope), view = data.inventory.items[0].workspace_resource;
 delete view.mount; view.kind = kind;
 if (kind === "member") view.member = { path: "/registered/member", repository: "/registered/source" };
 if (kind === "mount") view.mount = { path: "/registered/mount", read_only: true };
 if (kind === "port") view.port = { host_port: 8080, sandbox_port: 9090 };
 if (kind === "agent_owner") view.agent_id = "stopped-owner";
 if (kind === "task_owner") {
  view.record_id = "record"; view.evidence = "cached_task_ownership_including_history";
  view.task = { task_id: 7, state: "done", done_at: "2026-01-01T00:00:00Z", expiry_at: "2026-01-08T00:00:00Z", activity: "idle", review: false,
   gc_retention: { decision: "retention_gate_passed", ready_at: "2026-01-01T00:00:10Z", evidence: "production_gc_retention_gate_only" } };
 }
 return data;
}
for (const scope of ["origin", "feedback", "installation"]) {
 for (const kind of ["member", "mount", "port", "task_owner", "agent_owner"]) test(`resources preserve ${scope}/${kind} registration or cached ownership`, () => {
  const data = resource(kind, scope), id = data.inventory.items[0].id;
  assert.deepEqual(parse(data, { scope, parent_id: "workspace", id, limit: 3, cursor: resourceCursor(0) }), data);
 });
 for (const reason of ["daemon_unavailable", "snapshot_changed_restart_pagination"]) test(`resources preserve unavailable ${scope}/${reason}`, () => {
  const data = resourceFixture(scope); data.available = false; data.evidence = "unavailable"; data.reason = reason; delete data.inventory;
  assert.deepEqual(parse(data, { scope }), data);
 });
 test(`resources preserve unknown agent ownership ${scope} without inventing agent rows`, () => {
  const data = resourceFixture(scope); data.evidence = data.inventory.evidence = "fresh_registration_with_cached_task_ownership_agent_ownership_unavailable";
  assert.deepEqual(parse(data, { scope }), data);
 });
}
test("resources preserve missing origin and empty scoped inventories", () => {
 const data = resourceFixture(); data.available = false; data.evidence = "unavailable"; data.reason = "origin_not_registered"; delete data.origin_workspace_id; delete data.inventory;
 assert.deepEqual(parse(data), data);
 const empty = resourceFixture(); empty.inventory.items = []; empty.inventory.total = 0; assert.deepEqual(parse(empty), empty);
});
test("resources preserve sorted snapshot-bound pagination", () => {
 const first = resourceFixture(), second = resourceFixture();
 first.inventory.total = second.inventory.total = 2; first.inventory.pagination_complete = false; first.inventory.next_cursor = resourceCursor(1);
 second.inventory.items[0].id = second.inventory.items[0].workspace_resource.id = "workspace-resource:" + "d".repeat(64);
 assert.deepEqual(parse(first, { limit: 1 }), first); assert.deepEqual(parse(second, { limit: 1, cursor: first.inventory.next_cursor }), second);
});
for (const decision of ["task_not_done", "completion_time_missing_or_invalid", "retention_pending", "retention_gate_passed", "agent_work_or_review_pending"]) test(`resources preserve production retention ${decision}, not execution eligibility`, () => {
 const data = resource("task_owner"), task = data.inventory.items[0].workspace_resource.task, gate = task.gc_retention;
 gate.decision = decision;
 if (["task_not_done", "completion_time_missing_or_invalid"].includes(decision)) delete gate.ready_at;
 if (decision === "task_not_done") { task.state = "active"; delete task.done_at; delete task.expiry_at; }
 if (decision === "completion_time_missing_or_invalid") { task.done_at = "native invalid recorded timestamp"; delete task.expiry_at; }
 assert.deepEqual(parse(data), data);
});
test("resources preserve native clipping, zero fields and configured invalid ports without runtime claims", () => {
 const data = resource("member"), view = data.inventory.items[0].workspace_resource, clipped = "\uFFFD".repeat(512) + "…";
 view.member.path = view.member.repository = clipped; view.workspace_id = clipped;
 assert.deepEqual(parse(data), data);
 for (const parent of ["x".repeat(512), "é".repeat(512), "a".repeat(511) + "é"]) {
  const bytes = Buffer.from(parent); view.workspace_id = bytes.length > 512 ? bytes.subarray(0, 512).toString("utf8") + "…" : parent;
  assert.deepEqual(parse(data, { parent_id: parent }), data);
 }
 const port = resource("port"); port.inventory.items[0].workspace_resource.port = { host_port: -1, sandbox_port: 0 }; assert.deepEqual(parse(port), port);
 const task = resource("task_owner"); task.inventory.items[0].workspace_resource.task.task_id = 0; assert.deepEqual(parse(task), task);
});
const invalid: Record<string, (data: any) => void> = {
 "private envelope": d => { d.private_payload = "sentinel"; },
 "private page": d => { d.inventory.private_payload = "sentinel"; },
 "private row": d => { d.inventory.items[0].private_payload = "sentinel"; },
 "private resource": d => { d.inventory.items[0].workspace_resource.command = "sentinel"; },
 "private mount": d => { d.inventory.items[0].workspace_resource.mount.command = "sentinel"; },
 "schema": d => { d.diagnostics_schema = 43; }, "section": d => { d.section = "bindings"; }, "scope": d => { d.scope = "feedback"; },
 "missing feedback": d => { delete d.feedback_workspace_id; }, "missing origin": d => { delete d.origin_workspace_id; },
 "empty feedback": d => { d.feedback_workspace_id = ""; }, "long feedback": d => { d.feedback_workspace_id = "x".repeat(513); },
 "available type": d => { d.available = "true"; }, "available reason": d => { d.reason = "daemon_unavailable"; },
 "evidence": d => { d.evidence = "verified_runtime_ownership"; }, "page schema": d => { d.inventory.diagnostics_schema = 43; },
 "page section": d => { d.inventory.section = "workspaces"; }, "page evidence": d => { d.inventory.evidence = "cached_daemon_state"; },
 "invalid capture date": d => { d.inventory.observed_at = "2026-02-31T12:00:00Z"; }, "year zero": d => { d.inventory.observed_at = "0000-01-01T00:00:00Z"; },
 "snapshot": d => { d.inventory.snapshot = "A".repeat(64); }, "pending type": d => { d.inventory.resource_refresh_pending = 1; },
 "private limitation": d => { d.inventory.limitations[0] = "sentinel"; }, "duplicate limitation": d => { d.inventory.limitations[0] = d.inventory.limitations[1]; },
 "total": d => { d.inventory.total = 0; }, "missing row": d => { d.inventory.items = []; },
 "duplicate row": d => { d.inventory.items.push(structuredClone(d.inventory.items[0])); d.inventory.total = 2; },
 "unsorted rows": d => { const first = structuredClone(d.inventory.items[0]); first.id = first.workspace_resource.id = "workspace-resource:" + "d".repeat(64); d.inventory.items.unshift(first); d.inventory.total = 2; },
 "null row": d => { d.inventory.items[0] = null; }, "row identity": d => { d.inventory.items[0].id = "private-name"; },
 "nested identity": d => { d.inventory.items[0].workspace_resource.id = "workspace-resource:" + "d".repeat(64); },
 "null resource": d => { d.inventory.items[0].workspace_resource = null; }, "kind": d => { d.inventory.items[0].workspace_resource.kind = "sentinel"; },
 "coercible kind": d => { d.inventory.items[0].workspace_resource.kind = ["mount"]; },
 "empty workspace": d => { d.inventory.items[0].workspace_resource.workspace_id = ""; },
 "row evidence": d => { d.inventory.items[0].workspace_resource.evidence = "verified_resource_absence"; },
 "missing mount": d => { delete d.inventory.items[0].workspace_resource.mount; }, "missing path": d => { delete d.inventory.items[0].workspace_resource.mount.path; },
 "read-only type": d => { d.inventory.items[0].workspace_resource.mount.read_only = "true"; },
 "incomplete without cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; },
 "nonadvancing cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = resourceCursor(0); },
 "wrong cursor snapshot": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = resourceCursor(1, "b".repeat(64)); },
 "noncanonical offset": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = Buffer.from(`${d.inventory.snapshot}:01`).toString("base64url"); },
 "padded cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = resourceCursor(1) + "="; },
 "complete cursor": d => { d.inventory.next_cursor = resourceCursor(1); },
 "private unavailable": d => { d.available = false; d.evidence = "unavailable"; d.reason = "daemon_unavailable"; delete d.inventory; d.private_payload = "sentinel"; },
 "unavailable page": d => { d.available = false; d.evidence = "unavailable"; d.reason = "daemon_unavailable"; },
};
for (const field of ["revision", "total"]) for (const value of [-1, 1.5, Number.MAX_SAFE_INTEGER + 1]) invalid[`${field}/${value}`] = d => { d.inventory[field] = value; };
for (const value of [0, -1, 1.5, Number.MAX_SAFE_INTEGER + 1]) invalid[`occurrences/${value}`] = d => { d.inventory.items[0].workspace_resource.occurrences = value; };
for (const field of ["member", "port", "task", "record_id", "agent_id"]) invalid[`wrong-kind sibling ${field}`] = d => { d.inventory.items[0].workspace_resource[field] = { private: "sentinel" }; };
for (const [name, mutate] of Object.entries(invalid)) test(`resources reject ${name} without quoting private input`, () => {
 const data = resourceFixture(); mutate(data); assert.throws(() => parse(data), e => e instanceof Error && !e.message.includes("sentinel") && /workspace resource metadata.*fallback.*retry/.test(e.message));
});
for (const kind of ["member", "port", "task_owner", "agent_owner"]) {
 for (const mode of ["private", "missing", "invalid"]) test(`resources reject nested ${kind}/${mode}`, () => {
  const data = resource(kind), view = data.inventory.items[0].workspace_resource;
  if (kind === "agent_owner") { if (mode === "private") view.command = "sentinel"; else if (mode === "missing") delete view.agent_id; else view.agent_id = []; }
  else {
   const nested = view[kind === "task_owner" ? "task" : kind];
   if (mode === "private") nested.private_payload = "sentinel";
   else if (mode === "missing") delete nested[kind === "task_owner" ? "gc_retention" : kind === "port" ? "host_port" : "repository"];
   else nested[kind === "task_owner" ? "activity" : kind === "port" ? "host_port" : "repository"] = kind === "member" ? [] : "sentinel";
  }
  assert.throws(() => parse(data));
 });
}
for (const mode of ["private", "decision", "evidence", "ready-missing", "ready-unexpected", "state", "review", "task-id", "ready-format", "expiry-format"]) test(`resources reject invalid retention ${mode}`, () => {
 const data = resource("task_owner"), task = data.inventory.items[0].workspace_resource.task, gate = task.gc_retention;
 if (mode === "private") gate.private_payload = "sentinel";
 if (mode === "decision") gate.decision = "cleanup_authorized";
 if (mode === "evidence") gate.evidence = "fresh_execution_eligibility";
 if (mode === "ready-missing") delete gate.ready_at;
 if (mode === "ready-unexpected") gate.decision = "completion_time_missing_or_invalid";
 if (mode === "state") task.state = "active";
 if (mode === "review") task.review = 1;
 if (mode === "task-id") task.task_id = -1;
 if (mode === "ready-format") gate.ready_at = "sentinel";
 if (mode === "expiry-format") task.expiry_at = "2026-02-31T12:00:00Z";
 assert.throws(() => parse(data));
});
test("resources reject agent rows when ownership scan is unavailable, not report zero owners", () => {
 const data = resource("agent_owner"); data.evidence = data.inventory.evidence = "fresh_registration_with_cached_task_ownership_agent_ownership_unavailable"; assert.throws(() => parse(data));
});
for (const query of [{ parent_id: "other" }, { id: "workspace-resource:" + "d".repeat(64) }, { limit: 0 }, { limit: 51 }, { scope: "private" }, { cursor: resourceCursor(0, "b".repeat(64)) }, { cursor: resourceCursor(2) }]) test(`resources bind exact query ${JSON.stringify(query)}`, () => assert.throws(() => parse(resourceFixture(), query)));
for (const raw of ["null", "[]", '{"private":"sentinel",', "sentinel".repeat(50000)]) test(`resources sanitize malformed/oversized output (${raw.length} bytes)`, () => assert.throws(() => parseWorkspaceResources(raw, {}), e => e instanceof Error && !e.message.includes("sentinel") && /fallback.*retry/.test(e.message)));
