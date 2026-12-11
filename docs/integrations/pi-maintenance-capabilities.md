# Maintenance capability and evidence boundaries

[Pi feedback diagnostics](pi-diagnostics.md) · [Documentation](../README.md)

This audit describes the matching schema 44 public surface, not additional authority.

## Supported maintenance and remaining acceptance

The matching overview is the capability contract, not a grant of permission.
Pi validates the complete overview envelope, exact matching capability flags and
sections, and registered-origin member/sandbox metadata before text or details.
The existing CLI/daemon configuration allowlists remain independent; missing
origin or unavailable daemon evidence is unknown, never runtime absence or
permission. Unknown private fields, malformed replies and inconsistent metadata
fail closed with fixed sanitized errors, without raw-state fallback or automatic
retry. Registered paths and build text keep their native representation within
the existing total reply bound; this adds no probe, collection or maintenance.
These are the exposed flows and the evidence they do **not** establish:

| Overview capability | Shipped surface | Evidence boundary or remaining work |
| --- | --- | --- |
| `collection_only_refresh: true` | Installation-wide collection refresh | A completed attempt is not successful reconciliation or verified remote health; no GC. |
| `cleanup_apply: true` | Exact-plan manual whole-bundle cleanup | Separate destructive consent and native guards; returned targets are not proof of absence. |
| `expiry_cleanup_apply: true` | Exact registered-workspace expiry | The complete selected bundle, never an arbitrary subset or permission to delete other workspaces. |
| `runtime_retirement_apply: true` | Exact native runtime retirement | Native returned-bundle evidence is not independently verified resource success. |
| `sandbox_recreation_apply: true` | Exact registered-workspace sandbox recreation | Separate interruption/data-loss consent; partial effects never authorize replay. |
| `agent_stop_apply: true` | [Exact registered-agent stop](pi-agent-stop.md) | Desired-state and bounded listener observations do not prove process exit or release ownership. |
| `agent_remove_apply: true` | [Stopped-registration removal](pi-agent-removal.md) | Separate removal consent, no implicit stop, data cleanup or sandbox deletion. |
| `complete_cleanup_execution_eligibility: false` | Explicit bundle guard check is available | Point-in-time guard evidence is neither a held reservation nor apply consent. |
| `runtime_controls: false` | No public start/restart adapter | Private startup admission is not interactive consent; public disclosure/approval/outcome binding and separate restart failure handling remain unfinished. |
| `verified_operation_resource_outcomes: false` | Finite native handler, dispatch and checkpoint facts | Complete independently grounded per-target resource outcomes remain unfinished. |
| `durable_operation_history: false` | Current-daemon managed operations | Restart/reset loses observations; no complete durable audit trail. |
| `agent_supervision_history: false` | Registration/checkpoints and current-daemon retry/schedule evidence | No complete pre-restart supervision history or inferred runner liveness. |
| `integration_collection_history: false` | Latest current-daemon collection attempt and last-complete timestamp | Not a durable collection history or proof of cache publication. |
| `integration_access_checks: false` | Registered interfaces and cached installation status | No fresh authentication/access verification or automatic reconnection. |
| `workspace_effective_policy: false` | Recorded workspace recipes and explicit current repository declarations | Neither is complete operation-effective policy or historical per-setting provenance. |

Exact registered-target probes are not an installation-wide orphan census or
complete lease-holder identification. Missing runtime/ownership evidence stays
unknown; those broader diagnostic gaps are not closed by a successful handler.

Integration inventory continuation is bound to the returned native snapshot and
exact row offset. A stale snapshot, skipped/repeated offset or contradictory
completion flag is rejected, not silently restarted or retried. Malformed JSON
and host execution failures use fixed sanitized errors, never private reply/error
text. These cached pages still establish neither live access nor cache freshness.

Managed-operation pages likewise bind continuation and completion to native
snapshot offsets, with sanitized malformed-reply/host errors and no replay.
Operation and log drill-down now reject duplicate decoded JSON members throughout
the bounded reply, including nested rows and unavailable envelopes, before
projection. Escaped duplicate names are ambiguous too; unique escaped names remain
valid. This reuses the native-recreation response member guard, not a new decoder
contract, probe or authority to publish private evidence.
This does not extend the current daemon's observation window, reconstruct
pre-restart history or upgrade handler/dispatch facts to resource outcomes.

Agent inventory continuation also binds the native registration, checkpoint and
current-daemon supervision snapshot to exact row offsets. Stale or contradictory
pages and private malformed/host errors fail closed without fallback or retry.
This adds no runner/lease probe or history; stopped registrations remain owners.

The shared native inventory paginator accepts only its canonical unpadded
base64url snapshot/decimal-offset format, matching the receiving contracts.
Newline and unused-bit encodings, signed offsets and leading-zero aliases are
rejected without echoing the cursor. Canonical zero-offset and terminal-empty
pages remain supported. The native diagnostic log reader now enforces the same
canonical encoding and decimal-offset rules, including rejection of signed zero;
log contents, file bounds and snapshot/filter binding are unchanged. This does not
change scope selection, evidence freshness, probe approval or maintenance consent.

Workspace/repository policy and exact runtime/agent probe reads also sanitize
malformed JSON and host execution failures before returning an error. Private
reply excerpts, exception messages and causes are withheld, without fallback or
automatic retry. Existing full-response allowlists and unavailable evidence stay
unchanged. Repository file access and live probes still require their own fresh
exact-target approval; registered recipe inspection adds no probe or file read.

Runtime-probe continuation binds the returned native snapshot and exact offsets,
including terminal-empty pages. Changed snapshots, skipped/repeated offsets and
contradictory coverage fail closed without combining observations or retrying.
Each page still repeats the bounded native probe with fresh exact-target approval;
a cursor is neither cached approval nor runtime ownership or lease evidence.

Pi now supports an explicitly scoped private inventory bundle through
`section=bundle`, composing complete pages of the existing tasks, source_refs,
bindings, workspaces, workspace_resources, agents, agent_schedules, integrations
and operations allowlists. It adds no native CLI/daemon
section or capability: at most 16 reads, 96 KiB of UTF-8 output and a cooperative
30-second deadline. Scope/registration/revision/pending drift, changed section
snapshots, unavailable evidence or incomplete/oversized coverage refuse the whole
composition without partial output, fallback or automatic retry. Every native
capture time and evidence limit is retained; matching revisions are not atomicity,
registration freshness or verified resource outcomes. The four child inventories
use the same explicit scope without inferred parent joins or clipped summary IDs;
other nested detail summaries keep their existing truncation. See the
[private bundle contract](pi-diagnostic-bundle.md).

There is still no automatic diagnostic-bundle export or publication. Private logs
remain separate freshly approved installation-wide queries; no logs, repository
files, probes, previews, refresh or maintenance are silently included. Raw private
payloads, credentials and arbitrary paths are not a substitute for allowlisted
evidence. Bundle inspection never authorizes a Linear attachment or another
history platform.

Product coverage and qualification debt are separate. A later successful live
qualification does not diagnose an earlier fixture, collection or catch-up
failure, and none of these capabilities authorizes a manual live-workflow rerun.
