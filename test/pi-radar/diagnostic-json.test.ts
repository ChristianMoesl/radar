import assert from "node:assert/strict";
import { test } from "node:test";
import { parseDiagnosticJSON } from "../../extensions/pi-radar/diagnostic-json.ts";
import { parseRecreationResponse } from "../../extensions/pi-radar/recreation-preview.ts";

for (const value of [
  null, true, false, 0, -1.25e10, "quoted \" {},[]:\\ text",
  { first: { id: 1 }, second: { id: 2 } },
  [{ id: 1 }, { id: 2 }], { values: [null, true, {}, []] },
]) test(`diagnostic JSON guard preserves unambiguous JSON: ${JSON.stringify(value)}`, () => {
  const raw = ` \r\n\t${JSON.stringify(value)} \n`;
  assert.deepEqual(parseDiagnosticJSON(raw, 1024), value);
  assert.deepEqual(parseRecreationResponse(raw), value);
});

test("diagnostic JSON guard compares decoded names, not their spelling", () => {
  assert.deepEqual(parseDiagnosticJSON('{"\\u0069d":1}', 1024), { id: 1 });
  assert.deepEqual(parseDiagnosticJSON('{"a":{},"b":{"a":2}}', 1024), { a: {}, b: { a: 2 } });
});

for (const raw of [
  '{"id":1,"id":1}', '{"id":1,"id":2}', '{"id":1,"\\u0069d":2}',
  '{"value":[{"id":1,"id":2}]}', '{"value":{"id":1,"id":2}}',
  '{"ID":1}', '{"\\u0049d":1}', '{"id":1,"ID":2}',
  '{"private":"synthetic-private-json-sentinel",', '{"id":01}', '{"id":NaN}',
  '{"id":true,}', '[1,]', '[truefalse]', '{"id" 1}', '{} {}',
  '{"id":"unterminated}', '{"id":"\\x20"}', 'undefined', '',
]) test(`diagnostic JSON guard refuses malformed or ambiguous frame: ${raw}`, () => {
  for (const parse of [(s: string) => parseDiagnosticJSON(s, 1024), parseRecreationResponse]) {
    assert.throws(() => parse(raw), error => {
      assert.ok(error instanceof Error);
      assert.ok(!String(error.stack).includes("synthetic-private-json-sentinel"));
      assert.equal(error.cause, undefined);
      return true;
    });
  }
});

test("diagnostic JSON guard retains the original bounded nesting policy", () => {
  const raw = "[".repeat(16) + "null" + "]".repeat(16);
  assert.deepEqual(parseDiagnosticJSON(raw, 1024), JSON.parse(raw));
  assert.deepEqual(parseRecreationResponse(raw), JSON.parse(raw));
  assert.throws(() => parseDiagnosticJSON(`[${raw}]`, 1024));
  assert.throws(() => parseRecreationResponse(`[${raw}]`));
});

test("diagnostic JSON guard measures the complete original UTF-8 frame", () => {
  const raw = JSON.stringify({ text: "é" });
  const bytes = Buffer.byteLength(raw, "utf8");
  assert.deepEqual(parseDiagnosticJSON(raw, bytes), { text: "é" });
  assert.throws(() => parseDiagnosticJSON(raw, bytes - 1));
  assert.throws(() => parseDiagnosticJSON(`${raw} `, bytes));
});

test("recreation wrapper keeps its existing bound and sanitized failure", () => {
  const raw = '{}' + ' '.repeat(36 * 1024 - 2);
  assert.deepEqual(parseRecreationResponse(raw), {});
  assert.throws(() => parseRecreationResponse(`${raw} `), {
    message: "Invalid or unavailable native recreation response; the outcome may be unknown. Do not replay, automatically retry or silently replan.",
  });
});
