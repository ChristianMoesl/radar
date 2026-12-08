import type { McpServices } from "../src/mcp.ts";
import type { JsonValue } from "../src/index.ts";

export type JiraConnection = {
  server: string;
  cloudId: string;
};

// Only fixed shape labels, never values, record identities or response excerpts.
// Preserve the existing nonempty-string requirement; this is not date parsing.
function requireUpdatedTimestampShape(value: unknown, label: "issue" | "comment"): void {
  const problem = value === undefined ? "a missing"
    : value === null ? "a null"
    : typeof value !== "string" ? "a non-string"
    : value === "" ? "an empty"
    : undefined;
  if (problem)
    throw new Error(`Jira MCP ${label} record has ${problem} updated timestamp`);
}

export async function jiraRead(
  mcp: McpServices,
  connection: JiraConnection,
  request: { kind: "issues"; jql: string } | { kind: "comments"; key: string },
  signal?: AbortSignal,
): Promise<JsonValue[]> {
  const bounded = AbortSignal.any([
    AbortSignal.timeout(45000),
    ...(signal ? [signal] : []),
  ]);
  const items: JsonValue[] = [],
    seen = new Set<string>(),
    cursors = new Set<string>();
  let cursor: string | undefined, total: number | undefined;
  for (let page = 0; page < 100; page++) {
    const issues = request.kind === "issues";
    const tool = issues
      ? "searchJiraIssuesUsingJql"
      : "listJiraIssueComments";
    const args: Record<string, unknown> = issues
      ? {
          cloudId: connection.cloudId,
          jql: request.jql,
          fields: ["summary", "updated", "description", "status"],
          maxResults: 100,
          view: "full",
          ...(cursor ? { nextPageToken: cursor } : {}),
        }
      : {
            cloudId: connection.cloudId,
            issueIdOrKey: request.key,
            startAt: items.length,
            maxResults: 100,
            orderBy: "created",
            view: "full",
          };
    const envelope = (await mcp.json(
      connection.server,
      tool,
      args,
      bounded,
    )) as Record<string, any>;
    // Atlassian v2 returns native issue/comment payloads inside data, including
    // structured MCP results. Do not mistake the envelope for an issue page.
    const result = envelope?.data;
    if (
      envelope?.partial ||
      envelope?.truncated ||
      !result ||
      typeof result !== "object" ||
      Array.isArray(result) ||
      result.partial ||
      result.truncated
    )
      throw new Error("Jira MCP returned invalid JSON");
    const data = result;
    const rows = issues ? data.issues : data?.comments;
    if (
      !Array.isArray(rows) ||
      rows.length > 100 ||
      data?.errorMessages?.length ||
      data?.errors ||
      data?.truncated ||
      data?.partial
    )
      throw new Error("Jira MCP returned an incomplete or invalid page");
    for (const row of rows) {
      // Report only a finite contract failure, never an identity, field value or
      // provider payload. Live qualification must distinguish missing evidence
      // from duplicate records without weakening completeness or retrying reads.
      const label = issues ? "issue" : "comment";
      if (!row || typeof row !== "object" || Array.isArray(row))
        throw new Error(`Jira MCP ${label} record is not an object`);
      const id = issues ? row.key : row.id;
      if (
        typeof id !== "string" ||
        !id ||
        (issues && !/^[A-Z][A-Z0-9_]*-[1-9][0-9]*$/.test(id))
      )
        throw new Error(`Jira MCP ${label} record has an invalid identity`);
      if (seen.has(id))
        throw new Error(`Jira MCP ${label} record has a duplicate identity`);
      if (issues) {
        if (typeof row.fields?.summary !== "string")
          throw new Error("Jira MCP issue record has an invalid summary");
        requireUpdatedTimestampShape(row.fields?.updated, "issue");
        if (typeof row.fields?.status?.name !== "string" || !row.fields.status.name)
          throw new Error("Jira MCP issue record has an invalid status");
      } else {
        requireUpdatedTimestampShape(row.updated, "comment");
        if (row.body === undefined)
          throw new Error("Jira MCP comment record is missing its body");
      }
      seen.add(id);
      items.push(row);
    }
    if (Buffer.byteLength(JSON.stringify(items)) > 1024 * 1024)
      throw new Error(
        "Jira MCP result exceeds 1 MiB; narrow the configured JQL",
      );
    if (issues) {
      if (data.isLast === true) {
        if (data.nextPageToken)
          throw new Error("Contradictory Jira MCP pagination");
        return items;
      }
      if (
        data.isLast !== false ||
        !rows.length ||
        typeof data.nextPageToken !== "string" ||
        !data.nextPageToken ||
        cursors.has(data.nextPageToken)
      )
        throw new Error("Jira MCP issue completeness could not be established");
      cursor = data.nextPageToken as string;
      cursors.add(cursor);
    } else {
      if (
        !Number.isSafeInteger(data.total) ||
        data.total < items.length ||
        data.startAt !== items.length - rows.length ||
        (total !== undefined && total !== data.total)
      )
        throw new Error("Jira MCP comment totals changed or are missing");
      total = data.total;
      if (items.length === total) return items;
      if (!rows.length) throw new Error("Jira MCP comment pagination stalled");
    }
  }
  throw new Error(
    "Jira MCP page limit exceeded; previous discussion state retained",
  );
}
