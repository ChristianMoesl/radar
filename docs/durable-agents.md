# Programmable durable agents

Radar can supervise a code-defined [pi-durable](https://github.com/earendil-works/pi/tree/main/packages/durable) program, deliver events to it, and show its progress and requests for attention. By default, Radar provisions a dedicated managed workspace for each registration, including its sandbox when SBX is enabled. An explicit existing workspace binding remains available. Ordinary tool-using definitions can use `defineAgent` below; the low-level API remains available when routing, tasks, conversations or domain-specific state need custom behavior. Radar has no built-in mapping from a pull request, ticket, or alert to an agent.

## Minimal tool-using agent

`defineAgent` composes the existing durable runtime. A definition can be plain JavaScript, with no provider registration, tool dispatcher, task phases or presentation documents:

```js
import { defineAgent } from "@christianmoesl/radar-agent";

export default defineAgent({
  name: "datadog-health",
  instructions: "Investigate alerts with read-only telemetry. Report evidence, query windows, uncertainty and next actions. Missing data never proves health. Do not remediate.",
  model: { provider: "openai", modelId: "gpt-4.1-mini" },
  mcp: {
    placement: "host",
    connections: [{ server: "datadog", tools: [
      "search_datadog_monitors", "get_datadog_metric", "search_datadog_logs",
    ] }],
  },
});
```

The editable [minimal Datadog example](../agent-host/examples/datadog-simple.ts) uses this API. Its model chooses telemetry queries; there is no coded collection pipeline or required coverage/findings schema. Domain-specific workflows remain optional in the programmable API. The existing advanced `datadog.ts` definition and its stored task/document identities are unchanged.

Configure model authentication **once in the runtime host's environment**, not in each definition: the selected built-in provider resolves its usual environment variables. Alternatively, explicitly set `RADAR_AGENT_AUTH_FILE` to an absolute, private, runtime-owned pi-ai-format credential JSON file (`provider -> { type: "api_key", ... }` or OAuth credentials). The host does not search interactive Pi/other-agent stores, copy credentials into registrations or SBX, perform login, change providers or fall back to a different account. The configured file must exist, be owned by the runtime user and have no group/other access. Stored credentials take precedence; OAuth refresh is serialized across processes using a token-free adjacent SQLite lock and atomically preserves other provider entries. Failed/malformed stores and refresh failures are not bypassed with an environment key. Credential values must never be put in agent config, events or definitions. Restart Radar after changing inherited configuration. Static models resolve from the installed pi-ai catalog; an unavailable selected model fails visibly, without an implicit replacement.

MCP profiles/authentication use the existing [once-per-host setup](agent-mcp.md). `placement: "host"` deliberately keeps remote-service clients on the host, independent of workspace SBX tools. Only the exact selected tools are registered, with their native validated schemas; permissions/read-only annotations and schemas are checked again at dispatch. No shell, generic dispatcher, write tool or newly discovered tool is added. Independently verify that the selected operations and server-side permissions are read-only; an advisory annotation alone is not authorization.

For an existing **workspace-routed** profile use `mcp: { placement: "workspace", config: "/absolute/workspace/mcp.json", state: "/absolute/workspace/state", connections: [...] }`. This reuses the existing `createMcpTools` adapter and expected local/SBX binding. Its package, server and authentication remain in that selected environment. Missing SBX/package/auth never switches to host-service placement. The helper does not provision credentials, change execution placement or install anything.

Each event gets its own native conversation and a stable submission ID. Admission receipts, checkpoints, tool evidence and the default result/error presentation persist through restart. Missing selected tools/authentication fail visibly; partial, truncated, invalid or failed tool evidence cannot become a completed review even if the model returns an optimistic answer. Inspect the exposed conversation for evidence. The final summary requires attention, and failures are persisted as failed event tasks, not successful reviews.

Optional `limits` default to `{ maxTurns: 12, maxToolCalls: 32, maxDurationMs: 300000 }`; values must be positive integers, capped at 100 turns, 256 tool calls and one hour. Turns are completed native assistant rounds, not a guarantee of exact provider billing: an interrupted request can be replayed after a crash. Tool reservations are durable per native tool task; replay-safe reads may also be repeated after interruption. Automatic compaction and automatic provider/durable retries are disabled for this bounded adapter. Its original persisted deadline includes downtime; restart does not reset the budget. Exhaustion, cancellation, missing answers and model failures are incomplete, never an all-clear. Results/errors use ordinary Radar presentation; custom providers can supply an optional `models` factory, while custom phases, conversation routing, findings or business actions belong in the retained low-level API.

This is an additive authoring API, not a storage migration. Existing registered definitions, native SQLite stores, ownership/leases and task/doc versions are retained. Do not replace an old definition's pending task kinds with the helper or reset its state implicitly: use a new registration for a new definition, or design an explicit native migration. No live registration/cutover is required to install the API.

## Install and register

Radar supplies the matching `@christianmoesl/radar-agent` SDK and runner inside
its binary. Node 24+ remains required. The supplied SDK uses pi-durable, pi-ai and
chord **1.3.0**; it is independent of interactive Pi extensions/session files.
Write a definition, register it and start it: no `npm init`, project SDK install,
global package or separate SDK update command is needed.

The runtime resolves the public SDK and its supported `/tools`, `/adapters`,
`/mcp` and `/mcp-tools` subpaths to Radar's copy, even if a project has a different
SDK installed. Relative imports and other third-party dependencies keep normal
Node resolution from the importing source file. Install your own dependencies
normally; Radar does not supply arbitrary packages or rewrite project files.
Editor autocomplete/type resolution is separate from runtime provisioning.

Source builds use `pnpm install --frozen-lockfile` then `make build` (or
`make install`). Node 24+ and the pinned pnpm must be available for the build.
`make agent-runtime` generates the payload for direct `go build` development;
a bare Go build without that payload cannot start supplied agents. For explicit
checkout-runner development, `RADAR_AGENT_HOST=/path/to/radar/agent-host/src/runner.ts`
still selects that runner. Restart the daemon after changing its environment.

All supported binary installation/update paths carry the SDK with the binary,
so the existing atomic binary replacement/rollback also selects its runtime.
On first use, Radar unpacks its embedded, locked production dependencies into a
private content-addressed `.runtime` directory under the agent state root. This
is local extraction, never a start-time download or package-manager invocation.
Subsequent starts reuse that tree. Updating Radar requires no additional SDK
prompt or project change. New/recovered runners use the runtime in the active
daemon binary; restart the daemon through the normal installation lifecycle.
Already-running Node processes are not hot-swapped. Old runtime trees are
retained so their later imports remain valid; they contain code, not credentials
or checkpoints. Do not remove them while an old runner may still be alive.

Configure Radar normally with `radar setup`, including the canonical note vault,
workspace root and SBX settings. `agent add` prepares a dedicated `agent-<id>`
workspace through the existing resource planner: canonical note, private shared
directory and configured sandbox. It does not launch tmux or interactive Pi and
never borrows the current session's workspace. Definitions, dependencies and
credentials remain where explicitly installed; Radar does not copy them into
the supplied runtime or install user-specific dependencies.

With the default `workspace.auto_confirm: true`, registration provisions these
resources directly. When confirmation is required, inspect and accept its exact
plan without manually creating a workspace:

```sh
radar agent add ./counter.ts --id counter --preview --json > plan.json
# Inspect the complete plan, including its canonical note and sandbox mounts.
radar agent add ./counter.ts --id counter \
  --plan-id "$(jq -r .plan_id plan.json)" \
  --prepared-note "$(jq -c .note plan.json)"
```

The same preview/acceptance flags work with `agent start` and `agent restart`
when recovery needs resource changes. A changed plan requires another preview.
A preview does not create an ownership intent, note, workspace or sandbox.
On apply, managed workspace preparation plans and accepts ownership/confirmation
once under the existing native creation/update and note-relocation locks. The
full native plan and request go directly to the same resource executor, without
replanning from a public plan ID. Bundle leases, registration drift checks,
environment-file validation and per-effect branch/runtime safeguards still apply;
acceptance does not replace them. Retained ownership also requires the full
native plan's canonical note path and effective linking key to match the original
ownership intent, including on preview and no-change recovery. A registry change
between the initial ownership read and native planning cannot become a newly
trusted note identity. An initially registered but unattached note can still be
completed from the original intent; a changed association is never overwritten.
Native preparation also retains the original ownership-intent bytes within the
call and rechecks them at plan admission, before/after sandbox resumption, after
workspace verification and after successful runner completion. A new add derives
its expected published intent from the accepted full plan, not a later disk read.
Changed or missing intent refuses further completion without repairing evidence;
a new preview also refuses concurrent intent publication. Rechecks are no-follow,
nonblocking regular-leaf reads bounded by the original byte length plus one;
there is no new persisted size limit. Even same-identity reformatting during the
call requires fresh inspection. Stable private extensions remain accepted.
Initial ownership-note inspection and preparation also require a no-follow,
nonblocking regular intent leaf, with a stable descriptor/path snapshot bounded
by its initial size plus one. Symlinks (including dangling ones), special files
and unstable reads are refused without private paths or repairs; only a genuinely
missing intent keeps the existing unmanaged/new-add behavior.
This is byte continuity, not a filesystem reservation, per-effect atomicity or
detection of changes restored between checks. Already accepted resources or an
already launched runner are not rolled back or proved absent; no safe retry or
cross-request startup authority is established.
An explicitly supplied stale agent plan is
rejected even when the current preparation needs no resource changes. An intent
retained before a later failure is not a resource outcome or proof of safe retry.
Successful resource preparation keeps its original creation/note locks and
current/desired bundle leases through sandbox resumption and final workspace
binding verification. A detached full applied-registration snapshot uses the
native registry's own codec/normalization, not a public digest or a freshly
trusted baseline. Full registration drift is checked before/after resumption
and after verification. Native resource failures skip completion; resume or
verification failures do not roll back accepted notes, registration or runtime
effects, and all paths release admission. This is cooperative exclusion of
Radar writers, not a transaction against external SBX actors or safe-retry proof.
For managed registrations, native runner launch/readiness now stays inside the
same creation/note locks and original full bundle admission. A synchronous,
non-serialized in-process continuation reuses the existing startup sequence;
it is not a second executor or consent. It requires the expected binding, never
runs for preview or initial add, and is called only after successful workspace
preparation/verification. Full applied registration is checked again after the
continuation returns. The manager closes and drains its continuation before
releasing serialization, including native errors and panic unwinding. Retained
callbacks cannot execute later, and a recovered startup panic cannot become
successful completion. Already-entered callbacks drain before return; this does
not grant an asynchronous provider a new admission. Missing/repeated completion
or a swallowed completion failure cannot trigger a post-preparation fallback launch. Cancellation, native
errors and panic unwinding release admission without rolling back accepted
provisioning, desired state or a runner already started. Shared agent tool leases
remain compatible; no runtime-lifetime writer lock is held. Explicit workspace
bindings remain validation-only and do not gain managed-resource admission.
This in-call boundary is not end-to-end retained startup admission: there is no
retained exact agent-registration/owner preview across separate requests.
Diagnostic exact start/restart controls remain unsupported; broad
`runtime_controls` stays false.
`--workspace <registered-path>` explicitly selects an already prepared workspace
instead; Radar validates it but does not claim ownership or repair its runtime.
Native model tools still follow the separate human-confirmation flow described
in [workspace reconciliation](workspace-reconciliation.md).

Create `counter.ts` in any ordinary source directory, with or without a package:

```ts
import {
  createModels, createRegistry, defineDoc, defineTask, present,
  type AgentDefinition, type AgentEvent,
} from "@christianmoesl/radar-agent";

const Count = defineDoc<{ n: number }>({
  kind: "example.count", version: 1, scope: "session",
  initial: () => ({ n: 0 }),
});
const Event = defineTask<AgentEvent, { phase: "count" }, number>({
  name: "example.event", version: 1, initial: () => ({ phase: "count" }),
  phases: {
    count: async (_task, runtime, context) => {
      await runtime.commit(async tx => {
        const count = await tx.doc(Count);
        count.n++;
        await present(tx, { title: "Counter", summary: `${count.n} events`, attention: true });
        return { status: "terminal", outcome: { status: "completed", result: count.n } };
      }, context);
    },
  },
  abort: async (_task, runtime, context) => {
    await runtime.commit(() => ({ status: "terminal", outcome: { status: "aborted" } }), context);
  },
});
export default {
  version: 1,
  configure: () => ({ models: createModels(), registry: createRegistry() }),
  eventTask: Event,
} satisfies AgentDefinition;
```

Register and send an event. Background/state-only definitions receive the same managed workspace; they need no model credential if they never use a model.

```sh
radar agent add ./counter.ts --id counter
radar agent start counter
printf '%s' '{"value":1}' | radar agent emit counter --source fixture --event-id one
radar agent inspect counter
radar agent list
radar agent stop counter
radar agent start counter
# Redelivering source=fixture/id=one returns the original receipt.
```

Registration is initially stopped. Config is a non-secret JSON object supplied using `--config file.json`. Credentials belong in the daemon's inherited environment or a definition's explicit binding, not in configuration, events or presentation. `radar agent token <id>` prints its event-ingress bearer token; keep it private.

## Workspace and SBX execution

Registration persists the canonical workspace ID, path and execution binding.
An agent-owned version-1 `workspace.json` beside the native store records its
original prepared note and resource identity before creation. Interrupted adds
reuse that intent instead of creating another workspace or note. If initial
bundle admission failed before any workspace registration or anchor was created,
a fresh add preview/apply can resume creation at the exact retained anchor,
including an originally collision-qualified path. This is initial-add recovery
only, not permission to replace an already bound agent's missing registration.
The original binding and canonical-note identity, fresh plan confirmation and
native leases still apply. Occupied anchors are refused rather than adopted,
cleared or renamed; the retained intent is never rewritten. A stopped
registration stays stopped, and status/inspection never starts resources.

A start/restart request does not persist new desired-running intent or clear
retry evidence before successful native workspace preparation. Before that
boundary, a stale or denied plan, busy bundle, changed binding, uncertain runner
or observed cancellation leaves the previous desired state unchanged; a stopped
registration cannot become
an automatic supervisor retry because that request was refused. An already
healthy matching runner needs no preparation before accepting desired state.
Successful preparation persists intent before runner launch, so later launch or
readiness failure can still leave accepted desired-running intent and resource
effects. These partial effects are not rolled back. Restart can already have
stopped its old runner before a preparation refusal; this is not atomic restart
or retained preview-to-launch authority. Existing desired-running registrations
retain their prior supervision intent, and accepted stop still persists stopped
intent before shutdown rather than restoring it on failure.

Native startup also captures the original full agent registration before workspace
or runner inspection, then rechecks its exact raw-byte hash, file identity and
immediate root/instance identities before desired-state persistence. Definition,
desire, binding, private-extension, same-byte replacement and directory drift
refuse without overwriting concurrent changes or clearing retry evidence. The
existing bounded no-follow/nonblocking reader refuses unsafe or unavailable
registration evidence; unrelated directory writes remain allowed. Handle keeps
the original decoded registration unchanged until startup accepts desired-running
intent, and supervision uses the same guard. After accepted desired persistence,
startup retains the writer's exact file identity and raw-byte hash, not a reopened
replacement, while preserving its original root/instance identities. It rechecks
that accepted evidence before child launch, on successful readiness completion
and after the provider returns. A provider cannot swallow a completion refusal
and certify success. Concurrent definition, desire, binding, extension, same-byte
replacement or directory drift is preserved and refused; unrelated files remain
allowed. These are in-call, point-in-time checks, not an atomic filesystem compare-and-swap,
per-effect filesystem reservation, restored-change detection
or retained preview authority across requests. Accepted desired intent, retry
clearing and resource effects are not rolled back; an already launched runner
is not stopped by a late registration refusal;
stop persistence and storage formats are unchanged.
Start/restart workspace previews also recheck their original exact registration,
returned binding and request context after planning; changed or expired evidence
withholds the plan without changing desired/retry state. This is not retained
preview-to-start authority across requests.
The initial Handle lookup for native start/restart (preview or apply) also uses
this reader before workspace/runner work, including restart shutdown.
Unsafe/missing evidence is refused without private I/O paths or repairing data.
This reuses startup's existing 1 MiB bound; other native loaders are unchanged.

Start/restart and desired-running supervision prepare the owned workspace before
launching the runner: stopped sandboxes resume in place, missing sandboxes are
recreated through ordinary reconciliation, and existing members, mounts and ports
are preserved. If a running agent loses its sandbox, its runner is stopped before
repair to release its workspace lease; native work resumes after recovery. Resource
changes respect `workspace.auto_confirm`; when disabled, a recovery needing a new
plan remains visibly blocked until `agent start --preview` and accepted apply.

For already bound agents, missing/replaced workspace registrations or anchors,
changed ownership or execution
bindings, invalid ownership metadata, and failed provisioning/readiness checks fail
visibly without adopting unrelated resources. A workspace configured for SBX never
falls back to host execution. Global SBX policy also rejects an explicit host-only
workspace. Explicit bindings retain their existing fail-closed, operator-managed
recovery behavior.

`configure(host)` receives `id`, `dataDir`, `config`, `workspace` (`id`, `path`, `mode`, optional `sandbox`), and `execution`. Use `host.execution.exec(argv, cwd, signal)` for commands, `readOnly`/`listOnly` for confined reads, and `loadSkill` for workspace skill instructions/resources. These call the existing workspace/SBX backend through `radar workspace-exec`. Working directories must belong to the associated workspace or its registered members. Each execution rechecks current workspace/SBX policy.

Radar supplies `HarnessOptions.env`; definitions select conversation working directories and tools, rather than replace that environment. The native adapter supports bounded reads/writes, directory inspection, binary readers and commands. Reads are limited to 512 KiB; command responses to 1 MiB and two minutes. Streaming file watchers, spill files, temp files and environment overrides are explicitly unsupported. Unsupported operations return an error. Commands use the workspace environment's PATH and credentials; they do not automatically inherit every host variable into SBX. Remote services use the separate host MCP capability below.

Node orchestration, definition imports, SQLite and model/remote-API clients remain on the host, like ordinary Pi orchestration. Definitions are trusted user code: arbitrary JavaScript can access host APIs. SBX isolates the workspace tools routed through this adapter; it is not a security boundary around the definition itself. A working directory alone does not confine a shell. The example review extension offers only confined file read/list tools, with no shell or write tool exposed to the model. Symlink escapes from selected read roots are rejected in the selected environment.

`host.mcp` is the host-side remote service capability. Jira, Datadog and Renovate
examples use it; Terraform and other definitions use the same connection API.
It is independent of `host.execution`. See [MCP profiles, login and cutover](agent-mcp.md).

Keep selected skill files and their resources inside mounted workspace paths. `host.execution.loadSkill(path)` reads `SKILL.md` through that environment and returns its name, source/root, SHA256 and instructions. Code can record the hash in its own durable run state. Restart does not freeze edits to code or skill resources: preserve versions/resources required by unfinished work and bump native task/doc versions intentionally.

## Interact in Radar or the CLI

The dashboard has peer **Workspaces** and **Agents** overviews; Workspaces opens initially, and Tab switches directly between the lists. Each view retains its own session-local selection, scroll and applied search. Tab does not intercept search text, details or modal controls. `Agents N · !M` counts all registrations and distinct instances with attention/actionable errors globally, independent of the active view or query; the suffix is omitted when zero. Agents includes stopped and unhealthy registrations, with attention/errors first, then title and registration identity. Running/Stopped is not an inferred Idle/Busy or business-success state; agent-authored attention and summary remain separate.

In Agents, `/` searches the local registration ID, title and summary, with case-insensitive terms matching across fields; logs and conversations are not searched. Enter reuses the existing detail interface. Escape returns to Agents. Open the associated workspace, inspect its original resource facts, manage **Workspace resources** through existing reconciliation, inspect exposed conversations, use declared actions, or send a message when the definition enables it. Start/stop/restart, schedules and logs remain available. Missing resources retain clear failure/recovery information. Runtime failures remain visible separately from agent presentation.

Dedicated agent-owned backing-only tasks and durable source contributions do not also appear in Workspaces or its counts/search/history. Ownership is checked against the existing intent, workspace registration and canonical note identity; explicit ordinary-workspace bindings and independent linked work are not hidden, and unknown ownership is conservative. This is presentation only: source/lifecycle facts, resource ownership, cleanup protections and persistence formats are unchanged. Task Done/Mute/priority/cleanup shortcuts do not operate on an agent row. Viewing, switching or opening its workspace does not acknowledge attention, start/stop a registration or complete its backing task.

Refreshes keep selection by registration ID without changing the active view. Removed registrations have an unavailable detail view, not another agent's controls. No registrations, no search matches and collection failure are distinct states; failed collection retains last-known information/source diagnostics and shows unknown (`?`) rather than pretending the count is zero. See [dashboard navigation](dashboard.md#workspaces-and-agents), including compact-layout behavior.

`present(tx, patch)` persists title, summary, attention, actions, optional messaging, exposed conversations and workspace references in the same native transaction as the agent's state. Every update increments `revision`. Actions carry definition-owned opaque JSON; human input becomes the same durable event task as external input. Radar never executes domain actions itself. Native task input has a host-assigned `origin` (`external` or `user`); definitions must require `origin === "user"` for actions that require human intent. Producers cannot set this field, and `radar.user` is a reserved source.

```sh
radar agent inspect counter --json
radar agent message counter 'Please summarize' --revision 3 --event-id question-1
radar agent action counter action-id 'Optional text' --revision 3 --event-id decision-1
radar agent conversation counter 2
radar agent logs counter
```

Use the current presentation revision. A stale decision fails without creating a task; refresh and reconsider it. Reusing the same event ID/content returns its original receipt even if presentation has since changed. The TUI retains the original ID after an ambiguous delivery failure so retry cannot silently duplicate a click. Messaging/conversations remain optional. The CLI prints JSON only with `--json`.

## Feed remote events

```sh
radar agent serve --listen 127.0.0.1:7433
```

POST `/agents/<id>/events` with `Authorization: Bearer <instance-token>` and JSON `{ "source": "producer", "id": "stable-delivery-id", "payload": ... }`. Accepted or duplicate delivery returns HTTP 202 with a durable receipt. Changed content under an existing identity returns 409; malformed input 400, authentication failure 401, unavailable/uncertain admission 503. Payload/frames are bounded to 1 MiB; leave room for transport wrappers. Reuse source/ID/content after a lost response. A receipt confirms admission, not business completion.

Ingress listens on loopback by default. For remote producers, use an authenticated TLS reverse proxy/tunnel and configure producer retries. Radar is a local service: external ingress does not receive events while unavailable or expose a hosted inbox. Remote producers own their retries. Calendar schedules below provide local time-based events; collection subscriptions separately reuse Radar's normal source refresh.

## Calendar events

Attach a named schedule to an existing registration. Supply a 24-hour local time,
selected weekdays (`mon` through `sun`) and an explicit IANA timezone. This example
uses Monday–Friday at 09:00 in `Europe/Vienna`; choose the time and timezone for
your own use case. The JSON file contains the definition's own input:

```sh
printf '%s\n' '{"type":"daily.check","windowHours":24}' > daily-event.json
radar agent schedule set assistant morning --time 09:00 --weekdays mon,tue,wed,thu,fri --timezone Europe/Vienna --payload ./daily-event.json
radar agent inspect assistant
radar agent schedule pause assistant morning
radar agent schedule resume assistant morning
radar agent schedule remove assistant morning
```

`set` creates an enabled schedule or replaces its complete configuration. Editing
preserves its identity, admission history and enabled/paused state, and starts a
new eligibility window at the edit time. Creation, editing and resuming never
replay occurrences at or before that time. Repeating `resume` on an enabled
schedule leaves its eligibility window unchanged. Schedule configuration does not
start an agent; use `radar agent start assistant` explicitly.

The source is `radar.schedule`. Each occurrence delivers this envelope:

```json
{
  "schedule": {
    "id": "persisted-schedule-identity",
    "name": "morning",
    "timezone": "Europe/Vienna",
    "scheduledAt": "2026-10-26T08:00:00Z"
  },
  "data": { "type": "daily.check", "windowHours": 24 }
}
```

`scheduledAt` is the **intended occurrence**, in UTC, even when delivery is late.
The event ID combines the persisted schedule identity and that instant. Definitions
use those values to identify the run and select an observation window. All
interpretation, telemetry queries, thresholds, reporting, overlap handling and
external effects belong in the definition. Radar admits a normal native event
task; it adds no separate workflow executor or Datadog business logic.

### Misses, daylight saving and lifecycle

Radar checks schedules during its existing supervisor pass (normally every two
seconds). It cannot execute at the scheduled instant while the host sleeps, the
daemon is down or the agent is unavailable. There is no machine-waking or hosted
scheduler. Always-on timing requires an always-on Radar host.

The fixed catch-up policy is **coalesce to the latest eligible occurrence within
the past 24 hours**, including while an agent was intentionally stopped. Earlier
occurrences are skipped, never queued as a backlog. An expired latest occurrence
is recorded as missed. Calendar search is bounded even after years of downtime.
No regular occurrences are generated on unselected weekdays. A weekend recovery
may admit Friday's occurrence if it is still within 24 hours; its intended time
remains Friday. Status shows the last missed/coalesced occurrence and whether the
last admitted event was more than a minute late. It is not a full missed-run log.

Timezone rules apply to each local calendar date. A nonexistent local time during
a daylight-saving gap is skipped. A repeated local time occurs **once, at its
first instant**. Changing the host timezone has no effect. Holidays are ordinary
selected weekdays; holiday calendars are outside this feature.

Pausing stops new admissions and retries. Already admitted native tasks continue
under the definition's policies. Resuming starts a fresh eligibility
window, excluding paused history. An event with an uncertain admission is an
exception: its immutable bytes and identity remain pending through pause/resume,
stop/start and restart, even beyond 24 hours. Radar retries that same event until
it obtains its matching durable receipt. The next supervisor pass can then
coalesce subsequent eligible work. This retains at most one unresolved admission
per schedule, rather than an unbounded event queue.

Editing or deleting a schedule with an uncertain admission fails visibly. Resume
the schedule and start/recover the agent to reconcile it first. Removing a
registration pauses all of its schedules and retains their state beside the
native store. Restoring the same registration leaves them paused; resume each
explicitly. Deleting a reconciled schedule discards its producer history; creating
the same name later creates a new identity with a fresh eligibility window.

Each instance's new version-1 `schedules.json` stores configuration, eligibility
cutoffs, missed occurrences, last admission and an immutable pending outbox. It
does not change the existing registration, collection or native SQLite formats.
A pending event is saved before sending. Only a receipt with the matching source,
event ID, positive native task ID and admission timestamp advances admission
history and clears it. Lost responses and crash recovery retry the original
identity, so native receipt deduplication prevents a second task. Explicit skips
and configuration changes can move the eligibility cutoff without claiming an
admission. Invalid schedule files fail visibly and are never silently reset.

`agent inspect <id>` (or `--json`) shows configuration and payload, enabled/paused
state, next future calendar time, uncertain pending occurrence, last missed time,
last admission and delivery errors. The Agents view flags errors and provides
**View schedules** for the same details. The next calendar time does not promise
that the host or agent will be available. Scheduled time, durable admission time
and native task completion are separate; a receipt proves neither completion nor
business success. Independent native tasks can overlap, and exactly-once external
effects are not guaranteed.

### Workday fixture

`agent-host/examples/workday-check.ts` is a deterministic read-only definition
with no telemetry or model dependency. It requires `{"fixture":true}` as its agent
configuration, consumes the `daily.check` payload above, selects an observation
window ending at the intended time, and presents a clearly labelled synthetic
report in Radar. Copy it and adjust its SDK imports as described under Editable
examples, then register it:

```sh
printf '%s\n' '{"fixture":true}' > fixture.json
radar agent add ./workday-check.ts --id workday-check --config ./fixture.json
radar agent schedule set workday-check morning --time 09:00 --weekdays mon,tue,wed,thu,fri --timezone Europe/Vienna --payload ./daily-event.json
radar agent start workday-check
radar agent inspect workday-check
```

This demonstrates delivery without choosing or implementing the separate Datadog
daily-health definition.

The editable GitHub bridge in `agent-host/examples/github-webhook.ts` verifies HMAC-SHA256 over the original request bytes, validates delivery/event headers, and forwards the opaque event with its delivery ID. Configure `RADAR_EVENT_URL`, `RADAR_EVENT_TOKEN`, and `GITHUB_WEBHOOK_SECRET`; see the example for its listener configuration. It does not filter PRs or create conversations; that belongs in the definition.

## Events from Radar's GitHub collection

Register a definition with `radar agent add ./agent.ts --id assistant --collection github`. This subscribes it to Radar's normal GitHub refresh, reusing personal PR discovery and `github.track`, including repository patterns and tracking author constraints. There is no duplicate repository list, scheduler, webhook receiver or GitHub polling loop. Dashboard contribution filters and task muting do not filter this feed. The definition owns business filtering and actions.

The source is `radar.collection.github`, with this payload shape:

```json
{
  "change": "discovered",
  "baseline": false,
  "key": "github:pr:acme/app:42",
  "revision": "sha256-of-source-facts",
  "data": {
    "type": "github.pull_request",
    "nodeId": "PR_example",
    "repository": "acme/app",
    "number": 42,
    "url": "https://github.com/acme/app/pull/42",
    "title": "Update dependency",
    "author": "renovate",
    "authorType": "Bot",
    "state": "OPEN",
    "draft": false,
    "headRef": "renovate/library",
    "headOid": "head-commit-sha"
  }
}
```

The first complete refresh after registration establishes a baseline: its items have `change: "snapshot"` and `baseline: true`. Later first-seen PRs have `change: "discovered"`; known PR changes have `change: "changed"`. Baseline provenance remains true on every later revision of a baseline PR, so definitions can exclude it even if native tasks execute out of order. Discovery means newly observed by this subscription: expanding tracking scope can discover older PRs. Registration is initially stopped, but still captures observations while Radar runs.

The revision hashes exactly the source fields above. Changes to a head, title, draft status, author or explicit lifecycle state produce events; unchanged refreshes, local attention changes and comment-only updates do not. State is `OPEN`, `CLOSED` or `MERGED`. Terminal facts come from Radar's existing explicit PR resolution. Absence from discovery never creates closure/removal events. Failed, disabled, rate-limited or partial collections do not advance the checkpoint or enqueue events. Cached facts lacking node/head identity are withheld.

Each registration's version-1 `collection.json` atomically stores observed revisions and a pending outbox beside its native store. The supervisor delivers through normal durable admission and removes entries only after matching receipts. Lost/uncertain responses retry identical source, ID and content. IDs include a per-PR sequence and revision, so A → B → A remains three observations. Stopped/unavailable agents retain pending deliveries; starting/recovering the runner drains them without another remote refresh. Inspection and the Agents view show pending counts and delivery errors. Persistence errors also appear in source status and daemon logs.

Outbox entries and receipts are not automatically pruned. Daemon restarts and `radar reset` preserve them. Removing a registration retains the checkpoint; restore it with the same `--collection github`. This is a sampled observation feed, not a historical GitHub event log: after daemon downtime only changes visible on the next complete refresh can be detected. Transient changes between refreshes and PRs never observed are outside its guarantees. Independent native tasks have no execution-order guarantee, and durable admission does not guarantee exactly-once external effects.

### Renovate review-agent tagging

`agent-host/examples/renovate.ts` is an editable definition requiring no LLM. It matches open PRs by the configured author (accepting bot login spelling with or without `[bot]`), rechecks live identity/state/author, and posts one fixed comment requesting a review. It has no approval, merge or label behavior. Copy it into your definition project and adjust its SDK import as described below.

Before activation, confirm Wall-E/RBCA's exact GitHub handle and command. Create a JSON config containing `renovateAuthor` (the exact Renovate login), `comment` (the confirmed full mention/command), and an **explicit** boolean `includeExisting`. No handle is assumed. `false` permanently excludes baseline PRs, including later rebases/reopens. `true` processes the initial snapshot and can comment on the existing backlog. Review that choice before starting:

```sh
radar agent add ./renovate.ts --id renovate-review --collection github --config ./renovate.json
radar agent start renovate-review
radar agent inspect renovate-review
```

The host needs the configured `github` MCP server (override with `mcpServer`)
with PR/comment read and comment creation permissions. No GitHub service command
executes in SBX. PR/comment lookups validate collected events; the definition does
no discovery polling. See [MCP setup](agent-mcp.md).

Native per-PR documents retain baseline exclusions, original fixed comment, posting intent and resulting comment ID/URL. A transaction claims each PR against concurrent heads/events. Comments include a stable hidden marker derived from registration ID and PR node ID. Paginated comment reads reconcile the marker before posting/recovery; a crash after posting or lost response can recover its identity without another mention.

Read failures and posting uncertainty persist attention and a **Reconcile** action in Radar. Pre-post read failures can be retried through that action. Once a POST was attempted, an absent marker never authorizes an automatic second POST: the action only reconciles and keeps uncertainty visible. This conservative rule can also withhold a comment after provider rejection or a crash just before sending. Inspect GitHub/permissions and resolve the operation manually in that case; do not delete durable state to force a retry. Deleting/editing markers or switching registration IDs weakens reconciliation. Exactly-once external comments are not promised.

## Editable examples

Source lives in `agent-host/examples`; packed JavaScript examples live in the package's `dist/examples`. Copy the selected definition and `shared` helper into your project. Replace their `../src/index` imports with `@christianmoesl/radar-agent`, and `../src/tools` imports with `@christianmoesl/radar-agent/tools`. Use `.ts` or `.js` consistently for copied helper imports. The SDK is normal code, without a workflow manifest or DSL.

**Review assistant:** configure `reviewer`, `repositories` (GitHub `owner/name` to mounted local repository paths), `modelId`, and optionally `skill`. Register against a prepared workspace containing those repositories. Copy `examples/review/SKILL.md` to `<workspace>/skills/review/SKILL.md` or select a workspace skill. Supply `OPENAI_API_KEY` before starting the daemon. The example filters review requests for the configured user, handles synchronization/end-of-request events, records exact base/head IDs, prepares a distinct review worktree per head inside the associated workspace, and exposes findings/follow-up. Newer heads mark older conversation labels outdated. Findings are local; the example does not post GitHub reviews. It requires local Git access to both commits, or configured origin fetch access inside SBX. With manual workspace confirmation, use its declared preparation action after inspecting the plan.

**Jira assistant:** configure `baseUrl`, `cloudId`, verified `accountId`, `jql`,
`modelId` and optional `mcpServer` (default `jira`). Copy `jira-mcp.ts` alongside
the example and authenticate the host MCP profile. Remove the old agent `profile`;
Radar's background collector retains its separate TWG configuration. Structured
issue/comment completeness is required; partial comments fail without advancing
the cursor. See [server contracts and cutover](agent-mcp.md#jira-assistant).

Emit `{ "type": "jira.poll" }` with a new stable ID per scheduled poll. The assistant consumes bounded native issue/comment pages, tracks changes, ADF mentions and replies, retains ticket conversations and presents a summary/draft. Partial or malformed results fail visibly without advancing the poll cursor. Access is limited by configured JQL and account permissions. It does not post replies: `allowPosting: true`, old reply actions and pending post checkpoints fail explicitly without sending. Existing document/task versions and conversations remain intact. Reliable comment posting and uncertain-write reconciliation are separate [#42](https://github.com/ChristianMoesl/radar/issues/42).

**Datadog investigator:** configure `modelId`, `reads` with native MCP tool
arguments, optional `mcpServer` (default `datadog`), and workspace `runbook`.
Copy `datadog-mcp.ts` and authenticate the host MCP profile. Replace the old
agent `site`/`org`/REST query settings manually. Emit the existing `datadog.alert`
event; signatures and translation remain owned by the webhook adapter. The
investigator retains conversations, repeat consolidation and recovery history;
missing MCP evidence is explicitly partial. It exposes fixed read queries and
no remediation tool. See [read configuration](agent-mcp.md#datadog-investigator).
The core Datadog snapshot collector is independent and still uses host Pup.

Examples require explicit `fixture: true` to use the deterministic local model. It returns labelled test output and does not demonstrate real model quality. Never treat fixture findings as a real review or investigation.

## Persistence, recovery and lifecycle

One detached Node runner owns each instance's native SQLite store. The Go daemon uses newline JSON-RPC 2.0 over a private Unix socket, protocol **1**: `hello`, `deliver`, `interact`, `snapshot`, `watch`, `conversation`, `shutdown`. Stdout/stderr go to `runner.log`. RPC IDs are transient; source/event IDs identify durable admission. The host commits a receipt and a native event task atomically. The optional collection outbox holds only observations awaiting admission; execution lives in native tasks. There is no promise of execution ordering across independent tasks. Definitions implement their concurrency and routing policies.

The shared native RPC keeps its five-second cap and any earlier caller deadline.
Caller cancellation closes the connected socket to interrupt pending I/O, not
just the initial dial. Cancellation is checked before writing the encoded request,
before decoding a result into its target and again before returning. An observed
cancellation cannot certify RPC success, including a void shutdown reply. These
are cooperative point-in-time checks: bytes already sent may have taken effect,
and target decoding already entered is not rolled back. Closing the connection
does not revoke native admission, undo shutdown/delivery, prove a resource outcome
or authorize automatic retry/replay. No transport retry is added.

Native startup also checks absolute caller expiry, even before timer notification,
before entering workspace preparation and immediately before launching the runner
after host/socket/log preparation. Successful original and in-admission completion
returns are normalized against their own deadlines; an earlier completion deadline
cannot be swallowed by a provider. Existing native errors are preserved. Accepted
desired-state writes or an already launched/adopted runner are not rolled back or
proved absent, and an expired return grants no automatic retry. These point-in-time
checks are not retained cross-request startup preview authority or new controls.

Storage defaults to `$XDG_STATE_HOME/radar/agents/<id>` or `~/.local/state/radar/agents/<id>` (`RADAR_AGENT_ROOT` overrides it). Registration/config/token, store format, exclusive-owner SQLite, native agent SQLite, cached snapshot and logs live there. All are separate from the rebuildable tasks cache and disposable workspace. A SQLite exclusive lock prevents a second store owner. Daemon restart reconnects to the runner; runner crashes release the lock and supervision retries with bounded backoff. Intentional stop stays stopped. Killing the owning Node process during a checkpoint resumes native work when restarted.

Lifecycle controls require unambiguous matching native hello/snapshot identities
and a positive signed-32-bit snapshot PID. Larger JSON-safe integers are not native
process identities and cannot authorize shutdown or certify a stopped runner;
invalid cached snapshot PIDs are ignored too. Diagnostic counter projections
remain independent of PID/private process data. Invalid replies, EOF, RPC errors, cancellation
and timeouts are not stopped-state evidence, even for an intentionally stopped
registration: they cannot authorize workspace recovery, runner replacement or
registration removal. A cached snapshot is presentation only. A missing/refused
Unix listener retains the normal recovery/removal path only when no recorded
owner is alive. The independent PID record must be a stable regular file opened
without following its final symlink, at most 64 bytes, containing a positive
signed-32-bit PID. Missing records retain native semantics; unreadable, malformed,
unsafe, oversized or changing records are unknown, not dead owners. FIFO reads
never wait for a writer. Unknown owner evidence blocks replacement, shutdown and
registration removal without rewriting it; permission-denied liveness means a
process still exists. Shutdown acknowledgement alone is not completion: Radar
rechecks the record while waiting for both the snapshot PID and recorded owner
to exit. These point-in-time checks do not attest the socket peer's OS identity,
validate all ancestor directories or bind PID records to process incarnations.

The native service also has a private exact-registration stop capture for future
version-matched maintenance adapters. Capture inspects one registration, its
workspace binding, listener and independent owner evidence without changing
intent, preparing a workspace, reading private checkpoints or acquiring a lease.
It refuses busy/unknown evidence. Its shared-copy, one-use admission expires in
30 seconds and rechecks registration/root/instance/socket/owner identity and the
observed runner PID before using the existing native shutdown path. The typed
integration boundary requires exactly one explicit stop provider; it never falls
back to generic agent control. Capture retains a required trusted caller guard
without running it. Apply holds that guard across desired-state persistence and
native shutdown, rechecking native identity before the first effect. The caller
must supply fresh authorized scope/publication/consent admission. Missing, denied,
skipped, repeated or retained-for-later callbacks cannot bypass it or replay work;
a guard cannot hide a native error. Stop and removal close and drain their shared
execution callback before releasing manager serialization, including guard panic
unwinding. A recovered native callback panic remains failure, never successful
completion. Already-entered callbacks drain without rollback; this does not grant
an asynchronous caller fresh scope or resource admission. This native capture
remains private behind the finite schema-44 daemon/client/CLI/Pi projection.
Cancellation, drift or a lost reply never restores it. Desired-state persistence
is not rolled back after a later shutdown failure. These point-in-time guards do
not attest a PID incarnation or make filesystem checks transactional. A native
plan is not user consent; trusted adapters require separate fresh approval.
`runtime_controls` remains unsupported. Shutdown acknowledgement is not completed
agent work, a successful checkpoint, released leases or resource absence.

The private native stop plan also publishes an immutable shared `Observation()`
after an attempted effect sequence. It independently reads the matching stopped
definition (or exact original preserved registration), probes the selected native
listener and checks recorded-owner and captured snapshot-PID liveness. No listener
plus no live observed owner is point-in-time evidence, not PID-incarnation
attestation, completed work, released leases or workspace/sandbox absence. The
original directories and observed registration/owner/socket leaves must remain
stable across these bounded reads. Unsafe, replaced, cancelled or expired evidence
is unknown; partial native errors do not imply rollback or erase observed facts.
Inspection is memory-only, never a fresh probe or restored admission. Private
extensions are not native definition fields. Schema 44 now projects only this finite evidence through daemon/CLI/Pi stop
results as `observation`, separately from the unchanged handler outcome. Unknown
observations stay unknown after handler success; errors may coexist with observed
effects. No private evidence or new control permission is exposed.

The daemon's private adapter preparation now binds the exact registered feedback
caller, origin/feedback/installation scope and current task's exact agent ref.
Its captured final guard rechecks that scope, revision and resource-publication
status immediately before native effects. Private plans share the existing
bounded per-task maintenance retention and supersede cleanup previews, rather
than creating another cache or fabricated cleanup targets. The native monotonic
30-second deadline bounds retention; conservative accounting includes private
native fields and the full adapter/guard context, not just the small preview.
In-process execution consumes before further validation and invalidates resource
observations once native dispatch begins, including failed or cancelled returns.
These checks are point-in-time admission, not a transaction with all concurrent
collection or filesystem writes. [Exact registered-agent stop control](integrations/pi-agent-stop.md)
projects finite native facts through the strict schema-44 daemon/client/CLI/Pi
boundary, with current-daemon managed handler evidence and no startup/replay.
Pi now binds the complete immutable latest unexpired exact task/agent preview to
the registered feedback workspace and identified session. Preview reads require
fresh interactive approval; apply requires separate fresh exact-target interruption
consent. Desired false/native shutdown may interrupt unfinished work, not remove
registration/data/sandbox. Handler return is not process exit or verified resource
outcomes; broad runtime controls remain unsupported. No automatic retry or silent
replan after cancellation, failure or a lost reply. Persisted formats are unchanged.

Admission receipts are retained without automatic pruning; event/document history and runner logs can grow. There is no destructive data-deletion CLI. `radar reset` leaves agent data intact. Every registration, including a stopped one, pins its associated workspace against Radar cleanup/expiry. Additional active workspace operations use OS leases. To release the association:

```sh
radar agent stop counter
radar agent remove counter
```

Removal first requires a stable regular schedule checkpoint of at most 1MiB (or no checkpoint); unsafe, oversized or invalid state is preserved and refused, never reset. It pauses retained schedules before deleting registration, and preserves durable data, the ownership intent, workspace, sandbox and canonical note. It does not stop or delete the sandbox. Releasing this association does not establish cleanup eligibility: other owners, activity, leases and existing explicit cleanup/expiry policies still apply. If registration unlink fails after schedules were paused, that partial change is not rolled back or permission to retry. Archive retained data before any deliberate filesystem deletion. Reusing an ID reopens that retained store, so only use compatible definition code. Restore a removed managed registration with `agent add` and the same ID and compatible entrypoint/config; it reuses the retained ownership intent automatically. Explicit bindings still require their original `--workspace`. Never point an ID at unrelated retained work.

The native manager also has private exact stopped-registration removal admission.
Capture is effect-free, bounded and no-follow; it retains registration, workspace,
schedule and independent owner/socket identities, not checkpoint payloads. Copies
share one-use admission and the original monotonic 30-second expiry. Apply consumes
before refusal and reuses ordinary removal's stopped-owner checks and single
schedule-pause/registration-unlink executor. The original trusted caller guard
spans both effects. Cancellation, drift, denied admission, retained callbacks and
unknown/live owners refuse; failure or lost response never restores admission.
These are point-in-time checks, not an atomic filesystem/process transaction.
One explicitly capable native provider now delegates this admission through a
private typed interface. Registry selection requires exactly one provider, including
refusal of duplicate instances or same-name ambiguity; generic agent control or
a stop provider is never a fallback. The by-value view contains only exact agent
ID and total/enabled schedule counts at capture, not schedule names/payloads or
execution/resource outcomes. The source preserves the original guard, deadline
and shared consumption; the caller must separately budget its adapter/guard.
The private native plan now publishes a shared immutable `Observation()` only
after its first attempted execution finishes. This memory-only value is separate
from the handler error: a failed handler can follow observed effects, while nil
does not prove postconditions. Bounded no-follow registration and schedule rereads
bind the ORIGINAL captured root/instance identities before and after both reads.
Registration evidence is original-present, absent or unknown; reappearing or
unsafe replacement registrations cannot prove absence. Schedule evidence compares
a fixed private fingerprint of the complete decoded native state, including
pending payloads and admission metadata, with only enabled flags cleared. Original
missing/empty schedules must remain unchanged; they are never created by observation.
The original preserved checkpoint can instead be observed without claiming pause.
No private payload or history is retained. Cancelled/expired requests acquire no
detached observations; unsafe fields stay unknown. The timestamp bounds completed
point-in-time reads, not an atomic snapshot, later freshness, runner/workspace/sandbox
absence, other-owner release, cleanup eligibility or safe retry. Copies share the
same result; inspection never performs I/O or restores consumed admission.
Schema 44 projects only this finite native checkpoint evidence separately from
handler status through the daemon, CLI and Pi. Unknown observations stay unknown
even after handler success; failed handlers may still have observed effects.
This adds no control permission; persisted formats are unchanged.
The daemon privately binds the exact current retained task/agent ref and registered
feedback plus origin/feedback/installation scope through that unique provider.
Fresh scope, revision and resource-publication admission runs INSIDE the original
native final guard. Removal shares the existing 16-entry per-task maintenance
retention and stop/cleanup supersession; no second cache or fake cleanup targets.
The original native monotonic expiry is not extended; retained native and complete
adapter/guard context are budgeted together. Apply consumes before live checks;
failed/cancelled native return after guard entry invalidates cached resources and
may be partial, never rollback, safe retry or independently verified outcomes.
A finite schema-44 daemon/client projection now exposes this same admission and
executor through `diagnostics-maintenance`, operation `agent_remove`. Exact feedback
CLI/Pi removal requires the latest immutable
preview bound to this feedback workspace and identified Pi session plus SEPARATE
fresh interactive exact-target registration-removal consent. Stop consent is not
removal consent or cleanup/sandbox-deletion permission. The existing native `agent remove`
command is unchanged. [The daemon/client contract](integrations/pi-agent-removal.md)
discloses schedule-disable, registration-unlink/association-release and preservation
separately from capture counts and handler-only managed evidence. Trusted callers
must obtain separate fresh exact-target registration-removal consent. No implicit
stop, daemon startup, replay, cleanup or sandbox deletion is authorized. All existing
CLI/daemon/loaded-Pi diagnostics must match schema 44; reload installed Pi sources
separately. This is not a registry/data migration; persisted formats are unchanged.

The new ownership-intent format is version 1; it is additive and leaves existing registration, native store, workspace registry and Radar database formats unchanged. Existing explicit registrations require no migration and are not silently converted to managed ownership. Invalid ownership intents are rejected, never reset.

Retained `workspace.json` intent, nested binding/note, and explicitly supplied
prepared-note objects require exact known member names with no duplicates
(including escaped duplicates) or case-folded aliases. Ownership-note inspection
and native preparation refuse ambiguous identities before workspace planning,
provisioning/resumption or runner completion; they never normalize or repair the
retained evidence. Valid native optional defaults and unknown private extension
subtrees remain accepted, but those subtrees do not supply ownership authority.
This changes no persisted version/layout, schema44 capability or executor and
does not establish cross-request retained startup admission or retry consent.

Registration JSON and its workspace binding require exact known member names,
without duplicates (including escaped duplicates) or case-folded aliases. The
native decoder bounds registration bytes to 1MiB and each selected object to 64
members; diagnostic scans retain their narrower bounds. Unknown private extension
subtrees remain ignored, not ownership evidence. Ambiguous metadata is rejected
without rewriting it: unavailable ownership cannot become a zero-owner count or
permission to control a runner or remove resources.

The initial registration/store formats are version 1 and reject invalid/incompatible metadata rather than silently reset it. Definition reload is explicit with `radar agent restart`. Native task versions must remain recoverable; changing unfinished task semantics without a migration/version plan can block work. Future incompatible schema rollouts require inventory and read-only preflight before install, following `AGENTS.md`.

Tests establish process-crash recovery, not a universal host/power-failure guarantee. Native SQLite uses its published adapter transaction/WAL durability; backups and reliable persistent disks remain the operator's responsibility. External effects can happen before a checkpoint records their result. Repository setup commands may rerun after interruption and must be idempotent. Use native replay policies, stable operation IDs and reconciliation appropriate to each API. Never infer exactly-once external effects from atomic event admission.

## Develop and validate

```sh
go build -o /tmp/radar ./cmd/radar
RADAR_BINARY=/tmp/radar pnpm --filter @christianmoesl/radar-agent check
pnpm --filter @christianmoesl/radar-agent build
go test -p 2 ./...
pnpm check
```

The full review test uses the actual CLI/daemon, Git worktrees, note registry, a local deterministic model and isolated state. Other tests cover receipt loss, SIGKILL checkpoints, owner exclusion, stale actions, provider HTTP fixtures, workspace pinning and SBX command routing/failure.

The main-branch CI job **Durable agent in real SBX** also runs the review test inside one real SBX VM with Radar's published sandbox image and local kit. It uses the repository's existing Docker/SBX login and does not publish images. This verifies native file reads/writes, skill resources, review worktree preparation, daemon/runner recovery and failure without host execution after the sandbox stops. To reproduce on a disposable Linux machine with `/dev/kvm`, SBX 0.48.0+ and SBX login/network policy already configured:

```sh
go build -o /tmp/radar ./cmd/radar
pnpm install --frozen-lockfile
RADAR_BINARY=/tmp/radar RADAR_SBX_KIT="$PWD/sandbox/kit" \
  node --experimental-strip-types --test --test-timeout=180000 \
  --test-name-pattern='mode=sbx' agent-host/test/review.test.ts
```

The test creates and removes a disposable sandbox; it needs no model, Jira or Datadog account. `RADAR_SBX_KIT` can select another local kit, including one that pins an image digest. The independent sandbox-image workflow builds and tests the image and its private Docker daemon. The review model remains a labelled fixture. Real provider accounts and real model quality require separate validation; an SBX pass does not establish those results.

The SDK package shares the CLI and Pi extension's release version, even when its implementation is unchanged. The normal immutable-tag `release.yml` workflow stages both npm packages after validated binary publication; there is no separate manual agent-package workflow. A maintainer must bootstrap the renamed npm package if needed, configure `release.yml` as a **stage-only** trusted publisher, then review/approve each package's stage with 2FA. CI never directly publishes it. See [npm publishing](npm-publishing.md) for the existing staging procedure. No account or external credential is created by this feature.

See [guarded startup admission](guarded-agent-start.md) for the private retained workspace prerequisite and remaining control gates.
