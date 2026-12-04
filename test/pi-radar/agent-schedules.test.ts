import assert from "node:assert/strict";
import { test } from "node:test";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { registerFeedbackSession } from "../../extensions/pi-radar/feedback.ts";
import { scheduleCursor, scheduleFixture } from "./fixtures/agent-schedules.ts";

function harness(response: unknown) {
  const tools = new Map<string, any>([["mcp__linear__save_issue", { name: "mcp__linear__save_issue", exposure: "codemode" }]]);
  const calls: string[][] = [], confirmations: string[] = [];
  const ctx: any = { cwd: "/work/feedback", hasUI: false, ui: { setStatus() {}, confirm: async () => { confirmations.push("unexpected"); return false; } } };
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
  return { calls, confirmations, execute: (params: any = {}) => tools.get("radar_diagnostics").execute("schedule-call", { section: "agent_schedules", ...params }, undefined, undefined, ctx) };
}

for (const kind of ["envelope", "page", "row", "entry", "schedule", "admission", "unavailable"]) {
  test(`schedule boundary rejects private metadata before text/details: ${kind}`, async () => {
    const data = scheduleFixture(), page = data.inventory, row = page.items[0], entry = row.agent_schedule;
    const sentinel = "synthetic-private-schedule-sentinel";
    if (kind === "unavailable") {
      data.available = false; data.evidence = "unavailable"; data.reason = "daemon_unavailable"; delete data.inventory; data.raw_error = sentinel;
    } else ({ envelope: data, page, row, entry, schedule: entry.schedule, admission: entry.schedule.last_admission } as any)[kind].payload = sentinel;
    const h = harness(data);
    await assert.rejects(h.execute(), error => error instanceof Error && !error.message.includes(sentinel));
    assert.equal(h.calls.length, 1); assert.deepEqual(h.confirmations, []);
  });
}

const invalid: [string, (data: any) => void][] = [
  ["missing availability", d => { delete d.available; }],
  ["old schema", d => { d.diagnostics_schema = 43; }],
  ["old page schema", d => { d.inventory.diagnostics_schema = 43; }],
  ["wrong section", d => { d.section = "agents"; }],
  ["wrong page section", d => { d.inventory.section = "agents"; }],
  ["wrong scope", d => { d.scope = "installation"; }],
  ["bad feedback identity", d => { d.feedback_workspace_id = []; }],
  ["missing origin", d => { delete d.origin_workspace_id; }],
  ["available reason", d => { d.reason = "daemon_unavailable"; }],
  ["false evidence", d => { d.evidence = "runner_healthy"; }],
  ["false page evidence", d => { d.inventory.evidence = "runner_healthy"; }],
  ["array inventory", d => { d.inventory = []; }],
  ["missing timestamp", d => { delete d.inventory.observed_at; }],
  ["impossible timestamp", d => { d.inventory.observed_at = "2026-02-30T12:00:00Z"; }],
  ["zero-year timestamp", d => { d.inventory.observed_at = "0000-01-01T12:00:00Z"; }],
  ["negative revision", d => { d.inventory.revision = -1; }],
  ["unsafe revision", d => { d.inventory.revision = Number.MAX_SAFE_INTEGER + 1; }],
  ["missing snapshot", d => { delete d.inventory.snapshot; }],
  ["private snapshot", d => { d.inventory.snapshot = "synthetic-private-schedule-sentinel"; }],
  ["negative total", d => { d.inventory.total = -1; }],
  ["fractional total", d => { d.inventory.total = 1.5; }],
  ["unsafe total", d => { d.inventory.total = Number.MAX_SAFE_INTEGER + 1; }],
  ["null items", d => { d.inventory.items = null; }],
  ["missing pending flag", d => { delete d.inventory.resource_refresh_pending; }],
  ["missing complete flag", d => { delete d.inventory.pagination_complete; }],
  ["private limitation", d => { d.inventory.limitations[0] = "synthetic-private-schedule-sentinel"; }],
  ["missing limitation", d => { d.inventory.limitations.pop(); }],
  ["duplicate limitation", d => { d.inventory.limitations[0] = d.inventory.limitations[1]; }],
  ["premature completion", d => { d.inventory.total = 2; }],
  ["complete with cursor", d => { d.inventory.next_cursor = scheduleCursor(1); }],
  ["incomplete without cursor", d => { d.inventory.total = 2; d.inventory.pagination_complete = false; }],
  ["incomplete no progress", d => { d.inventory.items = []; d.inventory.pagination_complete = false; d.inventory.next_cursor = scheduleCursor(0); }],
  ["cursor skips rows", d => { d.inventory.total = 3; d.inventory.pagination_complete = false; d.inventory.next_cursor = scheduleCursor(2); }],
  ["cursor wrong snapshot", d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = scheduleCursor(1, "c".repeat(64)); }],
  ["padded cursor", d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = scheduleCursor(1) + "="; }],
  ["cursor noncanonical offset", d => { d.inventory.total = 2; d.inventory.pagination_complete = false; d.inventory.next_cursor = Buffer.from(`${d.inventory.snapshot}:01`).toString("base64url"); }],
  ["array row", d => { d.inventory.items = [[]]; }],
  ["untyped entry", d => { delete d.inventory.items[0].agent_schedule; }],
  ["raw row identity", d => { d.inventory.items[0].id = "/private/checkpoint"; }],
  ["entry identity mismatch", d => { d.inventory.items[0].agent_schedule.id = "agent-schedule:" + "c".repeat(64); }],
  ["invalid agent", d => { d.inventory.items[0].agent_schedule.agent_id = "../private"; }],
  ["empty agent", d => { d.inventory.items[0].agent_schedule.agent_id = ""; }],
  ["array entry", d => { d.inventory.items[0].agent_schedule = []; }],
  ["array schedule", d => { d.inventory.items[0].agent_schedule.schedule = []; }],
  ["duplicate rows", d => { d.inventory.items.push(structuredClone(d.inventory.items[0])); d.inventory.total = 2; }],
  ["duplicate agent name", d => { const r = structuredClone(d.inventory.items[0]); r.id = r.agent_schedule.id = "agent-schedule:" + "c".repeat(64); d.inventory.items.push(r); d.inventory.total = 2; }],
];
for (const [field, value] of [
  ["id", ""], ["id", {}], ["id", "x".repeat(1540)], ["name", "invalid name"], ["name", "x".repeat(65)],
  ["enabled", null], ["delivery_problem", "private"], ["time", "24:00"], ["time", "9:30"],
  ["timezone", {}], ["timezone", ""], ["timezone", "x".repeat(1540)],
  ["weekdays", []], ["weekdays", ["mon", "mon"]], ["weekdays", ["private"]], ["weekdays", {}],
  ["next_due", "2026-02-30T08:30:00Z"], ["pending_at", null], ["last_missed_at", "tomorrow"],
  ["last_admission", []], ["last_admission", null],
] as const) invalid.push([`invalid schedule ${field}/${JSON.stringify(value).slice(0, 40)}`, d => { d.inventory.items[0].agent_schedule.schedule[field] = value; }]);
for (const field of ["id", "name", "enabled", "time", "timezone", "weekdays", "delivery_problem"]) {
  invalid.push([`missing schedule ${field}`, d => { delete d.inventory.items[0].agent_schedule.schedule[field]; }]);
}
for (const [field, value] of [["scheduled_at", ""], ["accepted_at", "2026-02-30T00:00:00Z"], ["task_id", 0], ["task_id", -1], ["task_id", 1.5], ["task_id", Number.MAX_SAFE_INTEGER + 1], ["catch_up", "private"]] as const) {
  invalid.push([`invalid admission ${field}/${value}`, d => { d.inventory.items[0].agent_schedule.schedule.last_admission[field] = value; }]);
}
for (const field of ["scheduled_at", "accepted_at", "task_id", "catch_up"]) {
  invalid.push([`missing admission ${field}`, d => { delete d.inventory.items[0].agent_schedule.schedule.last_admission[field]; }]);
}
for (const [name, change] of invalid) test(`schedule boundary rejects inconsistent metadata: ${name}`, async () => {
  const data = scheduleFixture(); change(data);
  await assert.rejects(harness(data).execute(), error => error instanceof Error && !error.message.includes("synthetic-private-schedule-sentinel"));
});

for (const params of [
  { id: "agent-schedule:" + "c".repeat(64) }, { parent_id: "different-agent" },
  { cursor: scheduleCursor(2) }, { cursor: scheduleCursor(0, "c".repeat(64)) }, { cursor: "opaque-private" },
]) test(`schedule boundary binds exact selectors: ${JSON.stringify(params)}`, async () => {
  await assert.rejects(harness(scheduleFixture()).execute(params));
});

for (const scope of ["origin", "feedback", "installation"]) {
  for (const mode of ["populated", "empty", "no-optional-times", "first", "last", "terminal-offset", "utf8", "same-name-other-agent"]) {
    test(`schedule boundary preserves native ${scope}/${mode} evidence without runner inference`, async () => {
      const data = scheduleFixture(scope), page = data.inventory, schedule = page.items[0].agent_schedule.schedule;
      const params: any = { scope, parent_id: "stopped", limit: 1 };
      if (mode === "empty") { page.items = []; page.total = 0; }
      if (mode === "no-optional-times") for (const key of ["next_due", "pending_at", "last_missed_at", "last_admission"]) delete schedule[key];
      if (mode === "first") { page.total = 2; page.pagination_complete = false; page.next_cursor = scheduleCursor(1); }
      if (mode === "last") { page.total = 2; params.cursor = scheduleCursor(1); }
      if (mode === "terminal-offset") { page.items = []; params.cursor = scheduleCursor(1); }
      if (mode === "utf8") { schedule.id = "�".repeat(512) + "…"; schedule.timezone = schedule.id; }
      if (mode === "same-name-other-agent") {
        const row = structuredClone(page.items[0]); row.id = row.agent_schedule.id = "agent-schedule:" + "c".repeat(64);
        row.agent_schedule.agent_id = "other"; page.items.push(row); page.total = 2; params.limit = 2; delete params.parent_id;
      }
      const h = harness(data), result = await h.execute(params);
      assert.deepEqual(result.details.inventory, page); assert.deepEqual(JSON.parse(result.content[0].text).inventory, page);
      assert.ok(result.details.loaded_pi_radar_version); assert.equal(h.calls.length, 1); assert.deepEqual(h.confirmations, []);
      assert.ok(!JSON.stringify(result.details).includes("runner_healthy"));
    });
  }
  for (const reason of ["origin_not_registered", "daemon_unavailable", "snapshot_changed_restart_pagination"]) {
    for (const mode of ["valid", "private", "fallback", "unknown-reason", "wrong-origin"]) {
      test(`schedule unavailable remains unknown without fallback: ${scope}/${reason}/${mode}`, async () => {
        const data = scheduleFixture(scope), inventory = data.inventory;
        data.available = false; data.evidence = "unavailable"; data.reason = reason; delete data.inventory;
        if (reason === "origin_not_registered") delete data.origin_workspace_id;
        if (mode === "private") data.error = "synthetic-private-schedule-sentinel";
        if (mode === "fallback") data.inventory = inventory;
        if (mode === "unknown-reason") data.reason = "synthetic-private-schedule-sentinel";
        if (mode === "wrong-origin") data.origin_workspace_id = "unexpected";
        const h = harness(data), call = h.execute({ scope });
        const valid = mode === "valid" && (scope === "origin" || reason !== "origin_not_registered");
        // A registered origin is valid for daemon/snapshot failure in origin scope.
        const validOrigin = mode === "wrong-origin" && scope === "origin" && reason !== "origin_not_registered";
        if (valid || validOrigin) assert.equal((await call).details.available, false);
        else await assert.rejects(call, error => error instanceof Error && !error.message.includes("synthetic-private-schedule-sentinel"));
        assert.equal(h.calls.length, 1); assert.deepEqual(h.confirmations, []);
      });
    }
  }
}

for (const response of ["synthetic-private-schedule-sentinel-not-json", '{"payload":"synthetic-private-schedule-sentinel"', new Error("synthetic-private-schedule-sentinel"), " ".repeat(300 * 1024) + JSON.stringify(scheduleFixture())]) {
  test("schedule boundary sanitizes malformed/oversized/failed host output without replay", async () => {
    const h = harness(response);
    await assert.rejects(h.execute(), error => error instanceof Error && !error.message.includes("synthetic-private-schedule-sentinel"));
    assert.equal(h.calls.length, 1); assert.deepEqual(h.confirmations, []);
  });
}

test("schedule boundary rejects sortedness, page limits and oversized metadata", async () => {
  for (const mode of ["unsorted", "limit", "page-bound", "exact-multiple"]) {
    const data = scheduleFixture(), page = data.inventory, params: any = { limit: 50 };
    page.items = Array.from({ length: mode === "page-bound" ? 50 : 2 }, (_, index) => {
      const row = structuredClone(page.items[0]); row.id = row.agent_schedule.id = "agent-schedule:" + index.toString(16).padStart(64, "0");
      row.agent_schedule.schedule.name = `schedule-${index}`;
      if (mode === "page-bound") {
        row.agent_schedule.schedule.id = "\x00".repeat(420);
        row.agent_schedule.schedule.timezone = row.agent_schedule.schedule.id;
      }
      return row;
    });
    page.total = page.items.length;
    if (mode === "unsorted") page.items.reverse();
    if (mode === "limit") params.limit = 1;
    if (mode === "exact-multiple") params.id = page.items[0].id;
    await assert.rejects(harness(data).execute(params));
  }
});
