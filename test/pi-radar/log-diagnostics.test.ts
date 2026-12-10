import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { registerFeedbackSession } from "../../extensions/pi-radar/feedback.ts";
import { logCursor, logFixture, populatedLogFixture } from "./fixtures/logs.ts";

function harness(response: unknown) {
  const tools = new Map<string, any>([["mcp__linear__save_issue", { name: "mcp__linear__save_issue", exposure: "codemode" }]]);
  const calls: string[][] = [];
  const confirmations: string[] = [];
  const ctx: any = { cwd: "/work/feedback", hasUI: true, ui: {
    setStatus() {}, confirm: async (title: string, body: string) => { confirmations.push(`${title}\n${body}`); return true; },
  } };
  const pi = {
    getAllTools: () => [...tools.values()], getActiveTools: () => [...tools.keys()],
    setActiveTools() {}, on() {}, registerTool: (tool: any) => tools.set(tool.name, tool),
    exec: async (_binary: string, args: string[]) => {
      calls.push(args);
      if (response instanceof Error) throw response;
      return { code: 0, stdout: typeof response === "string" ? response : JSON.stringify(response), stderr: "" };
    },
  } as unknown as ExtensionAPI;
  registerFeedbackSession(pi).update({ feedback: true, feedback_origin: "/work/origin" }, ctx);
  return { calls, confirmations, ctx, execute: (params: any = { section: "logs" }, signal?: AbortSignal) => tools.get("radar_diagnostics").execute("log-call", params, signal, undefined, ctx) };
}

for (const [name, key] of [
  ["envelope", "available"], ["page", "snapshot"], ["entries", "entries"],
  ["entry", "outcome"], ["identity", "field"], ["unavailable", "reason"],
  ["escaped", "available"],
]) test(`log boundary rejects ambiguous JSON members: ${name}`, async () => {
  const marker = "synthetic-private-log-sentinel";
  const data = name === "unavailable"
    ? { diagnostics_schema: 44, section: "logs", scope: "installation", private: true, available: false, evidence: "unavailable", reason: "snapshot_changed_restart_pagination" }
    : populatedLogFixture();
  const raw = JSON.stringify(data);
  const duplicate = name === "escaped" ? '"\\u0061vailable"' : JSON.stringify(key);
  const response = raw.replace(`${JSON.stringify(key)}:`, `${duplicate}:${JSON.stringify(marker)},${JSON.stringify(key)}:`);
  assert.notEqual(response, raw);
  const h = harness(response);
  await assert.rejects(h.execute(), error => {
    assert.ok(error instanceof Error);
    assert.equal(error.message, "Invalid or unavailable Radar log metadata; no raw-log fallback or automatic retry");
    assert.ok(!String(error.stack).includes(marker));
    assert.equal(error.cause, undefined);
    return true;
  });
  assert.equal(h.calls.length, 1);
  assert.equal(h.confirmations.length, 1);
});

test("log boundary accepts unique escaped members without changing native evidence", async () => {
  const data = populatedLogFixture();
  const h = harness(JSON.stringify(data).replace('"available":', '"\\u0061vailable":'));
  const result = await h.execute();
  assert.deepEqual(result.details.logs, data.logs);
  assert.deepEqual(JSON.parse(result.content[0].text).logs, data.logs);
  assert.equal(h.calls.length, 1);
  assert.equal(h.confirmations.length, 1);
});

for (const kind of ["envelope", "page", "entry", "identity", "warning", "unavailable"]) {
  test(`log boundary rejects private metadata before text/details: ${kind}`, async () => {
    const data: any = populatedLogFixture();
    const sentinel = "synthetic-private-log-sentinel";
    switch (kind) {
      case "envelope": data.raw_tail = sentinel; break;
      case "page": data.logs.raw = sentinel; break;
      case "entry": data.logs.entries[0].message = sentinel; break;
      case "identity": data.logs.entries[0].identities[0].raw = sentinel; break;
      case "warning": data.warning = sentinel; break;
      case "unavailable":
        data.available = false; data.evidence = "unavailable"; data.reason = "snapshot_changed_restart_pagination";
        delete data.logs; delete data.warning; data.raw_tail = sentinel; break;
    }
    const h = harness(data);
    await assert.rejects(h.execute(), error => error instanceof Error && !error.message.includes(sentinel));
    assert.equal(h.calls.length, 1);
    assert.equal(h.confirmations.length, 1);
  });
}

const invalid: [string, (data: any) => void][] = [
  ["missing availability", d => { delete d.available; }],
  ["null availability", d => { d.available = null; }],
  ["wrong evidence", d => { d.evidence = "verified_success"; }],
  ["wrong schema", d => { d.diagnostics_schema = 43; }],
  ["wrong scope", d => { d.scope = "origin"; }],
  ["not private", d => { d.private = false; }],
  ["available reason", d => { d.reason = "none"; }],
  ["missing warning", d => { delete d.warning; }],
  ["array page", d => { d.logs = []; }],
  ["null entries", d => { d.logs.entries = null; }],
  ["invalid snapshot", d => { d.logs.snapshot = "raw-private-snapshot"; }],
  ["fractional counter", d => { d.logs.scanned_lines = 1.5; }],
  ["negative counter", d => { d.logs.unparsed_lines = -1; }],
  ["unsafe counter", d => { d.logs.matching_in_window = Number.MAX_SAFE_INTEGER + 1; }],
  ["missing counter", d => { delete d.logs.query_unknown_lines; }],
  ["scan exceeds native window", d => { d.logs.scanned_bytes = 1024 * 1024 + 1; }],
  ["lines exceed bytes", d => { d.logs.scanned_lines = 1025; }],
  ["unparsed exceeds lines", d => { d.logs.unparsed_lines = 2; }],
  ["unknown contradicts matches", d => { d.logs.query_unknown_lines = 1; }],
  ["false truncation claim", d => { d.logs.window_truncated = true; }],
  ["nonboolean tail", d => { d.logs.partial_tail_withheld = 0; }],
  ["missing limitation", d => { d.logs.limitations.pop(); }],
  ["private limitation", d => { d.logs.limitations[0] = "synthetic-private-log-sentinel"; }],
  ["complete with cursor", d => { d.logs.next_cursor = logCursor(1); }],
  ["incomplete without cursor", d => { d.logs.pagination_complete = false; }],
  ["incomplete with no progress", d => { d.logs.entries = []; d.logs.pagination_complete = false; d.logs.next_cursor = logCursor(0); }],
  ["premature completion", d => { d.logs.scanned_lines = d.logs.matching_in_window = 2; }],
  ["bad cursor offset", d => { d.logs.scanned_lines = d.logs.matching_in_window = 2; d.logs.pagination_complete = false; d.logs.next_cursor = logCursor(0); }],
  ["wrong cursor snapshot", d => { d.logs.scanned_lines = d.logs.matching_in_window = 2; d.logs.pagination_complete = false; d.logs.next_cursor = logCursor(1, "f".repeat(64)); }],
  ["noncanonical cursor", d => { d.logs.scanned_lines = d.logs.matching_in_window = 2; d.logs.pagination_complete = false; d.logs.next_cursor = logCursor(1) + "="; }],
  ["raw entry id", d => { d.logs.entries[0].id = "/private/path"; }],
  ["duplicate entry id", d => { d.logs.entries.push(structuredClone(d.logs.entries[0])); d.logs.scanned_lines = d.logs.matching_in_window = 2; }],
  ["unknown event", d => { d.logs.entries[0].event = "synthetic-private-log-sentinel"; }],
  ["claimed success", d => { d.logs.entries[0].outcome = "success"; }],
  ["unknown severity", d => { d.logs.entries[0].severity = "fatal"; }],
  ["invalid wall date", d => { d.logs.entries[0].time = "2026-02-30 12:00:00"; }],
  ["missing native time", d => { delete d.logs.entries[0].time; }],
  ["missing native severity", d => { delete d.logs.entries[0].severity; }],
  ["missing details flag", d => { delete d.logs.entries[0].details_available; }],
  ["contradictory details", d => { d.logs.entries[0].details_available = false; }],
  ["private phase", d => { d.logs.entries[0].phase = "synthetic-private-log-sentinel"; }],
  ["phase on different event", d => { d.logs.entries[0].event = "source_collection_finished"; }],
  ["negative duration", d => { d.logs.entries[0].duration_ms = -1; }],
  ["nonfinite duration", d => { d.logs.entries[0].duration_ms = Infinity; }],
  ["duration exceeds native int64", d => { d.logs.entries[0].duration_ms = 1e14; }],
  ["unsupported duration event", d => { const r = d.logs.entries[0]; r.event = "request_received"; delete r.phase; }],
  ["null identities", d => { d.logs.entries[0].identities = null; }],
  ["raw identity", d => { d.logs.entries[0].identities[0].id = "synthetic-private-log-sentinel"; }],
  ["unknown identity field", d => { d.logs.entries[0].identities[0].field = "token"; }],
  ["duplicate identity field", d => { d.logs.entries[0].identities.push(structuredClone(d.logs.entries[0].identities[0])); }],
  ["unparsed identities", d => { const r = d.logs.entries[0]; r.event = "unparsed_details_withheld"; delete r.phase; delete r.duration_ms; }],
  ["unclassified duration", d => { const r = d.logs.entries[0]; r.event = "unclassified_details_withheld"; r.identities = []; delete r.phase; }],
];
for (const [name, change] of invalid) {
  test(`log boundary rejects inconsistent or unbounded metadata: ${name}`, async () => {
    const data = populatedLogFixture(); change(data);
    await assert.rejects(harness(data).execute(), error => error instanceof Error && !error.message.includes("synthetic-private-log-sentinel"));
  });
}

for (const params of [
  { severity: "warn" }, { since: "2026-11-16 12:02:00" }, { until: "2026-11-16 12:00:00" },
  { provider: "d".repeat(64) }, { entity: "c".repeat(64) }, { operation: "c".repeat(64) },
  { cursor: logCursor(1) }, { cursor: logCursor(0, "d".repeat(64)) },
]) test(`log boundary binds returned evidence to approved query: ${JSON.stringify(params)}`, async () => {
  await assert.rejects(harness(populatedLogFixture()).execute({ section: "logs", ...params }));
});

for (const mode of ["empty", "unparsed", "unclassified", "first", "last", "window", "filtered"]) {
  test(`log boundary preserves bounded native evidence without outcome inference: ${mode}`, async () => {
    const data: any = mode === "empty" ? logFixture() : populatedLogFixture();
    const params: any = { section: "logs", limit: 1 };
    if (mode === "unparsed") {
      data.logs.entries[0] = { id: "b".repeat(64), event: "unparsed_details_withheld", outcome: "unknown_not_recorded", details_available: false, identities: [] };
      data.logs.unparsed_lines = 1;
    }
    if (mode === "unclassified") {
      Object.assign(data.logs.entries[0], { event: "unclassified_details_withheld", identities: [] });
      delete data.logs.entries[0].duration_ms; delete data.logs.entries[0].phase;
    }
    if (mode === "first" || mode === "last") {
      data.logs.scanned_lines = data.logs.matching_in_window = 2;
      if (mode === "first") { data.logs.pagination_complete = false; data.logs.next_cursor = logCursor(1); }
      else params.cursor = logCursor(1);
    }
    if (mode === "window") Object.assign(data.logs, { window_truncated: true, partial_tail_withheld: true, scanned_bytes: 1024 * 1024 });
    if (mode === "filtered") Object.assign(params, { provider: "c".repeat(64), since: "2026-11-16 12:00:00", until: "2026-11-16 12:02:00", severity: "error" });
    const h = harness(data), result = await h.execute(params);
    assert.deepEqual(result.details.logs, data.logs);
    assert.deepEqual(JSON.parse(result.content[0].text).logs, data.logs);
    assert.ok(result.details.loaded_pi_radar_version);
    assert.equal(h.calls.length, 1); assert.equal(h.confirmations.length, 1);
  });
}

for (const value of ["synthetic-private-log-sentinel-not-json", '{"logs":"synthetic-private-log-sentinel"', new Error("synthetic-private-log-sentinel"), " ".repeat(32 * 1024) + JSON.stringify(logFixture())]) {
  test("log boundary sanitizes malformed, oversized and failed host results without retry", async () => {
    const h = harness(value);
    await assert.rejects(h.execute(), error => error instanceof Error && /metadata/.test(error.message) && !error.message.includes("synthetic-private-log-sentinel"));
    assert.equal(h.calls.length, 1);
  });
}

// Keep the finite vocabulary aligned with the actual native parser, not merely
// another hand-written list of happy-path examples. No Go command or live log.
const native = readFileSync(new URL("../../internal/logging/diagnostics.go", import.meta.url), "utf8");
const nativeEvents = [...native.slice(native.indexOf("var diagnosticLogEvents"), native.indexOf("func diagnosticLogEntry")).matchAll(/\{"[^"]+", "([^"]+)"\}/g)].map(match => match[1]);
const nativePhases = [...native.slice(native.indexOf('switch phase := attrs["phase"]'), native.indexOf("entry.Phase = phase")).matchAll(/"([a-z_]+)"/g)].map(match => match[1]).filter(value => value !== "phase");
for (const event of new Set(nativeEvents)) test(`log boundary accepts native event vocabulary: ${event}`, async () => {
  const data: any = populatedLogFixture(), row = data.logs.entries[0]; row.event = event;
  if (event !== "operation_phase_completed") { delete row.phase; delete row.duration_ms; }
  await harness(data).execute();
});
for (const phase of nativePhases) test(`log boundary accepts native phase vocabulary: ${phase}`, async () => {
  const data = populatedLogFixture(); data.logs.entries[0].phase = phase;
  await harness(data).execute();
});
test("log boundary native vocabulary checks cover the actual parser and fixed warning", () => {
  assert.ok(nativeEvents.length >= 20); assert.ok(nativePhases.length >= 25);
  assert.ok(readFileSync(new URL("../../cmd/radar/feedback.go", import.meta.url), "utf8").includes(logFixture().warning));
  for (const limitation of logFixture().logs.limitations) assert.ok(native.includes(JSON.stringify(limitation)));
});
