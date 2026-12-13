import assert from "node:assert/strict";
import { lstat, mkdtemp, mkdir, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, type TestContext } from "node:test";
import { ExtensionRunner, type ExtensionAPI } from "@earendil-works/pi-coding-agent";
import radar from "../../extensions/pi-radar/index.ts";

type Handler = (event: any, ctx: any) => any;

async function harness(t: TestContext, registered: unknown = true) {
  const root = await mkdtemp(join(tmpdir(), "pi-radar-test-"));
  const environment = { ...process.env };
  const shutdowns: (() => Promise<unknown>)[] = [];
  t.after(async () => {
    for (const shutdown of shutdowns.reverse()) await shutdown();
    for (const key of Object.keys(process.env)) if (!(key in environment)) delete process.env[key];
    Object.assign(process.env, environment);
    await rm(root, { recursive: true, force: true });
  });
  process.env.PI_CODING_AGENT_DIR = join(root, "agent");
  process.env.TMPDIR = root;
  delete process.env.RADAR_HOST_TMPDIR;
  delete process.env.RADAR_BINARY;
  delete process.env.TMUX;
  delete process.env.TMUX_PANE;
  process.env.XDG_CONFIG_HOME = join(root, "config");
  await mkdir(join(root, "config", "radar"), { recursive: true });
  await writeFile(join(root, "config", "radar", "AGENTS.md"), "Radar fixture instructions");
  const hooks = new Map<string, Handler[]>();
  const tools = new Map<string, any>();
  const commands = new Map<string, any>();
  const calls: { binary: string; args: string[]; options: any }[] = [];
  const notices: string[] = [];
  const confirmations: string[] = [];
  const messages: string[] = [];
  const entries: any[] = [];
  const responses: any[] = [];
  const hostResponses: any[] = [];
  const approvals: boolean[] = [];
  let documentationResponse: any = { code: 0, stdout: JSON.stringify({version: "v1.2.3", commit: "abc123", topics: [{source: "docs/configuration.md", title: "Configuration"}]}), stderr: "" };
  let context: any = { registered: true, workspace_path: root, members: [] };
  let inspectionFails = false;
  let registrationFails = false;
  let registrationCode = 0;
  let registrationOutput = JSON.stringify({ registered });
  let reloads = 0;
  let acceptsSandbox = false;
  const sandboxRequests: string[] = [];
  let activityExec: ((state: string) => Promise<any>) | undefined;
  const ctx = {
    cwd: root,
    signal: undefined,
    hasUI: true,
    mode: "rpc",
    isProjectTrusted: () => true,
    sessionManager: { getEntries: () => entries },
    ui: {
      setStatus: (_key: string, _value: string | undefined) => {},
      theme: { fg: (_color: string, text: string) => text },
      notify: (message: string) => notices.push(message),
      confirm: async (title: string, message: string) => {
        confirmations.push(`${title}\n${message}`);
        return approvals.shift() ?? false;
      },
    },
    reload: async () => { reloads++; },
  };
  const pi = {
    getAllTools: () => [...tools.values()],
    getActiveTools: () => [...tools.keys()],
    setActiveTools: (_names: string[]) => {},
    events: { emit: (channel: string, data: any) => { if(channel === "pi-sbx:require") {sandboxRequests.push(data.name); if(acceptsSandbox) data.acknowledge();} } },
    on: (event: string, handler: Handler) => hooks.set(event, [...(hooks.get(event) ?? []), handler]),
    registerTool: (tool: any) => tools.set(tool.name, tool),
    registerCommand: (name: string, command: any) => commands.set(name, command),
    appendEntry: (customType: string, data: any) => entries.push({ type: "custom", customType, data }),
    sendUserMessage: (message: string) => messages.push(message),
    exec: async (binary: string, args: string[], options: any) => {
      calls.push({ binary, args, options });
      if (args[0] !== "activity") assert.ok(args.includes("--json"), `JSON consumer must opt in: ${args}`);
      if (args.includes("--registration-only")) {
        if (registrationFails) throw Error("Radar unavailable");
        return { code: registrationCode, stdout: registrationOutput, stderr: "" };
      }
      if (args[0] === "workspace-context") {
        if (inspectionFails) throw Error("Host resource inspection failed");
        return { code: 0, stdout: JSON.stringify(context), stderr: "" };
      }
      if (args[0] === "clone-repository" || args[0] === "open-resource") {
        assert.ok(hostResponses.length, "unexpected host operation");
        return hostResponses.shift();
      }
      if (args[0] === "reconcile-workspace") {
        assert.ok(responses.length, "unexpected reconciliation operation");
        const response = responses.shift();
        if (response instanceof Error) throw response;
        return { code: 0, stdout: JSON.stringify(response), stderr: "" };
      }
      if (args[0] === "documentation") return documentationResponse;
      if (args[0] === "activity" && activityExec) return activityExec(args.at(-1)!);
      return { code: 0, stdout: "{}", stderr: "" };
    },
  };
  radar(pi as unknown as ExtensionAPI);
  async function emit(event: string, data: any = {}) {
    let result;
    for (const handler of [...(hooks.get(event) ?? [])]) result = await handler(data, ctx);
    return result;
  }
  shutdowns.push(() => emit("session_shutdown"));
  // Model the independently loaded extension instances used by in-process
  // subagents. No agents, model requests, or real Radar commands are launched.
  function peer(extension = radar) {
    const peerHooks = new Map<string, Handler[]>();
    const peerTools = new Map<string, any>();
    const peerCtx = { ...ctx, hasUI: false };
    extension({
      ...pi,
      on: (event: string, handler: Handler) => peerHooks.set(event, [...(peerHooks.get(event) ?? []), handler]),
      registerTool: (tool: any) => peerTools.set(tool.name, tool),
      registerCommand: () => {},
    } as unknown as ExtensionAPI);
    async function emit(event: string, data: any = {}) {
      for (const handler of [...(peerHooks.get(event) ?? [])]) await handler(data, peerCtx);
    }
    shutdowns.push(() => emit("session_shutdown"));
    return { emit, start: () => emit("session_start", { reason: "startup" }), tools: peerTools };
  }
  return {
    setDocumentationResponse: (value: any) => { documentationResponse = value; },
    root, hooks, tools, commands, calls, notices, confirmations, messages, entries, responses, hostResponses, approvals, ctx,
    emit, peer,
    start: () => emit("session_start", { reason: "startup" }),
    resources: (reason = "startup") => emit("resources_discover", { cwd: ctx.cwd, reason }),
    prompt: () => emit("before_agent_start", { systemPrompt: "Base prompt" }),
    acceptSandbox: (value: boolean) => { acceptsSandbox=value; }, sandboxRequests,
    setContext: (value: any) => { context = value; },
    failInspection: () => { inspectionFails = true; },
    failRegistration: () => { registrationFails = true; },
    registrationExitCode: (value: number) => { registrationCode = value; },
    registrationOutput: (value: string) => { registrationOutput = value; },
    reloads: () => reloads,
    activityExec: (handler: (state: string) => Promise<any>) => { activityExec = handler; },
    activities: () => calls.filter(call => call.args[0] === "activity").map(call => call.args.at(-1)),
    reconcile: (sandbox: unknown = null) => tools.get("radar_reconcile_workspace").execute("call", {
      revision: "revision", desired: { note: null, worktrees: [], sandbox },
    }, undefined, undefined, ctx),
  };
}

for (const registered of [false, undefined, "true"]) {
  test(`does not activate without affirmative registration (${registered})`, async (t) => {
    const h = await harness(t, registered);
    if (registered === undefined) h.registrationOutput("{}");
    await h.start();
    await h.resources();
    assert.equal(await h.prompt(), undefined);
    await h.emit("agent_start");
    await h.emit("ui_prompt_start");
    await h.emit("ui_prompt_end");
    await h.emit("agent_settled");
    await h.emit("session_shutdown");
    assert.equal(h.tools.size, 0);
    assert.equal(h.commands.size, 0);
    assert.equal(h.calls.length, 1);
    assert.deepEqual(h.entries, []);
    assert.deepEqual(h.notices, []);
    assert.equal(process.env.TMPDIR, h.root);
  });
}

for (const failure of ["unavailable", "malformed", "nonzero"]) {
  test(`stays inactive when registration is ${failure}`, async (t) => {
    const h = await harness(t);
    if (failure === "unavailable") h.failRegistration();
    else if (failure === "nonzero") h.registrationExitCode(1);
    else h.registrationOutput("not JSON");
    await h.start();
    assert.equal(h.tools.size, 0);
    assert.equal(h.commands.size, 0);
    assert.equal(h.calls.length, 1);
    assert.equal(h.calls[0].options.timeout, 5000);
  });
}

test("activates from the session cwd, not the process cwd, exactly once", async (t) => {
  const h = await harness(t);
  h.ctx.cwd = join(h.root, "member", "src");
  await h.start();
  await h.start();
  assert.deepEqual([...h.tools.keys()], ["radar_clone_repository", "radar_open_resource", "radar_documentation", "radar_workspace_context", "radar_repository_refs", "radar_reconcile_workspace"]);
  assert.deepEqual([...h.commands.keys()], ["radar-reload-workspace-resources"]);
  assert.deepEqual(h.calls[0].args, ["workspace-context", "--registration-only", "--workspace", h.ctx.cwd, "--json"]);
  assert.equal(h.calls[0].binary, "radar");
  assert.deepEqual(h.calls[1].args, ["activity", "idle"]);
  assert.equal(h.calls.length, 2);
  await h.emit("agent_start");
  await h.emit("agent_settled");
  await h.emit("session_shutdown");
  assert.deepEqual(h.calls.slice(2).map(call => call.args), [["activity", "busy"], ["activity", "idle"], ["activity", "idle"]]);
});

test("keeps repair tools available when full workspace inspection fails", async (t) => {
  const h = await harness(t);
  h.failInspection();
  await h.start();
  assert.equal(h.tools.size, 6);
  assert.deepEqual(await h.resources(), { skillPaths: [] });
  assert.ok((await h.prompt()).systemPrompt.includes("Radar fixture instructions"));
});

test("loads scoped instructions and trusted skills; excludes duplicate skill names", async (t) => {
  const h = await harness(t);
  const skills = join(h.root, "member", ".agents", "skills");
  const instruction = join(h.root, "member", "AGENTS.md");
  for (const [directory, name] of [["one", "unique"], ["two", "duplicate"], ["three", "duplicate"]]) {
    await mkdir(join(skills, directory), { recursive: true });
    await writeFile(join(skills, directory, "SKILL.md"), `---\nname: ${name}\ndescription: Fixture skill\n---\nFixture`);
  }
  await writeFile(instruction, "Repository fixture instructions");
  h.setContext({ registered: true, members: [{ repository: join(h.root, "source"), path: join(h.root, "member"), instruction_files: [instruction], skill_paths: [skills] }] });
  await h.start();
  const resources = await h.resources();
  assert.deepEqual(resources.skillPaths, [join(skills, "one", "SKILL.md")]);
  assert.ok(h.notices.some(notice => notice.includes("duplicate skill duplicate")));
  const prompt = (await h.prompt()).systemPrompt;
  assert.ok(prompt.includes("Radar fixture instructions"));
  assert.ok(prompt.includes(`<project_instructions path="${instruction}">`));
  assert.ok(prompt.includes("Repository fixture instructions"));
  assert.ok(prompt.includes("repository context file apply only to files under that repository"));
  h.ctx.isProjectTrusted = () => false;
  assert.deepEqual((await h.resources("reload")).skillPaths, []);
  assert.ok(h.notices.some(notice => notice.includes("workspace is not trusted")));
});

test("loads duplicate skills from the first worktree of a repository without warnings", async (t) => {
  const h = await harness(t);
  const repository = join(h.root, "source");
  // Deliberately differ from path sort order to test context member precedence.
  const members = ["z-first", "a-second", "b-third"].map((directory) => {
    const path = join(h.root, directory);
    return { repository, path, skill_paths: [join(path, ".pi", "skills"), join(path, ".agents", "skills")] };
  });
  const sharedPaths: string[] = [];
  for (const [index, member] of members.entries()) {
    const root = member.skill_paths[index % 2];
    await mkdir(join(root, "shared"), { recursive: true });
    const path = join(root, "shared", "SKILL.md");
    await writeFile(path, `---\nname: shared\ndescription: Fixture skill\n---\nBranch ${index}`);
    sharedPaths.push(path);
  }
  const uniqueRoot = join(members[1].skill_paths[1], "later-only");
  await mkdir(uniqueRoot, { recursive: true });
  const uniquePath = join(uniqueRoot, "SKILL.md");
  await writeFile(uniquePath, "---\nname: later-only\ndescription: Fixture skill\n---\nFixture");
  h.setContext({ members });
  await h.start();
  const expected = [sharedPaths[0], uniquePath].sort();
  assert.deepEqual((await h.resources()).skillPaths, expected);
  assert.deepEqual((await h.resources("reload")).skillPaths, expected);
  assert.equal(h.notices.length, 0);

  // Removing the selected member promotes the next copy without stale paths.
  h.setContext({ members: members.slice(1) });
  assert.deepEqual((await h.resources("reload")).skillPaths, [sharedPaths[1], uniquePath].sort());
  assert.ok(h.notices.some(notice => notice.includes(`removed skill ${sharedPaths[0]}`)));
  assert.ok(!h.notices.some(notice => notice.includes("duplicate skill")));
});

test("still excludes duplicate skill names across repositories after collapsing worktree copies", async (t) => {
  const h = await harness(t);
  const members = [];
  const paths: string[] = [];
  for (const [directory, source] of [["first", "source-one"], ["second", "source-one"], ["third", "source-two"]]) {
    const path = join(h.root, directory);
    const root = join(path, ".agents", "skills");
    await mkdir(join(root, "shared"), { recursive: true });
    const skill = join(root, "shared", "SKILL.md");
    await writeFile(skill, "---\nname: shared\ndescription: Fixture skill\n---\nFixture");
    paths.push(skill);
    members.push({ repository: join(h.root, source), path, skill_paths: [root] });
  }
  h.setContext({ members });
  await h.start();
  assert.deepEqual((await h.resources()).skillPaths, []);
  assert.deepEqual(h.notices, [`Radar did not load duplicate skill shared: ${paths[0]}, ${paths[2]}`]);
});

test("does not hide collisions inside the first worktree when another copy exists", async (t) => {
  const h = await harness(t);
  const repository = join(h.root, "source");
  const members = [];
  const paths: string[] = [];
  for (const directory of ["first", "second"]) {
    const path = join(h.root, directory);
    const roots = [join(path, ".pi", "skills"), join(path, ".agents", "skills")];
    for (const root of roots) {
      await mkdir(join(root, "shared"), { recursive: true });
      const skill = join(root, "shared", "SKILL.md");
      await writeFile(skill, "---\nname: shared\ndescription: Fixture skill\n---\nFixture");
      paths.push(skill);
    }
    members.push({ repository, path, skill_paths: roots });
  }
  h.setContext({ members });
  await h.start();
  assert.deepEqual((await h.resources()).skillPaths, []);
  assert.deepEqual(h.notices, [`Radar did not load duplicate skill shared: ${paths[0]}, ${paths[1]}`]);
});

for (const readyBeforePaste of [false, true]) {
  test(`first clipboard image uses shared storage before any turn (mount ready: ${readyBeforePaste})`, async t => {
    const h = await harness(t);
    const shared = join(h.root, "shared");
    await mkdir(shared, { mode: 0o700 });
    h.setContext({ members: [], sandbox: { name: "fixture", shared_directory: shared, shared_directory_ready: false } });
    await h.start();
    await h.resources();
    if (readyBeforePaste) {
      // SBX becomes available while the initial prompt stays idle. No turn,
      // resource reload, context query or notification reaches Radar here.
      h.setContext({ members: [], sandbox: { name: "fixture", shared_directory: shared, shared_directory_ready: true } });
    }
    const calls = h.calls.length;
    // Pi's native clipboard handler chooses os.tmpdir() at paste time.
    const image = join(tmpdir(), "pi-clipboard-first.png");
    await writeFile(image, "first screenshot bytes");
    assert.equal(image, join(shared, "pi-clipboard-first.png"));
    assert.equal(await readFile(join(shared, "pi-clipboard-first.png"), "utf8"), "first screenshot bytes");
    assert.equal(h.calls.length, calls, "pasting must not require a readiness poll or prior turn");
    assert.equal(process.env.RADAR_HOST_TMPDIR, h.root);
  });
}

for (const unsafe of ["missing", "shared-child", "shared-parent", "child-link", "parent-link", "relative", "noncanonical"]) {
  test(`clipboard selection rejects ${unsafe} storage even with a ready mount claim`, async t => {
    const h = await harness(t);
    const parent = join(h.root, "exchange");
    await mkdir(parent, { mode: unsafe === "shared-parent" ? 0o755 : 0o700 });
    let shared = join(parent, "shared");
    if (unsafe === "child-link") {
      const target = join(parent, "target");
      await mkdir(target, { mode: 0o700 });
      await symlink(target, shared);
    } else if (unsafe !== "missing") {
      await mkdir(shared, { mode: unsafe === "shared-child" ? 0o755 : 0o700 });
    }
    if (unsafe === "parent-link") {
      const link = join(h.root, "link");
      await symlink(parent, link);
      shared = join(link, "shared");
    }
    if (unsafe === "relative") shared = "relative/shared";
    if (unsafe === "noncanonical") shared = parent + "/./shared";
    h.setContext({ members: [], sandbox: { shared_directory: shared, shared_directory_ready: true } });
    await h.start();
    await h.resources();
    assert.equal(tmpdir(), h.root);
    assert.equal(process.env.RADAR_HOST_TMPDIR, undefined);
    if (unsafe === "missing") await assert.rejects(lstat(shared), { code: "ENOENT" });
  });
}

test("late clipboard validation cannot reclaim TMPDIR after shutdown or a newer refresh", async t => {
  const h = await harness(t);
  const first = join(h.root, "first"), second = join(h.root, "second");
  await mkdir(first, { mode: 0o700 });
  await mkdir(second, { mode: 0o700 });
  await h.start();
  h.setContext({ members: [], sandbox: { shared_directory: first, shared_directory_ready: false } });
  const older = h.resources();
  h.setContext({ members: [], sandbox: { shared_directory: second, shared_directory_ready: false } });
  const newer = h.resources("reload");
  await Promise.all([older, newer]);
  assert.equal(tmpdir(), second);
  const pending = h.resources("reload");
  await h.emit("session_shutdown");
  await pending;
  assert.equal(tmpdir(), h.root);
});

test("restores shared TMPDIR before Pi replaces the session", async (t) => {
  const h = await harness(t);
  const shared = join(h.root, "shared");
  await mkdir(shared, { mode: 0o700 });
  h.setContext({ members: [], sandbox: { shared_directory: shared, shared_directory_ready: true } });
  await h.start();
  await h.resources();
  assert.equal(process.env.TMPDIR, shared);
  assert.equal(process.env.RADAR_HOST_TMPDIR, h.root);
  await h.emit("session_shutdown");
  assert.equal(process.env.TMPDIR, h.root);
});

test("subagent shutdown keeps clipboard images in the parent's shared directory", async (t) => {
  const h = await harness(t);
  const shared = join(h.root, "shared");
  await mkdir(shared, { mode: 0o700 });
  h.setContext({ members: [], sandbox: { shared_directory: shared, shared_directory_ready: true } });
  await h.start();
  await h.resources();

  // Separate module instances share process.env, just like in-process subagents.
  const module = new URL("../../extensions/pi-radar/index.ts?shared-directory-fixture", import.meta.url).href;
  const { default: independentlyLoadedRadar } = await import(module);
  assert.notEqual(independentlyLoadedRadar, radar);
  const child = h.peer(independentlyLoadedRadar);
  await child.start();
  await child.emit("resources_discover", { cwd: h.root, reason: "startup" });
  await child.emit("session_shutdown");
  assert.equal(tmpdir(), shared);
  assert.equal(process.env.RADAR_HOST_TMPDIR, h.root);

  // Pi's clipboard handler chooses its output directory at paste time, before
  // before_agent_start can reassert it on the next prompt.
  const clipboard = join(tmpdir(), "pi-clipboard-fixture.png");
  await writeFile(clipboard, "clipboard bytes");
  assert.equal(await readFile(join(shared, "pi-clipboard-fixture.png"), "utf8"), "clipboard bytes");
  await h.emit("session_shutdown");
  assert.equal(tmpdir(), h.root);
});

test("a peer without a ready shared directory does not reset the parent's TMPDIR", async (t) => {
  const h = await harness(t);
  const shared = join(h.root, "shared");
  await mkdir(shared, { mode: 0o700 });
  h.setContext({ members: [], sandbox: { shared_directory: shared, shared_directory_ready: true } });
  await h.start();
  await h.resources();
  const child = h.peer();
  await child.start();
  h.failInspection();
  await child.emit("resources_discover", { cwd: h.root, reason: "startup" });
  assert.equal(tmpdir(), shared);
  await child.emit("session_shutdown");
  assert.equal(tmpdir(), shared);
  await h.emit("session_shutdown");
  assert.equal(tmpdir(), h.root);
});

test("old session shutdown does not clear a replacement's shared directory", async (t) => {
  const h = await harness(t);
  const first = join(h.root, "first"), second = join(h.root, "second");
  await mkdir(first, { mode: 0o700 });
  await mkdir(second, { mode: 0o700 });
  h.setContext({ members: [], sandbox: { shared_directory: first, shared_directory_ready: true } });
  await h.start();
  await h.resources();
  const replacement = h.peer();
  await replacement.start();
  h.setContext({ members: [], sandbox: { shared_directory: second, shared_directory_ready: true } });
  await replacement.emit("resources_discover", { cwd: h.root, reason: "reload" });
  assert.equal(tmpdir(), second);
  await h.emit("session_shutdown");
  assert.equal(tmpdir(), second);
  await h.emit("session_shutdown");
  assert.equal(tmpdir(), second);
  // A refresh already in flight at shutdown cannot reclaim TMPDIR afterward.
  await h.resources("reload");
  assert.equal(tmpdir(), second);
  await replacement.emit("session_shutdown");
  assert.equal(tmpdir(), h.root);
});

test("reload command uses Pi's resource reload without replacing the conversation", async (t) => {
  const h = await harness(t);
  await h.start();
  await h.commands.get("radar-reload-workspace-resources").handler("", h.ctx);
  assert.equal(h.reloads(), 1);
});

const plan = { workspace_name: "fixture", revision: "revision", next_revision: "next", plan_id: "plan-one", changes: [{ action: "add", resource: "worktree", summary: "Add fixture member" }] };

test("denied reconciliation never applies", async (t) => {
  const h = await harness(t);
  await h.start();
  h.responses.push(plan);
  const result = await h.reconcile();
  assert.equal(JSON.parse(result.content[0].text).cancelled, true);
  assert.equal(h.confirmations.length, 1);
  assert.equal(h.calls.filter(call => call.args[0] === "reconcile-workspace").length, 1);
});

test("headless reconciliation fails closed unless auto-confirm is configured", async (t) => {
  const h = await harness(t);
  await h.start();
  h.ctx.hasUI = false;
  h.responses.push(plan);
  await assert.rejects(h.reconcile(), /requires an interactive confirmation channel/);
  h.responses.push({ ...plan, auto_confirm: true }, { ok: true });
  await h.reconcile();
  assert.equal(h.confirmations.length, 0);
});

const sandbox = { additional_mounts: [{ path: "/data" }, { path: "/out", read_only: false }], ports: [] };
const grant = {
  ...plan, auto_confirm: false, plan_id: "mount-grant",
  changes: [
    { action: "add", resource: "sandbox_mount", path: "/data", summary: 'mount host directory "/data" as read-only until removed' },
    { action: "replace", resource: "sandbox_mount", path: "/out", summary: 'change host directory "/out" to writable' },
    ...plan.changes,
  ],
  warnings: ["recreating the sandbox interrupts processes running inside it"],
};

test("one approval covers all mount grants and other changes in the exact plan", async t => {
  const h = await harness(t);
  await h.start();
  h.responses.push(grant, { ok: true });
  h.approvals.push(true);
  await h.reconcile(sandbox);
  assert.equal(h.confirmations.length, 1);
  for (const detail of ['"/data" as read-only', '"/out" to writable', "Add fixture member", "interrupts processes"]) {
    assert.ok(h.confirmations[0].includes(detail));
  }
  const calls = h.calls.filter(c => c.args[0] === "reconcile-workspace");
  assert.equal(calls.length, 2);
  assert.equal(calls[1].args[calls[1].args.indexOf("--plan") + 1], grant.plan_id);
  assert.equal(calls[0].args[calls[0].args.indexOf("--request") + 1], calls[1].args[calls[1].args.indexOf("--request") + 1]);
});

for (const hasUI of [true, false]) {
  test(`pure mount reductions never prompt, even with sandbox recreation (UI: ${hasUI})`, async t => {
    const h = await harness(t);
    await h.start();
    h.ctx.hasUI = hasUI;
    h.responses.push({ ...plan, auto_confirm: true, changes: [
      { action: "remove", resource: "sandbox_mount", path: "/out", summary: "remove /out" },
      { action: "replace", resource: "sandbox_mount", path: "/data", summary: "restrict /data to read-only" },
      { action: "recreate", resource: "sandbox", summary: "recreate sandbox" },
    ] }, { ok: true });
    const result = await h.reconcile({ additional_mounts: [{ path: "/data" }], ports: [] });
    assert.equal(JSON.parse(result.content[0].text).ok, true);
    assert.deepEqual(h.confirmations, []);
    assert.equal(h.notices.some(n => n.includes("recreates the sandbox")), hasUI);
  });

  test(`a replacement mount grant cannot inherit auto-confirm (UI: ${hasUI})`, async t => {
    const h = await harness(t);
    await h.start();
    h.ctx.hasUI = hasUI;
    h.responses.push({ ...plan, auto_confirm: true }, { reconfirm_required: true, reason: "plan_changed", plan: grant });
    if (hasUI) {
      const result = await h.reconcile(sandbox);
      assert.equal(JSON.parse(result.content[0].text).cancelled, true);
      assert.match(h.confirmations[0], /Workspace plan changed[\s\S]*"\/out" to writable/);
    } else {
      await assert.rejects(h.reconcile(sandbox), /requires an interactive confirmation channel/);
    }
    assert.equal(h.calls.filter(c => c.args[0] === "reconcile-workspace").length, 2);
  });
}

test("changed plans require renewed confirmation and use the new plan ID", async (t) => {
  const h = await harness(t);
  await h.start();
  const changed = { ...plan, plan_id: "plan-two", warnings: ["Changed observation"] };
  h.responses.push(plan, { reconfirm_required: true, reason: "plan_changed", plan: changed }, { ok: true, worktrees_added: 1 });
  h.approvals.push(true, true);
  await h.reconcile();
  assert.equal(h.confirmations.length, 2);
  assert.ok(h.confirmations[1].includes("Changed observation"));
  assert.ok(h.calls.at(-1)?.args.includes("plan-two"));
  assert.deepEqual(h.messages, ["/radar-reload-workspace-resources"]);
});

test("partial reconciliation retains progress and queues a resource reload", async (t) => {
  const h = await harness(t);
  await h.start();
  h.responses.push({ ...plan, auto_confirm: true }, { ok: false, retryable: true, worktrees_added: 1, sandbox_reconciled: false });
  const result = await h.reconcile();
  assert.ok(result.content[0].text.includes("1 worktree added"));
  assert.ok(result.content[0].text.includes("Re-inspect and retry"));
  assert.deepEqual(h.messages, ["/radar-reload-workspace-resources"]);
});

test("unknown reconciliation outcome never redispatches or silently replans", async t => {
  const h = await harness(t);
  await h.start();
  h.responses.push(plan, new Error("fixture native reply lost; outcome unknown"), { ...plan, plan_id: "must-not-replan" }, { ok: true });
  h.approvals.push(true);
  await assert.rejects(h.reconcile(), /fixture native reply lost; outcome unknown/);
  const calls = h.calls.filter(call => call.args[0] === "reconcile-workspace");
  assert.equal(calls.length, 2, "only the accepted preview and single apply may execute");
  assert.ok(calls[0].args.includes("--preview"));
  assert.equal(calls[1].args.includes("--preview"), false);
  assert.ok(calls[1].args.includes(plan.plan_id));
  assert.equal(h.responses.length, 2, "ambiguous apply must not consume a new plan or result");
  assert.equal(h.confirmations.length, 1);
  assert.deepEqual(h.messages, [], "unknown outcome must not claim completed resource changes");
});

// Exercise the installed Pi runtime's real UI wrapper, not a hand-written
// approximation of its prompt lifecycle. No model, terminal, or host access.
function promptUI(h: Awaited<ReturnType<typeof harness>>, ui: Record<string, any>) {
  const runner = new ExtensionRunner(
    [{ path: "radar-fixture", handlers: h.hooks } as any],
    {} as any, h.root, h.ctx.sessionManager as any, {} as any,
  );
  runner.setUIContext(ui as any, "tui");
  return runner.getUIContext();
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}

const tick = () => new Promise<void>(resolve => setImmediate(resolve));
const success = { code: 0, stdout: "", stderr: "" };

for (const running of [false, true]) {
  test(`prompt close restores ${running ? "busy" : "idle"}`, async t => {
    const h = await harness(t);
    await h.start();
    if (running) await h.emit("agent_start");
    await h.emit("ui_prompt_start", { title: "Sensitive title", kind: "confirm" });
    assert.equal(h.activities().at(-1), "waiting");
    await h.emit("ui_prompt_end");
    assert.equal(h.activities().at(-1), running ? "busy" : "idle");
    assert.ok(h.calls.every(call => !call.args.includes("Sensitive title")));
  });
}

test("settlement and new runs cannot overwrite an open prompt", async t => {
  const h = await harness(t);
  await h.start();
  await h.emit("agent_start");
  await h.emit("ui_prompt_start");
  await h.emit("agent_settled");
  await h.emit("agent_start");
  await h.emit("agent_settled");
  assert.deepEqual(h.activities(), ["idle", "busy", "waiting"]);
  await h.emit("ui_prompt_end");
  assert.equal(h.activities().at(-1), "idle");
});

for (const reason of ["quit", "reload", "new", "resume", "fork"]) {
  test(`shutdown (${reason}) clears waiting and ignores late events`, async t => {
    const h = await harness(t);
    await h.start();
    await h.emit("agent_start");
    await h.emit("ui_prompt_start");
    await h.emit("session_shutdown", { reason });
    await h.emit("ui_prompt_end");
    await h.emit("ui_prompt_start");
    await h.emit("agent_start");
    assert.deepEqual(h.activities(), ["idle", "busy", "waiting", "idle"]);
  });
}

test("concurrent prompt notifications publish in order without blocking prompt UI", async t => {
  const h = await harness(t);
  await h.start();
  await h.emit("agent_start");
  const release = deferred<typeof success>();
  h.activityExec(async state => state === "waiting" ? release.promise : success);
  const ui = promptUI(h, { confirm: async () => true });
  // Native prompt lifecycle is fire-and-forget even while publication stalls.
  assert.equal(await ui.confirm("Approve?", "Fixture"), true);
  await tick();
  assert.equal(h.activities().at(-1), "waiting");
  const settled = h.emit("agent_settled");
  release.resolve(success);
  await settled;
  assert.deepEqual(h.activities(), ["idle", "busy", "waiting", "busy", "idle"]);
});

for (const failure of ["throw", "nonzero"]) {
  test(`activity ${failure} failure does not break prompts and can retry`, async t => {
    const h = await harness(t);
    await h.start();
    h.activityExec(async () => {
      if (failure === "throw") throw Error("unavailable");
      return { ...success, code: 1 };
    });
    await h.emit("ui_prompt_start");
    h.activityExec(async () => success);
    await h.emit("ui_prompt_start");
    await h.emit("ui_prompt_end");
    assert.deepEqual(h.activities(), ["idle", "waiting", "waiting", "idle"]);
    for (const call of h.calls.filter(call => call.args[0] === "activity")) {
      assert.equal(call.options.timeout, 5000);
      assert.equal(call.options.signal, undefined);
    }
  });
}

for (const kind of ["confirm", "select", "input", "editor", "custom"]) {
  for (const outcome of ["accepted", "cancelled", "timeout", "error"]) {
    test(`Pi ${kind} ${outcome} closes waiting`, async t => {
      const h = await harness(t);
      await h.start();
      await h.emit("agent_start");
      const prompt = deferred<any>();
      const ui = promptUI(h, { [kind]: () => prompt.promise });
      const result = (ui as any)[kind]("Fixture", "Fixture");
      // Install rejection handling before rejecting the fake UI operation.
      const checked = outcome === "error" ? assert.rejects(result, /prompt failed/) : result;
      await tick();
      assert.equal(h.activities().at(-1), "waiting");
      if (outcome === "error") prompt.reject(Error("prompt failed"));
      else prompt.resolve(outcome === "accepted" ? true : undefined);
      await checked;
      await tick();
      assert.equal(h.activities().at(-1), "busy");
    });
  }
}

test("Pi coalesces overlapping prompts until the last one closes", async t => {
  const h = await harness(t);
  await h.start();
  const first = deferred<boolean>();
  const second = deferred<string | undefined>();
  const ui = promptUI(h, { confirm: () => first.promise, input: () => second.promise });
  const a = ui.confirm("First", "Fixture");
  const b = ui.input("Second");
  await tick();
  assert.deepEqual(h.activities(), ["idle", "waiting"]);
  first.resolve(true);
  await a;
  await tick();
  assert.deepEqual(h.activities(), ["idle", "waiting"]);
  second.resolve(undefined);
  await b;
  await tick();
  assert.deepEqual(h.activities(), ["idle", "waiting", "idle"]);
});

test("child startup and shutdown cannot clear a busy parent", async t => {
  const h = await harness(t);
  await h.start();
  await h.emit("agent_start");
  const child = h.peer();
  await child.start();
  assert.equal(child.tools.size, 6, "child workspace tools remain available");
  assert.equal(h.activities().at(-1), "busy", "child startup must not publish idle over its parent");
  await child.emit("session_shutdown");
  assert.equal(h.activities().at(-1), "busy", "child disposal must not clear its parent");
  await h.emit("agent_settled");
  assert.equal(h.activities().at(-1), "idle");
});

test("parent settlement stays busy until the last background child settles", async t => {
  const h = await harness(t);
  await h.start();
  await h.emit("agent_start");
  const first = h.peer();
  const second = h.peer();
  await first.start();
  await second.start();
  await first.emit("agent_start");
  await second.emit("agent_start");
  await h.emit("agent_settled");
  assert.equal(h.activities().at(-1), "busy");
  await first.emit("agent_settled");
  await first.emit("session_shutdown");
  assert.equal(h.activities().at(-1), "busy");
  await second.emit("agent_settled");
  assert.equal(h.activities().at(-1), "idle");
  // Retained child sessions can resume without a new session_start.
  await second.emit("agent_start");
  assert.equal(h.activities().at(-1), "busy");
  await second.emit("agent_settled");
  assert.equal(h.activities().at(-1), "idle");
});

test("waiting spans sessions and closing the last prompt restores a busy child", async t => {
  const h = await harness(t);
  await h.start();
  const child = h.peer();
  await child.start();
  await child.emit("agent_start");
  await h.emit("ui_prompt_start");
  await child.emit("ui_prompt_start");
  await h.emit("ui_prompt_end");
  assert.equal(h.activities().at(-1), "waiting");
  await child.emit("ui_prompt_end");
  assert.equal(h.activities().at(-1), "busy");
  await h.emit("ui_prompt_start");
  await child.emit("agent_settled");
  await child.emit("session_shutdown");
  assert.equal(h.activities().at(-1), "waiting");
  await h.emit("ui_prompt_end");
  assert.equal(h.activities().at(-1), "idle");
});

test("prompt identities belong to real per-session lifetimes, not busy/idle or retries", async t => {
  const h = await harness(t);
  await h.start();
  const ids = () => {
    const args = h.calls.filter(call => call.args[0] === "activity").at(-1)!.args;
    return args.flatMap((arg, index) => arg === "--prompt-id" ? [args[index + 1]] : []).sort();
  };
  await h.emit("ui_prompt_start", { title: "Private prompt" });
  const first = ids();
  assert.equal(first.length, 1);
  assert.match(first[0], /^[0-9a-f-]{36}$/);
  await h.emit("ui_prompt_start");
  await h.emit("agent_start");
  await h.emit("agent_settled");
  assert.deepEqual(ids(), first);
  const child = h.peer();
  await child.start();
  assert.deepEqual(ids(), first);
  await child.emit("ui_prompt_start");
  const both = ids();
  assert.equal(both.length, 2);
  assert.ok(both.includes(first[0]));
  await child.emit("ui_prompt_end");
  assert.deepEqual(ids(), first, "ending a child prompt must not replace the parent's identity");
  await h.emit("ui_prompt_end");
  assert.deepEqual(ids(), []);
  await h.emit("ui_prompt_start");
  assert.equal(ids().length, 1);
  assert.notEqual(ids()[0], first[0], "same-pane recurrence needs a new identity");
  assert.ok(h.calls.every(call => !call.args.includes("Private prompt")));
});

for (const outcome of ["success", "error", "cancelled"]) {
  test(`child ${outcome} settlement clears only its own activity`, async t => {
    const h = await harness(t);
    await h.start();
    const child = h.peer();
    await child.start();
    await child.emit("agent_start");
    await child.emit("agent_settled", { aborted: outcome === "cancelled", reason: outcome });
    assert.equal(h.activities().at(-1), "idle");
    await h.emit("agent_start");
    await child.emit("session_shutdown");
    const count = h.activities().length;
    await child.emit("session_shutdown");
    await child.emit("agent_start");
    await child.emit("agent_settled");
    await child.emit("ui_prompt_start");
    assert.equal(h.activities().length, count, "a stopped child cannot publish again");
    assert.equal(h.activities().at(-1), "busy");
  });
}

test("sessions share the publication queue even when a prompt update stalls", async t => {
  const h = await harness(t);
  await h.start();
  const child = h.peer();
  await child.start();
  await child.emit("agent_start");
  const release = deferred<typeof success>();
  const completed: string[] = [];
  h.activityExec(async state => {
    if (state === "waiting") await release.promise;
    completed.push(state);
    return success;
  });
  const waiting = h.emit("ui_prompt_start");
  await tick();
  const childSettled = child.emit("agent_settled");
  const childResumed = child.emit("agent_start");
  const stopped = h.emit("session_shutdown");
  await tick();
  // Neither the child's transitions nor parent shutdown may overtake the
  // pending waiting write. Shutdown must restore the child's busy state.
  try {
    assert.deepEqual(completed, []);
  } finally {
    release.resolve(success);
  }
  await Promise.all([waiting, childSettled, childResumed, stopped]);
  assert.deepEqual(completed, ["waiting", "busy"]);
  await child.emit("agent_settled");
  assert.equal(h.activities().at(-1), "idle");
});

test("a failed publication can be retried by a different session", async t => {
  const h = await harness(t);
  await h.start();
  const child = h.peer();
  await child.start();
  await child.emit("agent_start");
  h.activityExec(async () => ({ ...success, code: 1 }));
  await h.emit("ui_prompt_start");
  h.activityExec(async () => success);
  const before = h.activities().length;
  await child.emit("agent_settled");
  assert.equal(h.activities().length, before + 1);
  assert.equal(h.activities().at(-1), "waiting", "retry the aggregate, not the child's idle");
  await h.emit("ui_prompt_end");
  assert.equal(h.activities().at(-1), "idle");
});

test("independent module loads and replacement sessions share activity", async t => {
  const h = await harness(t);
  await h.start();
  await h.emit("agent_start");
  const independentModule = new URL("../../extensions/pi-radar/index.ts?activity-fixture", import.meta.url).href;
  const { default: independentlyLoadedRadar } = await import(independentModule);
  assert.notEqual(independentlyLoadedRadar, radar, "exercise distinct module instances");
  const child = h.peer(independentlyLoadedRadar);
  await child.start();
  assert.equal(h.activities().at(-1), "busy");
  await child.emit("agent_start");
  await h.emit("session_shutdown", { reason: "reload" });
  const replacement = h.peer();
  await replacement.start();
  assert.equal(h.activities().at(-1), "busy");
  await replacement.emit("session_shutdown");
  await child.emit("session_shutdown");
  assert.equal(h.activities().at(-1), "idle");
  const fresh = h.peer(independentlyLoadedRadar);
  await fresh.start();
  assert.equal(h.activities().at(-1), "idle", "no contributions survive disposal");
});

test("Radar's reconciliation confirmation is observed through native Pi hooks", async t => {
  const h = await harness(t);
  await h.start();
  await h.emit("agent_start");
  const approval = deferred<boolean>();
  const ui = promptUI(h, { ...h.ctx.ui, confirm: () => approval.promise });
  h.ctx.ui = ui as any;
  h.responses.push({ workspace_name: "fixture", changes: [{ action: "add", resource: "worktree", summary: "Add worktree" }] });
  const result = h.reconcile();
  await tick();
  assert.equal(h.activities().at(-1), "waiting");
  approval.resolve(false);
  assert.equal((await result).details.cancelled, true);
  await tick();
  assert.equal(h.activities().at(-1), "busy");
});


test("documentation uses the host CLI and versioned sources, not routed file tools", async (t) => {
  const h = await harness(t);
  await h.start();
  h.failInspection(); // Documentation must not need healthy workspace resources.
  process.env.RADAR_BINARY = "/host path/radar";
  const tool = h.tools.get("radar_documentation");
  const signal = new AbortController().signal;
  const result = await tool.execute("docs", {}, signal, undefined, h.ctx);
  assert.equal(result.details.version, "v1.2.3");
  assert.deepEqual(JSON.parse(result.content[0].text), result.details);
  assert.deepEqual(h.calls.at(-1), {binary: "/host path/radar", args: ["documentation", "--json"], options: {signal, timeout: 5000}});
  const document = {source: "docs/configuration.md", title: "Configuration", content: "# Configuration"};
  h.setDocumentationResponse({code: 0, stdout: JSON.stringify({version: "v1.2.3", commit: "abc", document}), stderr: ""});
  assert.deepEqual((await tool.execute("docs", {topic: document.source}, signal)).details.document, document);
  assert.deepEqual(h.calls.at(-1)?.args, ["documentation", "--json", "--topic", document.source]);
  assert.ok(tool.promptGuidelines.some((line: string) => line.includes("consult radar_documentation before answering")));
  assert.equal(h.confirmations.length, 0);
});

test("documentation fails clearly for an old CLI, malformed data and cancellation", async (t) => {
  const h = await harness(t);
  await h.start();
  const tool = h.tools.get("radar_documentation");
  for (const response of [
    {code: 2, stdout: "", stderr: "unknown command"},
    {code: 0, stdout: "not JSON", stderr: ""},
    {code: 0, stdout: "null", stderr: ""},
    {code: 0, stdout: "{}", stderr: ""},
    {code: 130, stdout: "", stderr: "aborted"},
  ]) {
    h.setDocumentationResponse(response);
    await assert.rejects(tool.execute("docs", {}, undefined), /radar_documentation/);
  }
  h.setDocumentationResponse({code: 0, stdout: JSON.stringify({version: "v1.2.3", commit: "abc", document: {source: "wrong", title: "Wrong", content: "text"}}), stderr: ""});
  await assert.rejects(tool.execute("docs", {topic: "docs/configuration.md"}), /invalid documentation response/);
});

for (const reason of ["startup", "new", "resume", "fork", "reload"]) {
  test(`workspace notice follows session activation (${reason}) without a callable introduction`, async t => {
    const h = await harness(t);
    h.ctx.mode = "tui";
    await h.emit("session_start", { reason });
    await h.emit("session_start", { reason });
    await h.resources();
    await h.resources("reload");
    assert.deepEqual(h.notices, reason === "reload" ? [] : [
      "Radar workspace attached. Run `radar` in another terminal to open the task dashboard.",
    ]);
    assert.deepEqual([...h.commands.keys()], ["radar-reload-workspace-resources"]);
    assert.deepEqual([...h.tools.keys()], ["radar_clone_repository", "radar_open_resource", "radar_documentation", "radar_workspace_context", "radar_repository_refs", "radar_reconcile_workspace"]);
    assert.deepEqual(h.confirmations, []);
    assert.deepEqual(h.messages, []);
  });
}

test("interactive sessions outside Radar workspaces have no attachment notice", async t => {
  const h = await harness(t, false);
  h.ctx.mode = "tui";
  await h.start();
  await h.resources();
  assert.deepEqual(h.notices, []);
  assert.equal(h.commands.size, 0);
  assert.equal(h.tools.size, 0);
});


test("an attached sandbox requires an acknowledged routing provider, including in an existing host session", async t => {
  const h=await harness(t);
  await h.start();
  h.setContext({registered:true,workspace_path:h.root,members:[],sandbox:{name:"required-runtime",shared_directory_ready:false}});
  await h.resources();
  assert.deepEqual(h.sandboxRequests,["required-runtime"]);
  const block=await h.emit("tool_call",{toolName:"bash"});
  assert.equal(block.block,true);
  const shell=await h.emit("user_bash",{});
  await assert.rejects(shell.operations.exec(),/Required pi-sbx/);
  assert.equal(await h.emit("tool_call",{toolName:"radar_workspace_context"}),undefined);
  h.acceptSandbox(true);
  await h.resources("reload");
  assert.equal(await h.emit("tool_call",{toolName:"bash"}),undefined);
});

const clonePreview = {
  plan_id: "clone-plan", remote: "https://github.com/acme/app.git",
  repository_dir: "/sources", destination: "/sources/app", repository: "/sources/app",
  status: "clone", requires_confirmation: true, auto_confirm: true,
};
const openPreview = {
  plan_id: "open-plan", requires_confirmation: true, auto_confirm: true,
  resources: [
    { id: "github:open:pr:acme/app:123:changes", label: "PR #123 — Changes", url: "https://github.com/acme/app/pull/123/files" },
    { id: "github:open:pr:acme/app:123:overview", label: "PR #123 — Overview", url: "https://github.com/acme/app/pull/123" },
  ],
};
const hostJSON = (value: unknown) => ({ code: 0, stdout: JSON.stringify(value), stderr: "" });

for (const command of ["clone-repository", "open-resource"]) {
  const toolName = "radar_" + command.replaceAll("-", "_");
  const preview = command === "clone-repository" ? clonePreview : openPreview;
  const request = command === "clone-repository"
    ? { repository: "https://github.com/acme/app.git", destination: "/sources/app" }
    : { resource_ids: openPreview.resources.map(item => item.id) };

  test(`${toolName} confirms the exact batch/clone despite auto_confirm and uses fixed host argv`, async t => {
    const h = await harness(t);
    await h.start();
    h.ctx.cwd = join(h.root, "member", "src");
    process.env.RADAR_BINARY = "/trusted/radar";
    const controller = new AbortController();
    const result = command === "clone-repository" ? { ok: true, status: "cloned", repository: "/sources/app" }
      : { ok: true, results: openPreview.resources.map(item => ({ id: item.id, url: item.url, status: "launch_requested" })) };
    h.hostResponses.push(hostJSON(preview), hostJSON(result));
    h.approvals.push(true);
    const tool = h.tools.get(toolName);
    assert.equal(tool.executionMode, "sequential");
    assert.equal(tool.parameters.additionalProperties, false);
    const response = await tool.execute("host", request, controller.signal, undefined, h.ctx);
    assert.deepEqual(response.details.result, result);
    assert.equal(h.confirmations.length, 1);
    for (const value of command === "clone-repository" ? [clonePreview.remote, clonePreview.repository_dir, clonePreview.destination]
      : openPreview.resources.map(item => item.url)) assert.ok(h.confirmations[0].includes(value));
    const calls = h.calls.filter(call => call.args[0] === command);
    assert.equal(calls.length, 2);
    assert.deepEqual(calls[0].args, [command, "--workspace", h.ctx.cwd, "--request", JSON.stringify(request), "--json", "--preview"]);
    assert.deepEqual(calls[1].args, [command, "--workspace", h.ctx.cwd, "--request", JSON.stringify(request), "--json", "--plan", preview.plan_id]);
    for (const call of calls) {
      assert.equal(call.binary, "/trusted/radar");
      assert.equal(call.options.signal, controller.signal);
      assert.equal(call.options.env, undefined);
    }
  });

  for (const feedback of [false, true]) for (const mode of ["headless", "declined", "cancelled"]) {
    test(`${toolName} refuses ${mode} approval without apply or fallback (feedback=${feedback})`, async t => {
      const h = await harness(t);
      await h.start();
      if (feedback) {
        h.tools.set("mcp__linear__save_issue", { name: "mcp__linear__save_issue", exposure: "direct" });
        h.setContext({ registered: true, workspace_path: h.root, members: [], feedback: true });
        await h.resources();
        assert.ok(h.tools.has("radar_diagnostics")); // Feedback policy is active; host approval is still separate.
      }
      h.hostResponses.push(hostJSON(preview));
      const controller = new AbortController();
      if (mode === "headless") h.ctx.hasUI = false;
      if (mode === "cancelled") h.ctx.ui.confirm = async () => { controller.abort(); return true; };
      const call = h.tools.get(toolName).execute("host", request, controller.signal, undefined, h.ctx);
      if (mode === "headless") await assert.rejects(call, /interactive confirmation/);
      else if (mode === "cancelled") await assert.rejects(call, /abort/i);
      else assert.equal(JSON.parse((await call).content[0].text).cancelled, true);
      const calls = h.calls.filter(call => call.args[0] === command);
      assert.equal(calls.length, 1);
      assert.ok(calls[0].args.includes("--preview"));
      assert.equal(h.messages.length, 0);
    });
  }

  test(`${toolName} stops on invalid preview, CLI error, or drift without automatic retries`, async t => {
    const h = await harness(t);
    await h.start();
    const tool = h.tools.get(toolName);
    for (const response of [hostJSON({ ...preview, requires_confirmation: "true" }), { code: 0, stdout: "not JSON", stderr: "" },
      { code: 1, stdout: "", stderr: "validation failed" }]) {
      h.hostResponses.push(response);
      await assert.rejects(tool.execute("host", request, undefined, undefined, h.ctx));
    }
    assert.equal(h.confirmations.length, 0);
    h.hostResponses.push(hostJSON(preview), { code: 1, stdout: "", stderr: "plan changed; preview and confirm again" });
    h.approvals.push(true);
    await assert.rejects(tool.execute("host", request, undefined, undefined, h.ctx), /plan changed/);
    assert.equal(h.calls.filter(call => call.args[0] === command).length, 5);
    assert.equal(h.confirmations.length, 1);
  });
}

test("clone returns verified reuse without prompting, including headless sessions", async t => {
  const h = await harness(t);
  await h.start();
  h.ctx.hasUI = false;
  h.hostResponses.push(hostJSON({ ...clonePreview, status: "reused", requires_confirmation: false, repository: "/sources/custom" }));
  const response = await h.tools.get("radar_clone_repository").execute("clone", { repository: clonePreview.remote, destination: clonePreview.destination }, undefined, undefined, h.ctx);
  assert.equal(response.details.result.status, "reused");
  assert.equal(response.details.result.repository, "/sources/custom");
  assert.equal(h.confirmations.length, 0);
  assert.equal(h.calls.filter(call => call.args[0] === "clone-repository").length, 1);
});

test("opening cannot substitute targets or auto-confirm and preserves partial results", async t => {
  const h = await harness(t);
  await h.start();
  const tool = h.tools.get("radar_open_resource");
  const request = { resource_ids: openPreview.resources.map(item => item.id) };
  for (const resources of [[], [openPreview.resources[0]], [{ ...openPreview.resources[0], id: "other-task" }],
    [{ ...openPreview.resources[0], url: "file:///tmp/page.html" }],
    [openPreview.resources[0], openPreview.resources[0]]]) {
    h.hostResponses.push(hostJSON({ ...openPreview, resources }));
    await assert.rejects(tool.execute("open", request, undefined, undefined, h.ctx), /invalid preview/);
  }
  h.hostResponses.push(hostJSON({ ...openPreview, requires_confirmation: false }));
  await assert.rejects(tool.execute("open", request, undefined, undefined, h.ctx), /invalid preview/);
  assert.equal(h.confirmations.length, 0);
  const partial = { ok: false, results: [
    { id: openPreview.resources[0].id, url: openPreview.resources[0].url, status: "launch_requested" },
    { id: openPreview.resources[1].id, url: openPreview.resources[1].url, status: "failed", error: "launcher failed" },
  ] };
  h.hostResponses.push(hostJSON(openPreview), hostJSON(partial));
  h.approvals.push(true);
  const response = await tool.execute("open", request, undefined, undefined, h.ctx);
  assert.deepEqual(response.details.result, partial);
  assert.equal(h.confirmations.length, 1);
});

test("each resource-opening batch needs a new confirmation", async t => {
  const h = await harness(t);
  await h.start();
  const tool = h.tools.get("radar_open_resource");
  const request = { resource_ids: openPreview.resources.map(item => item.id) };
  h.hostResponses.push(hostJSON(openPreview), hostJSON({ ok: true, results: [] }), hostJSON(openPreview));
  h.approvals.push(true, false);
  await tool.execute("first", request, undefined, undefined, h.ctx);
  const second = await tool.execute("second", request, undefined, undefined, h.ctx);
  assert.equal(second.details.result.cancelled, true);
  assert.equal(h.confirmations.length, 2);
  assert.equal(h.calls.filter(call => call.args[0] === "open-resource").length, 3);
});

test("lifecycle hooks use a fresh resource projection while explicit context stays complete", async t => {
  const h = await harness(t);
  await h.start();
  await h.resources();
  await h.prompt();
  const lifecycle = h.calls.filter(call => call.args[0] === "workspace-context" && !call.args.includes("--registration-only"));
  assert.equal(lifecycle.length, 2);
  assert.ok(lifecycle.every(call => call.args.includes("--resources-only")));
  await h.tools.get("radar_workspace_context").execute("inspect", {}, undefined, undefined, h.ctx);
  assert.ok(!h.calls.at(-1)?.args.includes("--resources-only"));
  await h.resources("reload");
  assert.ok(h.calls.at(-1)?.args.includes("--resources-only"));
});

test("failed lifecycle refresh blocks ordinary routing until fresh workspace state is available", async t => {
  const h = await harness(t);
  await h.start();
  await h.resources();
  h.failInspection();
  await h.resources("reload");
  const result = await h.emit("tool_call", { toolName: "bash" });
  assert.equal(result?.block, true);
  const repair = await h.emit("tool_call", { toolName: "radar_workspace_context" });
  assert.equal(repair, undefined);
});


test("feedback purpose and originating context reach every prompt after resource reload", async t => {
  const h = await harness(t);
  h.tools.set("mcp__linear__save_issue", { name: "mcp__linear__save_issue" });
  h.setContext({ registered: true, feedback: true, feedback_origin: "/work/origin", workspace_path: h.root, members: [] });
  await h.start();
  await h.resources();
  for (const reason of ["startup", "reload"]) {
    await h.resources(reason);
    const prompt = (await h.prompt()).systemPrompt;
    assert.ok(prompt.includes("Radar feedback workspace"));
    assert.ok(prompt.includes("/work/origin"));
    assert.ok(prompt.includes("radar-f46332010943"));
    assert.ok(prompt.includes("Radar fixture instructions"));
  }
  assert.ok(h.tools.has("radar_diagnostics"));
  h.tools.delete("mcp__linear__save_issue");
  assert.ok((await h.prompt()).systemPrompt.includes("feedback is disabled"));
});
