import assert from "node:assert/strict";
import { test } from "node:test";
import { parseOverviewDiagnostics } from "../../extensions/pi-radar/feedback.ts";
import { overviewFixture } from "./fixtures/overview.ts";

const parse = (data: any) => parseOverviewDiagnostics(JSON.stringify(data));
const error = /overview metadata.*fallback.*retry/;

for (const state of ["absent", "removed", "no-sandbox", "registered", "truncated"]) test(`overview preserves native origin evidence without runtime claims: ${state}`, () => {
  const data = overviewFixture();
  if (state === "absent") delete data.origin;
  if (state === "removed") data.origin = { available: false };
  if (state === "no-sandbox") data.origin.sandbox = null;
  if (state === "truncated") {
    data.origin.members = Array.from({ length: 16 }, (_, i) => ({ path: `/work/origin/member-${i}`, repository: `/source-${i}` }));
    data.origin.truncated = true;
  }
  assert.deepEqual(parse(data), data);
  assert.equal(data.capabilities.runtime_controls, false);
  assert.equal(data.capabilities.verified_operation_resource_outcomes, false);
});

for (const [name, mutate] of Object.entries<Record<string, (d: any) => void>[string]>({
  "private envelope": d => { d.private_payload = "private"; },
  "private capability": d => { d.capabilities.private_payload = "private"; },
  "private origin": d => { d.origin.private_payload = "private"; },
  "private member": d => { d.origin.members[0].private_payload = "private"; },
  "private sandbox": d => { d.origin.sandbox.private_payload = "private"; },
  "unavailable fallback": d => { d.origin.available = false; },
  "unavailable private origin": d => { d.origin = { available: false, error: "private" }; },
  "null origin": d => { d.origin = null; },
  "array origin": d => { d.origin = []; },
  "missing origin availability": d => { delete d.origin.available; },
  "invented origin evidence": d => { d.origin.evidence = "live_runtime_health"; },
  "missing origin ID": d => { delete d.origin.id; },
  "structured origin ID": d => { d.origin.id = { private: "private" }; },
  "missing origin path": d => { delete d.origin.path; },
  "empty origin path": d => { d.origin.path = ""; },
  "member null": d => { d.origin.members[0] = null; },
  "member array": d => { d.origin.members[0] = []; },
  "missing member path": d => { delete d.origin.members[0].path; },
  "missing repository": d => { delete d.origin.members[0].repository; },
  "member overflow": d => { d.origin.members = Array(17).fill(d.origin.members[0]); },
  "members object": d => { d.origin.members = {}; },
  "implied complete truncated summary": d => { d.origin.truncated = true; },
  "missing truncation": d => { delete d.origin.truncated; },
  "missing sandbox": d => { delete d.origin.sandbox; },
  "sandbox false": d => { d.origin.sandbox = false; },
  "missing sandbox name": d => { delete d.origin.sandbox.name; },
  "sandbox health claim": d => { d.origin.sandbox.runtime_evidence = "running"; },
  "null capabilities": d => { d.capabilities = null; },
  "array capabilities": d => { d.capabilities = []; },
  "private section": d => { d.capabilities.sections[0] = "private"; },
  "missing section": d => { d.capabilities.sections.pop(); },
  "duplicate section": d => { d.capabilities.sections[0] = d.capabilities.sections[1]; },
  "structured section": d => { d.capabilities.sections[0] = { private: "private" }; },
  "missing schema": d => { delete d.diagnostics_schema; },
  "old schema": d => { d.diagnostics_schema = 43; },
  "wrong section": d => { d.section = "tasks"; },
  "structured version": d => { d.version = { private: "private" }; },
  "null commit": d => { d.commit = null; },
  "missing built": d => { delete d.built; },
  "unknown OS": d => { d.os = "private"; },
  "unknown architecture": d => { d.arch = "private"; },
  "sandbox presence coercion": d => { d.feedback_sandbox_registered = 0; },
  "missing sandbox presence": d => { delete d.feedback_sandbox_registered; },
  "missing settings": d => { delete d.settings; },
  "missing daemon": d => { delete d.daemon; },
})) test(`complete overview rejects inconsistent or private metadata: ${name}`, () => {
  const data = overviewFixture();
  mutate(data);
  assert.throws(() => parse(data), error);
});

for (const [key, value] of Object.entries(overviewFixture().capabilities)) {
  if (key === "sections") continue;
  for (const kind of ["missing", "wrong-type", "opposite"]) test(`overview capability ${key} is exact native metadata: ${kind}`, () => {
    const data = overviewFixture();
    if (kind === "missing") delete data.capabilities[key];
    if (kind === "wrong-type") data.capabilities[key] = String(value);
    if (kind === "opposite") data.capabilities[key] = !value;
    assert.throws(() => parse(data), error);
  });
}

for (const version of ["dev", "unknown", "", "version-\ufffd-\u2026", "v1." + "x".repeat(1024)]) test(`overview retains native build text without invented timestamp/hash grammar: ${version.slice(0, 20)}`, () => {
  const data = overviewFixture();
  data.version = data.commit = data.built = version;
  assert.deepEqual(parse(data), data);
});

test("overview retains native registration text, UTF-8 replacement and ordering within the reply bound", () => {
  const data = overviewFixture();
  data.origin.id = "native-id-\ufffd";
  data.origin.path = "/" + "long/".repeat(200);
  data.origin.members = [
    { path: "/work/\ufffd", repository: "/registered/\ufffd" },
    { path: "/work/\ue000", repository: "/registered/\ue000" },
    { path: "/work/\ud800\udc00", repository: "/registered/\ud800\udc00" },
  ];
  data.origin.sandbox.name = "native-\ufffd-runtime";
  assert.deepEqual(parse(data), data);
});

test("overview set-valued capabilities do not depend on JSON key or section ordering", () => {
  const data = overviewFixture();
  data.capabilities.sections.reverse();
  data.capabilities = Object.fromEntries(Object.entries(data.capabilities).reverse());
  assert.deepEqual(parse(data), data);
});

for (const stdout of ["null", "[]", "{}", '{"private":"synthetic-private-overview-sentinel",', " ".repeat(300 * 1024 + 1), JSON.stringify({ ...overviewFixture(), version: "x".repeat(300 * 1024) })]) test(`overview malformed/over-budget input is sanitized: ${stdout.slice(0, 20)}`, () => {
  assert.throws(() => parseOverviewDiagnostics(stdout), e => e instanceof Error && !e.message.includes("synthetic-private-overview-sentinel") && error.test(e.message));
});
