# Bounded private inventory bundle

[Pi feedback diagnostics](pi-diagnostics.md) · [Documentation](../README.md)

Explicit `section: "bundle"` requires `scope: "origin"`, `"feedback"` or
`"installation"`, with no other selectors. This Pi-only composition uses the
existing native `tasks`, `source_refs`, `bindings`, `workspaces`,
`workspace_resources`, `agents`, `agent_schedules`, `integrations` and `operations`
reads and their complete response allowlists. It adds no CLI/daemon section,
protocol capability, schema change or persisted file. Read every selected inventory
page in order using its exact native continuation, with at most **16 reads,
96 KiB of UTF-8 output and a cooperative 30-second deadline**. Each host read
retains its 15-second timeout and cancellation signal.

Every capture retains its own native scope, `observed_at`, revision, section
snapshot, pagination, evidence and limitations. All pages must keep the same
feedback/origin registration identity, daemon revision and resource-refresh-pending
flag; each section must retain its snapshot and total, with no repeated row IDs.
Unavailable, changed, malformed, private, incomplete or oversized evidence refuses
the entire composition: **no partial bundle, fallback or automatic retry**. A new
request is a new bounded observation, not an automatic restart of stale pages.
Context/session updates, workspace changes, lost MCP availability and cancellation
also prevent publication of the composition.

Coverage is complete only for these nine inventories' selected pages. Child
inventories use the same explicit scope, without parent/row filters, rather than
following clipped summary IDs or inferring joins between separately captured
parents and children. This includes retained source references/authored bindings,
registered workspace relationships and schedule checkpoints beyond the first
16 summary entries. It does not recursively read files or expand other nested
details, such as operation cleanup-target summaries or agent snapshot contents. Nested
summaries keep their existing truncation and evidence limits. Matching daemon revisions
are **not an atomic snapshot**, daemon- or registration-lifetime attestation,
fresh runtime observation, verified resource outcome or complete history. In particular, agent
checkpoints and current-daemon operation observations keep their original limits.

No private logs, repository files, runtime/agent probes, cleanup previews, provider
refresh or maintenance are included. Logs remain a separately requested and freshly
approved installation-wide query, never silently added to a scoped bundle. The
bundle is returned for **private local inspection only**, not written/exported to
an arbitrary path, attached to Linear or granted publication consent. Review and
redaction are still required before sharing any proposed issue evidence.
