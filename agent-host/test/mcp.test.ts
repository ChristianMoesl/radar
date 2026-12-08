import assert from "node:assert/strict";
import { createServer } from "node:http";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import {
  McpAuthenticationError,
  McpServices,
  type McpToolSelection,
} from "../src/mcp.ts";
import { jiraRead } from "../examples/jira-mcp.ts";
import { datadogRead, validateDatadogReads } from "../examples/datadog-mcp.ts";

// Only the loopback fixture bypasses the external-network proxy.
process.env.NO_PROXY = [process.env.NO_PROXY, "127.0.0.1", "localhost"]
  .filter(Boolean)
  .join(",");
process.env.no_proxy = process.env.NO_PROXY;

async function fixture(oauth = false) {
  const directory = await mkdtemp(join(tmpdir(), "radar-mcp-"));
  let origin = "",
    token = "fixture-access-0",
    refreshes = 0,
    registrations = 0,
    calls = 0,
    requests = 0,
    extraTool = false,
    missingRead = false,
    duplicateRead = false,
    expire = false,
    revoked: "invalid_grant" | "invalid_client" | undefined,
    registrationName = "",
    forbidden = false,
    toolError = false,
    partial = false;
  const server = createServer(async (request, response) => {
    const send = (value: unknown, status = 200) => {
      response.writeHead(status, { "content-type": "application/json" });
      response.end(JSON.stringify(value));
    };
    let body = "";
    for await (const chunk of request) body += chunk;
    if (request.url?.startsWith("/.well-known/oauth-protected-resource"))
      return send({
        resource: `${origin}/mcp`,
        authorization_servers: [origin],
        scopes_supported: ["read"],
      });
    if (request.url === "/.well-known/oauth-authorization-server")
      return send({
        issuer: origin,
        authorization_endpoint: `${origin}/authorize`,
        token_endpoint: `${origin}/token`,
        registration_endpoint: `${origin}/register`,
        response_types_supported: ["code"],
        grant_types_supported: ["authorization_code", "refresh_token"],
        code_challenge_methods_supported: ["S256"],
        token_endpoint_auth_methods_supported: ["none"],
      });
    if (request.url === "/register") {
      registrations++;
      registrationName = JSON.parse(body).client_name;
      return send(
        { ...JSON.parse(body), client_id: "fixture-public-client" },
        201,
      );
    }
    if (request.url === "/token") {
      if (new URLSearchParams(body).get("grant_type") === "refresh_token") {
        if (revoked) return send({ error: revoked, error_description: "private revoked credential response" }, 400);
        refreshes++;
        token = `fixture-access-${refreshes}`;
        expire = false;
      }
      return send({
        access_token: token,
        refresh_token: `fixture-refresh-${refreshes}`,
        token_type: "Bearer",
        expires_in: 3600,
        scope: "read",
      });
    }
    if (request.url !== "/mcp") return send({}, 404);
    if (request.method === "DELETE") {
      response.writeHead(204);
      response.end();
      return;
    }
    if (request.method === "GET") return send({}, 405);
    if (
      oauth &&
      (expire || request.headers.authorization !== `Bearer ${token}`)
    ) {
      response.writeHead(401, {
        "content-type": "application/json",
        "www-authenticate": `Bearer resource_metadata="${origin}/.well-known/oauth-protected-resource"`,
      });
      response.end(JSON.stringify({ secret: "private provider error" }));
      return;
    }
    if (forbidden) return send({ secret: "private forbidden body" }, 403);
    const message = JSON.parse(body);
    requests++;
    if (message.id === undefined) {
      response.writeHead(202);
      response.end();
      return;
    }
    let result: unknown;
    switch (message.method) {
      case "initialize":
        result = {
          protocolVersion: "2025-11-25",
          capabilities: { tools: {} },
          serverInfo: { name: "fixture", version: "1" },
        };
        break;
      case "tools/list":
        const read = {
          name: "read",
          inputSchema: {
            type: "object",
            properties: {},
          },
          annotations: { readOnlyHint: true },
        };
        result = message.params?.cursor
          ? {
              tools: [
                {
                  name: "second",
                  inputSchema: { type: "object", properties: {} },
                  annotations: { readOnlyHint: false },
                },
                ...(extraTool ? [{ ...read, name: "new_read" }] : []),
              ],
            }
          : {
              tools: [
                ...(!missingRead ? [read] : []),
                ...(duplicateRead ? [read] : []),
              ],
              nextCursor: "page-two",
            };
        break;
      case "tools/call":
        calls++;
        result = {
          content: [{ type: "text", text: "bounded evidence" }],
          structuredContent: { value: message.params.arguments.value },
          ...(toolError ? { isError: true } : {}),
          ...(partial ? { _meta: { partial: true } } : {}),
        };
        break;
      default:
        return send({
          jsonrpc: "2.0",
          id: message.id,
          error: { code: -32601, message: "unsupported" },
        });
    }
    send({ jsonrpc: "2.0", id: message.id, result });
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  origin = `http://127.0.0.1:${(server.address() as { port: number }).port}`;
  const config = join(directory, "mcp.json");
  await writeFile(
    config,
    JSON.stringify({
      mcpServers: {
        fixture: { url: `${origin}/mcp`, oauth: { callbackPort: 0 } },
      },
    }),
  );
  const paths = { config, state: join(directory, "state") };
  const clients: McpServices[] = [];
  return {
    paths,
    client: (selection?: unknown) => {
      const client = new McpServices(paths, selection);
      clients.push(client);
      return client;
    },
    expire: () => {
      expire = true;
    },
    forbid: () => {
      forbidden = true;
    },
    revoke: (reason: "invalid_grant" | "invalid_client") => { revoked = reason; expire = true; },
    registrationName: () => registrationName,
    failTool: () => {
      toolError = true;
    },
    partial: () => {
      partial = true;
    },
    changeTools: (change: "extra" | "missing" | "duplicate") => {
      extraTool = change === "extra";
      missingRead = change === "missing";
      duplicateRead = change === "duplicate";
    },
    counters: () => ({ calls, requests, refreshes, registrations }),
    close: async () => {
      await Promise.all(clients.map((c) => c.close()));
      server.closeAllConnections();
      await new Promise<void>((done) => server.close(() => done()));
      await rm(directory, { recursive: true, force: true });
    },
  };
}

test("MCP negotiates HTTP, follows tool pages, bounds calls and redacts tool/server errors", async () => {
  const f = await fixture();
  try {
    const client = f.client();
    assert.deepEqual(
      (await client.tools("fixture")).map((t) => t.name),
      ["read", "second"],
    );
    assert.deepEqual(
      await client.json("fixture", "read", { value: "evidence" }),
      { value: "evidence" },
    );
    const before = f.counters().calls;
    await assert.rejects(
      client.call("fixture", "second", {}, undefined, true),
      /MCP fixture request failed/,
    );
    await assert.rejects(
      client.call("fixture", "unknown", {}),
      /MCP fixture request failed/,
    );
    assert.equal(f.counters().calls, before);
    f.partial();
    await assert.rejects(client.json("fixture", "read", {}), /partial JSON/);
    f.failTool();
    await assert.rejects(
      client.call("fixture", "read", {}),
      /MCP fixture request failed/,
    );
    f.forbid();
    await assert.rejects(
      client.tools("fixture"),
      (error) => !String(error).includes("private forbidden"),
    );
  } finally {
    await f.close();
  }
});

test("explicit MCP selections filter schemas and deny excluded dispatch before connecting", async () => {
  const f = await fixture();
  try {
    const selection: McpToolSelection[] = [{ server: "fixture", tools: ["read"] }];
    const client = f.client(selection);
    selection[0]!.tools.push("second");
    selection.push({ server: "alias", tools: ["read"] });
    assert.deepEqual((await client.tools("fixture")).map((tool) => tool.name), ["read"]);
    assert.deepEqual(await client.json("fixture", "read", { value: "evidence" }), { value: "evidence" });
    const before = f.counters();
    for (const [server, tool] of [
      ["fixture", "second"], ["fixture", "guessed"], ["alias", "read"],
    ] as const)
      await assert.rejects(
        async () => client.call(server, tool, {}, undefined, false),
        /not explicitly selected/,
      );
    await assert.rejects(async () => client.tools("alias"), /not explicitly selected/);
    assert.deepEqual(f.counters(), before, "denied calls must not even initialize an MCP connection");

    const denied = f.client([]);
    await assert.rejects(async () => denied.tools("fixture"), /not explicitly selected/);
    await assert.rejects(async () => denied.call("fixture", "read", {}), /not explicitly selected/);
    assert.deepEqual(f.counters(), before, "an empty selection denies all service access");
  } finally {
    await f.close();
  }
});

test("MCP selection survives tool-list changes, reconnect and client restart without expansion", async () => {
  const f = await fixture();
  try {
    const persisted = JSON.stringify([{ server: "fixture", tools: ["read"] }]);
    const first = f.client(JSON.parse(persisted));
    await first.json("fixture", "read", { value: "before" });
    f.changeTools("extra");
    assert.deepEqual((await first.tools("fixture")).map((tool) => tool.name), ["read"]);
    await first.close();
    const restarted = f.client(JSON.parse(persisted));
    assert.deepEqual((await restarted.tools("fixture")).map((tool) => tool.name), ["read"]);
    const before = f.counters();
    await assert.rejects(async () => restarted.call("fixture", "new_read", {}), /not explicitly selected/);
    assert.deepEqual(f.counters(), before, "readOnlyHint cannot authorize a newly discovered tool");
    assert.deepEqual(await restarted.json("fixture", "read", { value: "after" }), { value: "after" });
  } finally {
    await f.close();
  }
});

test("selected MCP dispatch rejects missing and ambiguous tools", async () => {
  const f = await fixture();
  try {
    const client = f.client([{ server: "fixture", tools: ["read"] }]);
    for (const change of ["missing", "duplicate"] as const) {
      f.changeTools(change);
      await assert.rejects(client.tools("fixture"), /missing or ambiguous/);
      await assert.rejects(client.call("fixture", "read", {}), /missing or ambiguous/);
    }
    assert.equal(f.counters().calls, 0);
  } finally {
    await f.close();
  }
});

test("MCP selections reject ambiguous configuration and cannot disable the read-only check", async () => {
  for (const selection of [
    null, {}, [{ server: "fixture", tools: ["read", "read"] }],
    [{ server: "fixture", tools: ["read"] }, { server: "fixture", tools: [] }],
    [{ server: "fixture", tools: ["read* "] }],
    [{ server: "fixture", tools: ["read"], token: "private credential" }],
  ])
    assert.throws(() => new McpServices(undefined, selection), error => {
      assert.equal(String(error).includes("private credential"), false);
      return true;
    });
  const f = await fixture();
  try {
    const client = f.client([{ server: "fixture", tools: ["second"] }]);
    await assert.rejects(client.tools("fixture"), /not marked read-only/);
    await assert.rejects(client.call("fixture", "second", {}, undefined, false), /not marked read-only/);
    assert.equal(f.counters().calls, 0);
  } finally {
    await f.close();
  }
});

test("background MCP auth failure does not start registration or browser login", async () => {
  const f = await fixture(true);
  try {
    await assert.rejects(
      f.client().tools("fixture"),
      /radar-mcp login fixture/,
    );
    assert.equal(f.counters().registrations, 0);
  } finally {
    await f.close();
  }
});

test("foreground MCP OAuth persists, refreshes concurrently and survives a new agent process context", async () => {
  const f = await fixture(true);
  try {
    const client = f.client();
    let callback: Promise<Response> | undefined;
    await client.login("fixture", (url) => {
      const redirect = new URL(url.searchParams.get("redirect_uri")!);
      redirect.searchParams.set("state", url.searchParams.get("state")!);
      redirect.searchParams.set("code", "fixture-one-time-code");
      callback = fetch(redirect);
    });
    await callback;
    assert.equal(f.registrationName(), "Radar MCP client (fixture)");
    assert.deepEqual(
      await client.json("fixture", "read", { value: "before" }),
      { value: "before" },
    );
    await client.close();
    const first = f.client(),
      second = f.client();
    f.expire();
    const values = await Promise.all([
      first.json("fixture", "read", { value: "one" }),
      second.json("fixture", "read", { value: "two" }),
    ]);
    assert.deepEqual(values, [{ value: "one" }, { value: "two" }]);
    assert.equal(
      f.counters().refreshes,
      1,
      "profile locking must prevent stale rotating-token refresh",
    );
    const state = await readFile(
      join(f.paths.state, "fixture/oauth.json"),
      "utf8",
    );
    assert.ok(state.includes("fixture-access-1")); // Synthetic fixture only.
  } finally {
    await f.close();
  }
});

test("revoked OAuth grants and clients require foreground login without background registration", async () => {
  for (const reason of ["invalid_grant", "invalid_client"] as const) {
    const f = await fixture(true);
    try {
      let callbacks = 0;
      await f.client().login("fixture", (url) => {
        callbacks++;
        const redirect = new URL(url.searchParams.get("redirect_uri")!);
        redirect.searchParams.set("state", url.searchParams.get("state")!);
        redirect.searchParams.set("code", "fixture-one-time-code");
        void fetch(redirect);
      });
      await f.client().json("fixture", "read", {});
      f.revoke(reason);
      await assert.rejects(f.client().tools("fixture"), error => {
        assert.ok(error instanceof McpAuthenticationError);
        assert.equal(error.code, "MCP_AUTH_REQUIRED");
        assert.equal(error.reason, reason);
        assert.equal(String(error).includes("private"), false);
        return true;
      });
      assert.equal(f.counters().registrations, 1, "revocation must not silently create another OAuth client");
      assert.equal(callbacks, 1, "only the explicit initial login may request a browser callback");
      await assert.rejects(f.client().tools("fixture"), McpAuthenticationError);
      assert.equal(f.counters().registrations, 1);
    } finally {
      await f.close();
    }
  }
});

test("permission and transport failures are not reported as revoked OAuth grants", async () => {
  const f = await fixture();
  try {
    f.forbid();
    await assert.rejects(f.client().tools("fixture"), error => {
      assert.ok(error instanceof Error && !(error instanceof McpAuthenticationError));
      assert.equal(String(error).includes("private"), false);
      return true;
    });
  } finally {
    await f.close();
  }
});

test("partial OAuth client state cannot trigger background registration", async () => {
  const f = await fixture(true);
  try {
    await f.client().login("fixture", url => {
      const redirect = new URL(url.searchParams.get("redirect_uri")!);
      redirect.searchParams.set("state", url.searchParams.get("state")!);
      redirect.searchParams.set("code", "fixture-one-time-code");
      void fetch(redirect);
    });
    const path = join(f.paths.state, "fixture/oauth.json");
    const state = JSON.parse(await readFile(path, "utf8"));
    delete state.clientInformation;
    await writeFile(path, JSON.stringify(state));
    f.expire();
    await assert.rejects(f.client().tools("fixture"), error => {
      assert.ok(error instanceof McpAuthenticationError);
      assert.equal(error.reason, "missing_credentials");
      return true;
    });
    assert.equal(f.counters().registrations, 1);
  } finally {
    await f.close();
  }
});

test("Jira MCP paginates native full-view issues and comments, rejects incomplete data", async () => {
  const client = new McpServices();
  try {
    const requests: Record<string, unknown>[] = [];
    client.json = async (_server, tool, args) => {
      requests.push(args);
      assert.equal(args.view, "full");
      if (tool === "searchJiraIssuesUsingJql")
        return { data: args.nextPageToken
          ? {
              isLast: true,
              issues: [
                {
                  key: "ABC-2",
                  fields: {
                    summary: "Second",
                    updated: "2",
                    status: { name: "Open" },
                  },
                },
              ],
            }
          : {
              isLast: false,
              nextPageToken: "next",
              issues: [
                {
                  key: "ABC-1",
                  fields: {
                    summary: "First",
                    updated: "1",
                    status: { name: "Open" },
                  },
                },
              ],
            } };
      assert.equal(tool, "listJiraIssueComments", "discussion reads must use the native paginated comments tool");
      return { data: {
        startAt: args.startAt,
        total: 2,
        comments: [
          {
            id: String(Number(args.startAt) + 1),
            updated: "1",
            body: "comment",
          },
        ],
      } };
    };
    assert.equal(
      (
        await jiraRead(
          client,
          { server: "jira", cloudId: "fixture" },
          { kind: "issues", jql: "project = ABC" },
        )
      ).length,
      2,
    );
    assert.equal(
      (
        await jiraRead(
          client,
          {
            server: "jira",
            cloudId: "fixture",
          },
          { kind: "comments", key: "ABC-1" },
        )
      ).length,
      2,
    );
    assert.deepEqual(requests.filter(args => Object.hasOwn(args, "startAt")).map(args => args.startAt), [0, 1]);
    client.json = async (_server, _tool, args) => ({ data: {
      startAt: args.startAt, total: 2,
      comments: args.startAt === 0 ? [{ id: "1", updated: "1", body: "partial" }] : [],
    } });
    await assert.rejects(
      jiraRead(
        client,
        { server: "jira", cloudId: "fixture" },
        { kind: "comments", key: "ABC-1" },
      ),
      /pagination stalled/,
    );
    client.json = async () => ({ data: { key: "ABC-1", fields: {} } });
    await assert.rejects(
      jiraRead(client, { server: "jira", cloudId: "fixture" }, { kind: "comments", key: "ABC-1" }),
      /incomplete or invalid page/,
      "an issue object cannot replace a complete native comment page",
    );
    client.json = async () => ({ data: { startAt: 0, total: 0, comments: [], truncated: true } });
    await assert.rejects(
      jiraRead(client, { server: "jira", cloudId: "fixture" }, { kind: "comments", key: "ABC-1" }),
      /invalid JSON/,
    );
    client.json = async () => ({ data: { startAt: 0, total: 0, comments: [] } });
    assert.deepEqual(await jiraRead(client, { server: "jira", cloudId: "fixture" }, { kind: "comments", key: "ABC-1" }), []);
    client.json = async () => ({ isLast: true, issues: [] });
    await assert.rejects(
      jiraRead(client, { server: "jira", cloudId: "fixture" }, { kind: "issues", jql: "project = ABC" }),
      /invalid JSON/,
      "qualification must exercise the native data envelope",
    );
  } finally {
    await client.close();
  }
});

test("Jira MCP record validation reports finite reasons without private values", async (context) => {
  const privateValue = "PRIVATE_PROVIDER_RECORD_DO_NOT_DISCLOSE";
  for (const kind of ["issues", "comments"] as const) {
    const label = kind === "issues" ? "issue" : "comment";
    const valid = () => kind === "issues"
      ? { key: "ABC-1", fields: { summary: privateValue, updated: "1", status: { name: privateValue } } }
      : { id: privateValue, updated: "1", body: privateValue };
    const cases: { name: string; row: unknown; reason: string }[] = [
      ...[null, privateValue, 1, []].map((row, i) => ({
        name: `nonobject-${i}`, row, reason: "is not an object",
      })),
      ...[undefined, "", 1].map((id, i) => ({
        name: `identity-${i}`, row: { ...valid(), [kind === "issues" ? "key" : "id"]: id },
        reason: "has an invalid identity",
      })),
    ];
    if (kind === "issues") cases.push(
      { name: "key", row: { ...valid(), key: privateValue }, reason: "has an invalid identity" },
      { name: "summary", row: { key: "ABC-1", fields: { summary: { privateValue }, updated: "1", status: { name: privateValue } } }, reason: "has an invalid summary" },
      { name: "updated", row: { key: "ABC-1", fields: { summary: privateValue, updated: { privateValue }, status: { name: privateValue } } }, reason: "has a non-string updated timestamp" },
      { name: "empty-updated", row: { key: "ABC-1", fields: { summary: privateValue, updated: "", status: { name: privateValue } } }, reason: "has an empty updated timestamp" },
      { name: "status", row: { key: "ABC-1", fields: { summary: privateValue, updated: "1", status: { name: { privateValue } } } }, reason: "has an invalid status" },
      { name: "missing-fields", row: { key: "ABC-1", privateValue }, reason: "has an invalid summary" },
    );
    else cases.push(
      { name: "updated", row: { ...valid(), updated: { privateValue } }, reason: "has a non-string updated timestamp" },
      { name: "empty-updated", row: { ...valid(), updated: "" }, reason: "has an empty updated timestamp" },
      { name: "body", row: { id: privateValue, updated: "1" }, reason: "is missing its body" },
    );
    for (const { name, row, reason } of cases) await context.test(`${kind}/${name}`, async () => {
      const client = new McpServices();
      let calls = 0;
      client.json = async () => {
        calls++;
        return { data: kind === "issues"
          ? { issues: [row], isLast: true }
          : { comments: [row], startAt: 0, total: 1 } } as never;
      };
      try {
        await assert.rejects(jiraRead(client, { server: "jira", cloudId: "fixture" },
          kind === "issues" ? { kind, jql: "project = ABC" } : { kind, key: "ABC-1" }), error => {
          assert.ok(error instanceof Error);
          assert.equal(error.message, `Jira MCP ${label} record ${reason}`);
          assert.equal(error.cause, undefined);
          assert.ok(!String(error.stack).includes(privateValue));
          return true;
        });
        assert.equal(calls, 1, "invalid records must not retry or continue pagination");
      } finally {
        await client.close();
      }
    });
    for (const acrossPages of [false, true]) await context.test(`${kind}/duplicate-${acrossPages ? "pages" : "page"}`, async () => {
      const client = new McpServices();
      let calls = 0;
      client.json = async () => {
        calls++;
        const rows = acrossPages ? [valid()] : [valid(), valid()];
        return { data: kind === "issues"
          ? { issues: rows, isLast: !acrossPages || calls === 2, ...(acrossPages && calls === 1 ? { nextPageToken: privateValue } : {}) }
          : { comments: rows, startAt: calls - 1, total: 2 } };
      };
      try {
        await assert.rejects(jiraRead(client, { server: "jira", cloudId: "fixture" },
          kind === "issues" ? { kind, jql: "project = ABC" } : { kind, key: "ABC-1" }), error => {
          assert.ok(error instanceof Error);
          assert.equal(error.message, `Jira MCP ${label} record has a duplicate identity`);
          assert.equal(error.cause, undefined);
          assert.ok(!String(error.stack).includes(privateValue));
          return true;
        });
        assert.equal(calls, acrossPages ? 2 : 1);
      } finally {
        await client.close();
      }
    });
    const accepted = kind === "issues"
      ? [{ key: "ABC-1", fields: { summary: "", updated: "1", status: { name: "Open" } } }]
      : [{ id: "1", updated: "1", body: null }, { id: "1", updated: "1", body: "" }];
    for (const [i, row] of accepted.entries()) {
      await context.test(`${kind}/valid-${i}`, async () => {
        const client = new McpServices();
        client.json = async () => ({ data: kind === "issues"
          ? { issues: [row], isLast: true }
          : { comments: [row], startAt: 0, total: 1 } });
        try {
          assert.deepEqual(await jiraRead(client, { server: "jira", cloudId: "fixture" },
            kind === "issues" ? { kind, jql: "project = ABC" } : { kind, key: "ABC-1" }), [row]);
        } finally {
          await client.close();
        }
      });
    }
  }
});

test("Datadog MCP fixes read scope, binds native time fields and rejects writes", async () => {
  const client = new McpServices();
  try {
    client.call = async (server, tool, args) => {
      assert.equal(server, "datadog");
      assert.equal(tool, "get_datadog_metric");
      assert.deepEqual(args, {
        query: "avg:fixture.metric{service:api}",
        start: "2026-01-01T00:00:00Z",
        end: "2026-01-01T00:15:00Z",
      });
      return {
        content: [{ type: "text", text: "sampled metric" }],
        structuredContent: { truncated: true },
      };
    };
    const result = await datadogRead(
      client,
      "datadog",
      {
        tool: "get_datadog_metric",
        arguments: { query: "avg:fixture.metric{service:api}" },
        timeRange: { from: "start", to: "end" },
      },
      "2026-01-01T00:00:00Z",
      "2026-01-01T00:15:00Z",
    );
    assert.equal((result as any).structuredContent.truncated, true);
    assert.throws(
      () =>
        validateDatadogReads({
          write: { tool: "delete_datadog_notebook", arguments: {} },
        }),
      /reads only/,
    );
    assert.throws(
      () =>
        validateDatadogReads({
          scope: {
            tool: "get_datadog_metric",
            arguments: { query: "service:api" },
            timeRange: { from: "query", to: "to" },
          },
        }),
      /reads only/,
      "a model-controlled timestamp cannot overwrite the configured query scope",
    );
  } finally {
    await client.close();
  }
});

test("Jira MCP updated timestamp shape diagnostics remain finite and fail closed", async (context) => {
  const privateValue = "PRIVATE_UPDATED_SHAPE_DO_NOT_DISCLOSE";
  const cases = [
    { name: "missing", value: undefined, reason: "a missing" },
    { name: "undefined", value: undefined, reason: "a missing" },
    { name: "null", value: null, reason: "a null" },
    { name: "empty", value: "", reason: "an empty" },
    { name: "number", value: 123, reason: "a non-string" },
    { name: "boolean", value: true, reason: "a non-string" },
    { name: "array", value: [privateValue], reason: "a non-string" },
    { name: "object", value: { privateValue }, reason: "a non-string" },
  ];
  for (const kind of ["issues", "comments"] as const) {
    const label = kind === "issues" ? "issue" : "comment";
    const row = (id: number, updated: unknown): Record<string, any> => kind === "issues"
      ? { key: `ABC-${id}`, fields: { summary: privateValue, updated, status: { name: "Open" } } }
      : { id: String(id), updated, body: privateValue };
    for (const c of cases) for (const laterPage of [false, true]) {
      await context.test(`${kind}/${c.name}/${laterPage ? "later-page" : "first-page"}`, async () => {
        const client = new McpServices();
        let calls = 0;
        client.json = async () => {
          calls++;
          const first = laterPage && calls === 1;
          const item = row(calls, first ? "1" : c.value);
          if (!first && c.name === "missing") delete (kind === "issues" ? item.fields : item).updated;
          return { data: kind === "issues"
            ? { issues: [item], isLast: !first, ...(first ? { nextPageToken: privateValue } : {}) }
            : { comments: [item], startAt: calls - 1, total: laterPage ? 2 : 1 } } as never;
        };
        try {
          await assert.rejects(jiraRead(client, { server: "jira", cloudId: "fixture" },
            kind === "issues" ? { kind, jql: "project = ABC" } : { kind, key: "ABC-1" }), error => {
            assert.ok(error instanceof Error);
            assert.equal(error.message, `Jira MCP ${label} record has ${c.reason} updated timestamp`);
            assert.equal(error.cause, undefined);
            assert.ok(!String(error.stack).includes(privateValue));
            return true;
          });
          assert.equal(calls, laterPage ? 2 : 1, "invalid timestamps must not retry or publish partial pages");
        } finally {
          await client.close();
        }
      });
    }
    for (const [i, updated] of ["2026-01-02T03:04:05Z", "1", " "].entries()) {
      await context.test(`${kind}/existing-nonempty-string-${i}`, async () => {
        const client = new McpServices();
        const item = row(1, updated);
        let calls = 0;
        client.json = async () => {
          calls++;
          return { data: kind === "issues"
            ? { issues: [item], isLast: true }
            : { comments: [item], startAt: 0, total: 1 } } as never;
        };
        try {
          assert.deepEqual(await jiraRead(client, { server: "jira", cloudId: "fixture" },
            kind === "issues" ? { kind, jql: "project = ABC" } : { kind, key: "ABC-1" }), [item]);
          assert.equal(calls, 1);
        } finally {
          await client.close();
        }
      });
    }
  }
});
