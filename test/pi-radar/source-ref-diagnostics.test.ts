import assert from "node:assert/strict";
import { test } from "node:test";
import { parseSourceRefDiagnostics } from "../../extensions/pi-radar/binding-diagnostics.ts";
import { bindingCursor, sourceRefFixture } from "./fixtures/bindings.ts";
const parse = (data: any, query: any = {}) => parseSourceRefDiagnostics(JSON.stringify(data), query);
const row = (digit: string) => {
 const result = sourceRefFixture().inventory.items[0]; result.id = result.source_ref.id = "ref:" + digit.repeat(64); return result;
};
for (const scope of ["origin", "feedback", "installation"]) {
 test(`source references preserve exact ${scope} parent and row selection`, () => {
  const data = sourceRefFixture(scope), id = data.inventory.items[0].id;
  for (const parent_id of ["record", "7"]) assert.deepEqual(parse(data, { scope, parent_id, id, limit: 3, cursor: bindingCursor(0) }), data);
  const ref = data.inventory.items[0].source_ref;
  for (const key of ["record_id", "task_id", "observed_at", "path", "workspace_id", "agent_id", "signal"]) delete ref[key];
  ref.provider_id = ref.source = ref.kind = ref.role = ref.lifecycle = ref.authority = "";
  ref.lifecycle_input = ref.active = false; ref.binding_count = ref.cleanup_problem_count = 0;
  data.inventory.resource_refresh_pending = true;
  assert.deepEqual(parse(data, { scope }), data); // Unowned/zero-valued cached observations remain unknown, not invented ownership.
 });
 for (const reason of ["daemon_unavailable", "snapshot_changed_restart_pagination"]) test(`source references preserve unavailable ${scope}/${reason}`, () => {
  const data = sourceRefFixture(scope); data.available = false; data.evidence = "unavailable"; data.reason = reason; delete data.inventory;
  assert.deepEqual(parse(data, { scope }), data);
 });
}
test("source references preserve absent origin without fallback", () => {
 const data = sourceRefFixture(); data.available = false; data.evidence = "unavailable"; data.reason = "origin_not_registered";
 delete data.origin_workspace_id; delete data.inventory; assert.deepEqual(parse(data), data);
});
test("source references preserve complete sorted multi-page coverage", () => {
 const data = sourceRefFixture(); data.inventory.items = [row("1"), row("2")]; data.inventory.total = 3;
 data.inventory.pagination_complete = false; data.inventory.next_cursor = bindingCursor(2);
 assert.deepEqual(parse(data, { limit: 2 }), data);
 const second = structuredClone(data); second.inventory.items = [row("3")]; second.inventory.pagination_complete = true; delete second.inventory.next_cursor;
 assert.deepEqual(parse(second, { limit: 2, cursor: data.inventory.next_cursor }), second);
 data.inventory.items = []; data.inventory.total = 0; data.inventory.pagination_complete = true; delete data.inventory.next_cursor;
 assert.deepEqual(parse(data), data);
});
test("source references preserve native clipped identities, timestamps and inactive lifecycle metadata", () => {
 const data = sourceRefFixture(), ref = data.inventory.items[0].source_ref;
 for (const key of ["provider_id", "source", "kind", "record_id", "observed_at", "path", "workspace_id", "agent_id", "signal"]) ref[key] = "\uFFFD".repeat(512) + "…";
 ref.active = false; ref.binding_problem = true; ref.cleanup_problem_count = 5; ref.activity = "waiting";
 assert.deepEqual(parse(data), data); // Native observation timestamps are clipped cached text, not freshness attestations.
 for (const parent of ["x".repeat(512), "é".repeat(512), "a".repeat(511) + "é"]) {
  const bytes = Buffer.from(parent); ref.record_id = bytes.length > 512 ? bytes.subarray(0, 512).toString("utf8") + "…" : parent;
  assert.deepEqual(parse(data, { parent_id: parent }), data);
 }
});
for (const [field, values] of Object.entries({ role: ["", "authoritative", "informational"], lifecycle: ["", "work_item", "workspace", "resource"], authority: ["", "primary", "contributing", "none"], activity: ["idle", "busy", "waiting"] })) {
 for (const value of values) test(`source references preserve native ${field}/${value || "zero"}`, () => {
  const data = sourceRefFixture(); data.inventory.items[0].source_ref[field] = value; assert.deepEqual(parse(data), data);
 });
}
const invalid: Record<string, (data: any) => void> = {
 "private envelope": d => { d.private_payload = "sentinel"; },
 "private page": d => { d.inventory.private_payload = "sentinel"; },
 "private row": d => { d.inventory.items[0].private_payload = "sentinel"; },
 "private reference": d => { d.inventory.items[0].source_ref.metadata = { token: "sentinel" }; },
 "schema": d => { d.diagnostics_schema = 43; },
 "section": d => { d.section = "bindings"; },
 "scope": d => { d.scope = "feedback"; },
 "missing feedback": d => { delete d.feedback_workspace_id; },
 "missing origin": d => { delete d.origin_workspace_id; },
 "empty feedback": d => { d.feedback_workspace_id = ""; },
 "long feedback": d => { d.feedback_workspace_id = "x".repeat(513); },
 "available type": d => { d.available = "true"; },
 "available reason": d => { d.reason = "daemon_unavailable"; },
 "evidence": d => { d.evidence = "live_provider_access"; },
 "page schema": d => { d.inventory.diagnostics_schema = 43; },
 "page section": d => { d.inventory.section = "bindings"; },
 "page evidence": d => { d.inventory.evidence = "live_provider_access"; },
 "invalid capture date": d => { d.inventory.observed_at = "2026-02-31T12:00:00Z"; },
 "year zero": d => { d.inventory.observed_at = "0000-01-01T00:00:00Z"; },
 "unsafe revision": d => { d.inventory.revision = Number.MAX_SAFE_INTEGER + 1; },
 "negative revision": d => { d.inventory.revision = -1; },
 "snapshot": d => { d.inventory.snapshot = "A".repeat(64); },
 "pending type": d => { d.inventory.resource_refresh_pending = 1; },
 "private limitation": d => { d.inventory.limitations[0] = "sentinel"; },
 "duplicate limitation": d => { d.inventory.limitations[0] = d.inventory.limitations[1]; },
 "total": d => { d.inventory.total = 0; },
 "fractional total": d => { d.inventory.total = 1.5; },
 "missing row": d => { d.inventory.items = []; },
 "excess rows": d => { d.inventory.items = Array.from({ length: 21 }, () => row("1")); d.inventory.total = 21; },
 "unsorted rows": d => { d.inventory.items = [row("2"), row("1")]; d.inventory.total = 2; },
 "duplicate row": d => { d.inventory.items.push(structuredClone(d.inventory.items[0])); d.inventory.total = 2; },
 "null row": d => { d.inventory.items[0] = null; },
 "row identity": d => { d.inventory.items[0].id = "raw-provider-identity"; },
 "nested identity": d => { d.inventory.items[0].source_ref.id = row("2").id; },
 "null ref": d => { d.inventory.items[0].source_ref = null; },
 "missing provider": d => { delete d.inventory.items[0].source_ref.provider_id; },
 "long provider": d => { d.inventory.items[0].source_ref.provider_id = "x".repeat(1540); },
 "source type": d => { d.inventory.items[0].source_ref.source = []; },
 "kind type": d => { d.inventory.items[0].source_ref.kind = {}; },
 "empty optional record": d => { d.inventory.items[0].source_ref.record_id = ""; },
 "zero task": d => { d.inventory.items[0].source_ref.task_id = 0; },
 "fractional task": d => { d.inventory.items[0].source_ref.task_id = 1.5; },
 "unsafe task": d => { d.inventory.items[0].source_ref.task_id = Number.MAX_SAFE_INTEGER + 1; },
 "incomplete without cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; },
 "nonadvancing cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = bindingCursor(0); },
 "wrong cursor snapshot": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = bindingCursor(1, "b".repeat(64)); },
 "padded cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = bindingCursor(1) + "="; },
 "noncanonical offset": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = Buffer.from(`${d.inventory.snapshot}:01`).toString("base64url"); },
 "complete cursor": d => { d.inventory.next_cursor = bindingCursor(1); },
 "private unavailable": d => { d.available = false; d.evidence = "unavailable"; d.reason = "daemon_unavailable"; delete d.inventory; d.private_payload = "sentinel"; },
 "unavailable page": d => { d.available = false; d.evidence = "unavailable"; d.reason = "daemon_unavailable"; },
};
for (const field of ["role", "lifecycle", "authority", "activity"]) invalid[`unknown ${field}`] = d => { d.inventory.items[0].source_ref[field] = "sentinel"; };
for (const field of ["lifecycle_input", "active", "authored", "review", "muted", "binding_problem"]) invalid[`nonboolean ${field}`] = d => { d.inventory.items[0].source_ref[field] = "true"; };
for (const field of ["binding_count", "cleanup_problem_count"]) for (const value of [-1, 1.5, Number.MAX_SAFE_INTEGER + 1]) invalid[`invalid ${field}/${value}`] = d => { d.inventory.items[0].source_ref[field] = value; };
for (const field of ["record_id", "observed_at", "path", "workspace_id", "agent_id", "signal"]) invalid[`empty optional ${field}`] = d => { d.inventory.items[0].source_ref[field] = ""; };
for (const [name, mutate] of Object.entries(invalid)) test(`source-reference metadata rejects ${name} without quoting raw input`, () => {
 const data = sourceRefFixture(); mutate(data);
 assert.throws(() => parse(data), error => error instanceof Error && !error.message.includes("sentinel") && /source-reference metadata.*fallback.*retry/.test(error.message));
});
for (const query of [{ parent_id: "other" }, { parent_id: "8" }, { id: row("2").id }, { limit: 0 }, { limit: 51 }, { scope: "private" }, { cursor: bindingCursor(0, "b".repeat(64)) }, { cursor: bindingCursor(2) }]) test(`source references bind exact query ${JSON.stringify(query)}`, () => assert.throws(() => parse(sourceRefFixture(), query)));
for (const raw of ["null", "[]", '{"private":"sentinel",', "sentinel".repeat(50000)]) test(`source-reference parsing sanitizes malformed or oversized output (${raw.length} bytes)`, () => {
 assert.throws(() => parseSourceRefDiagnostics(raw, {}), error => error instanceof Error && !error.message.includes("sentinel") && /source-reference metadata.*fallback.*retry/.test(error.message));
});
test("source references reject invented ref aliases instead of accepting compatibility shims", () => {
 const data = sourceRefFixture(), row = data.inventory.items[0]; row.ref = row.source_ref; delete row.source_ref;
 assert.throws(() => parse(data));
});
