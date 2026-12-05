import assert from "node:assert/strict";
import { test } from "node:test";
import { parseBindingDiagnostics } from "../../extensions/pi-radar/binding-diagnostics.ts";
import { bindingCursor, bindingFixture, bindingParent } from "./fixtures/bindings.ts";
const parse = (data: any, query: any = {}) => parseBindingDiagnostics(JSON.stringify(data), query);
const row = (digit: string) => {
  const result = bindingFixture().inventory.items[0];
  result.id = result.binding.id = "binding:" + digit.repeat(64);
  return result;
};
for (const scope of ["origin", "feedback", "installation"]) {
 test(`binding inventory preserves exact native declarations and ${scope} selection`, () => {
  const data = bindingFixture(scope), id = data.inventory.items[0].id;
  assert.deepEqual(parse(data, { scope, parent_id: bindingParent, id, limit: 3, cursor: bindingCursor(0) }), data);
  const binding = data.inventory.items[0].binding;
  delete binding.record_id; delete binding.task_id; delete binding.key;
  binding.source = binding.kind = binding.target_id = ""; binding.work_item = false; binding.occurrences = 1;
  data.inventory.resource_refresh_pending = true;
  assert.deepEqual(parse(data, { scope }), data); // Native zero-valued declarations are not fabricated evidence.
 });
 for (const reason of ["daemon_unavailable", "snapshot_changed_restart_pagination"]) test(`binding inventory preserves unavailable ${scope}/${reason}`, () => {
  const data = bindingFixture(scope); data.available = false; data.evidence = "unavailable"; data.reason = reason; delete data.inventory;
  assert.deepEqual(parse(data, { scope }), data);
 });
}
test("binding inventory preserves missing origin without cache fallback", () => {
 const data = bindingFixture(); data.available = false; data.evidence = "unavailable"; data.reason = "origin_not_registered";
 delete data.origin_workspace_id; delete data.inventory; assert.deepEqual(parse(data), data);
});
test("binding pages preserve sorted semantic identities, duplicate occurrence counts and snapshot progress", () => {
 const data = bindingFixture(); data.inventory.items = [row("1"), row("2")]; data.inventory.total = 3;
 data.inventory.pagination_complete = false; data.inventory.next_cursor = bindingCursor(2);
 assert.deepEqual(parse(data, { limit: 2 }), data);
 const second = structuredClone(data); second.inventory.items = [row("3")]; second.inventory.pagination_complete = true;
 delete second.inventory.next_cursor;
 assert.deepEqual(parse(second, { limit: 2, cursor: data.inventory.next_cursor }), second);
 const empty = bindingFixture(); empty.inventory.items = []; empty.inventory.total = 0;
 assert.deepEqual(parse(empty), empty);
});
test("binding text accepts the native UTF-8 clipping expansion rather than truncating identities", () => {
 const data = bindingFixture(), binding = data.inventory.items[0].binding;
 for (const key of ["source", "kind", "target_id", "key", "record_id"]) binding[key] = "\uFFFD".repeat(512) + "…";
 assert.deepEqual(parse(data), data);
});
const invalid: Record<string, (data: any) => void> = {
 "private envelope": d => { d.private_payload = "sentinel"; },
 "private page": d => { d.inventory.private_payload = "sentinel"; },
 "private row": d => { d.inventory.items[0].private_payload = "sentinel"; },
 "private binding": d => { d.inventory.items[0].binding.private_payload = "sentinel"; },
 "schema": d => { d.diagnostics_schema = 43; },
 "section": d => { d.section = "source_refs"; },
 "scope": d => { d.scope = "feedback"; },
 "missing feedback": d => { delete d.feedback_workspace_id; },
 "empty feedback": d => { d.feedback_workspace_id = ""; },
 "long feedback": d => { d.feedback_workspace_id = "x".repeat(513); },
 "missing origin": d => { delete d.origin_workspace_id; },
 "available type": d => { d.available = "true"; },
 "available reason": d => { d.reason = "daemon_unavailable"; },
 "evidence": d => { d.evidence = "fresh_live_access"; },
 "page schema": d => { d.inventory.diagnostics_schema = 43; },
 "page section": d => { d.inventory.section = "source_refs"; },
 "page evidence": d => { d.inventory.evidence = "fresh_live_access"; },
 "invalid date": d => { d.inventory.observed_at = "2026-02-31T12:00:00Z"; },
 "year zero": d => { d.inventory.observed_at = "0000-01-01T00:00:00Z"; },
 "timezone": d => { d.inventory.observed_at = "2026-11-18T09:00:00+00:00"; },
 "revision": d => { d.inventory.revision = -1; },
 "unsafe revision": d => { d.inventory.revision = Number.MAX_SAFE_INTEGER + 1; },
 "snapshot": d => { d.inventory.snapshot = "A".repeat(64); },
 "missing pending": d => { delete d.inventory.resource_refresh_pending; },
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
 "nested identity": d => { d.inventory.items[0].binding.id = row("2").id; },
 "source identity": d => { d.inventory.items[0].binding.source_ref_id = "raw-provider-identity"; },
 "null binding": d => { d.inventory.items[0].binding = null; },
 "missing source": d => { delete d.inventory.items[0].binding.source; },
 "kind type": d => { d.inventory.items[0].binding.kind = {}; },
 "target type": d => { d.inventory.items[0].binding.target_id = []; },
 "work item type": d => { d.inventory.items[0].binding.work_item = "true"; },
 "zero occurrences": d => { d.inventory.items[0].binding.occurrences = 0; },
 "fractional occurrences": d => { d.inventory.items[0].binding.occurrences = 1.5; },
 "unsafe occurrences": d => { d.inventory.items[0].binding.occurrences = Number.MAX_SAFE_INTEGER + 1; },
 "zero task": d => { d.inventory.items[0].binding.task_id = 0; },
 "unsafe task": d => { d.inventory.items[0].binding.task_id = Number.MAX_SAFE_INTEGER + 1; },
 "empty optional record": d => { d.inventory.items[0].binding.record_id = ""; },
 "empty optional key": d => { d.inventory.items[0].binding.key = ""; },
 "long text": d => { d.inventory.items[0].binding.target_id = "x".repeat(1540); },
 "incomplete without cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; },
 "nonadvancing cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = bindingCursor(0); },
 "wrong cursor snapshot": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = bindingCursor(1, "b".repeat(64)); },
 "padded cursor": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = bindingCursor(1) + "="; },
 "noncanonical offset": d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = Buffer.from(`${d.inventory.snapshot}:01`).toString("base64url"); },
 "complete cursor": d => { d.inventory.next_cursor = bindingCursor(1); },
 "private unavailable": d => { d.available = false; d.evidence = "unavailable"; d.reason = "daemon_unavailable"; delete d.inventory; d.private_payload = "sentinel"; },
 "unavailable page": d => { d.available = false; d.evidence = "unavailable"; d.reason = "daemon_unavailable"; },
};
for (const [name, mutate] of Object.entries(invalid)) test(`binding metadata rejects ${name} without quoting raw input`, () => {
 const data = bindingFixture(); mutate(data);
 assert.throws(() => parse(data), error => error instanceof Error && !error.message.includes("sentinel") && /binding metadata.*fallback.*retry/.test(error.message));
});
for (const query of [
 { parent_id: "ref:" + "d".repeat(64) }, { id: row("2").id }, { limit: 0 }, { limit: 51 }, { scope: "private" },
 { cursor: bindingCursor(0, "b".repeat(64)) }, { cursor: bindingCursor(2) },
]) test(`binding metadata binds the exact query ${JSON.stringify(query)}`, () => assert.throws(() => parse(bindingFixture(), query)));
for (const raw of ["null", "[]", '{"private":"sentinel",', "sentinel".repeat(50000)]) test(`binding parsing sanitizes malformed or oversized output (${raw.length} bytes)`, () => {
 assert.throws(() => parseBindingDiagnostics(raw, {}), error => error instanceof Error && !error.message.includes("sentinel") && /binding metadata.*fallback.*retry/.test(error.message));
});
