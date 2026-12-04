# Reactive workflow: convergence and recovery qualification

Final event-first qualification (2026-12-04), extending production baseline
`2b47427df2e3`. This is a set of connected native-boundary tests, **not** a claim
that one fixture simulates every failure simultaneously or that offline runtime
transports qualify real SBX/tmux/terminal behavior. No collection capability,
polling cadence, cleanup/lifecycle/identity guard or persisted schema is removed.

## Acceptance and evidence map

| Scenario | Reproducible evidence / enforced contract |
| --- | --- |
| Cleanup A with unrelated existing-target B | `internal/tui/cleanup_activation_native_test.go`, `agent_activation_native_test.go`, `responsiveness_activation_test.go`: actual cleanup service and frontend manager, native command boundaries, both live switching and registered reopening. Dashboard and Agents retain independent request identities, progress and errors. |
| Shared/canonical resource conflicts, lifecycle and partial failure | `internal/integration/workspace/bundle_overlap_test.go`, `cleanup_admission_test.go`, cleanup/lease/GC suites: real Git/files/registry/notes with offline tmux/SBX transports. Same-target, aliases, shared runtimes and protected references refuse unsafe overlap; failed native calls retain the successful prefix and registration when independent absence cannot be verified. |
| Prompt managed publication from TUI/CLI/Pi | `internal/server/managed_operations_test.go`, `internal/tui/managed_operations_test.go`, `cmd/radar/main_test.go`, `local_refresh_test.go`, `test/pi-radar/extension.test.ts`: shared daemon task mutation or `resources-mutated` notification, native revision-watch delivery, reported versus executed evidence, bounded local requests without global/remote collection acknowledgement. Pi plan drift requires renewed confirmation and partial progress remains explicit. |
| Stale/out-of-order results and bursts | `internal/tui/operation_overlap_test.go`, `responsiveness_state_test.go`, task-service `resource_publication_test.go` and `refresh_concurrency_test.go`: old snapshots cannot clear pending or finish another request; focus, pinned inspection and task/kind-local failures survive. Fixed-window scheduler tests prove one active read plus one dirty follow-up, not a trailing debounce extended forever. |
| Supported external filesystem changes | `internal/tui/workspace_watch_test.go`: real OS rename/remove/recreate → production scheduler → actual workspace provider → task service/store → Unix watch → Update/View. A stalled read retains a real event for one follow-up. Missing anchors show existing source-health diagnostics, never invented cleanup or ownership. |
| Lost events, overflow and unavailable attachment | `internal/workspacewatch/watch_test.go`, `native_test.go`: fake-clock overflow/closed-channel/backend/add/drop failures and real root/parent recreation. Recovery requests authoritative reads and reattaches bounded coverage; healthy maintenance does not become source polling. |
| Lost invalidation plus temporarily unavailable provider | `TestRefreshPollRecoversLostInvalidationAndUnavailableProvider` runs real task-service publication through the unchanged production `refreshLoop`, with synthetic time/provider facts and **no invalidation requests**. First local poll reports partial health; next healthy poll publishes changed source facts. Provider-specific retention is not invented by the scheduler. `TestRefreshSlowFullDoesNotPauseLocalSchedule` separately proves a slow remote read cannot pause local polls. |
| Disconnect and authoritative catch-up | `TestWatchInstanceReconnectsWithoutReplayingUnknownOperation`: actual refused Unix connection, existing two-second retry and same-daemon catch-up. Dashboard rows update; revision fence, active session request and unknown cleanup failure survive; dispatch count stays one. A pinned failure dialog deliberately retains its initiating context rather than retitling itself from a newer row. |
| Daemon restart | `TestWatchInstanceRecoversAcrossNativeDaemonReplacement`: actual replacement server/store at the same socket, lower/equal/higher revision cursors. Only the sequential watch establishes the new daemon namespace; old fetch/watch/mutation replies cannot restore retired state. Volatile daemon operation history resets without certifying a local unknown request. |
| Accepted CLI/Pi request with lost reply | `TestCLIRequestDoesNotReplayAfterUnknownOutcome`: real CLI subprocess and Unix transport for task mutation, GC and agent action, lost and malformed responses. Pre-repair reproduction accepted **two** effects; fixed adapters accept **one** and report partial/unknown outcome. `TestDaemonRequestStartupOnlyBeforeDispatch` preserves ordinary cold-start startup only after a failed dial. Pi's `unknown reconciliation outcome never redispatches or silently replans` retains one apply and no invented successful resource-reload message. |

## Supported events and remaining polling

- Managed daemon task changes publish author-owned state immediately. Confirmed
  cleanup/GC publish native execution/results. Success **and partial/error**
  paths request local reconciliation before returning, without awaiting it.
  Client-side workspace changes report possible effects; `reported` is not
  daemon-confirmed execution. [Managed publication](managed-publication.md)
  describes the exact entry points and resource-epoch fences.
- Filesystem coverage is **registered anchor directory presence**, root/parent
  replacement and reattachment. Direct entries only; at most two directory
  paths, not recursive repository/member trees. Events invalidate observations,
  never author task state. SQLite/WAL, arbitrary notes, Git dirty/index/branch
  state, member changes and runtime lifecycle have no newly claimed event feed.
  See the [watcher contract](reactivity-baseline.md#implemented-anchor-presence-watcher).
- A fixed **100ms** coalescing window bounds idle scheduling. Continuous bursts
  cannot defer it; an event during collection retains one follow-up. The
  provisional ≤500ms invalidation-to-request target excludes busy-collector
  queue wait and provider work. Fake-clock tests, not sample percentiles, gate
  maximum deferral/request counts.
- **15-second local and two-minute full** reconciliation remain unchanged,
  including discovery, dropped events, unsupported/unavailable watchers and
  sources without reliable events. Workers remain independent; remote
  GitHub/Jira/Terraform/Datadog capabilities are not converted into local-only
  collection. Activity notifications and the agent manager's existing
  two-second status checks remain. GC's hourly check is unchanged.
- Watcher maintenance retries coverage every 15 seconds and does not itself
  replace source polling. Revision long-poll's 30-second timeout is not its
  publication latency; published changes wake it. Transport failure retries
  after two seconds, retaining the current fence until authoritative catch-up.
  None of these cadences bounds provider/lock completion during an outage.

## Diagnosing pending and recovery

1. Distinguish **local request progress** from daemon evidence. `running` can
   include validation; `succeeded`/`partial`/`failed` describe native handler
   observations. `reported` acknowledges client-reported possible changes.
   Detailed removal counts/errors stay with the initiating response. Recent
   daemon history is volatile/bounded (64 terminal/reported entries), not an
   audit log, replay token or durable recovery job.
2. `resource_refresh_pending` means managed resource observations await a
   complete current-epoch read. It does not undo successful prefix removal,
   claim a usable workspace or grant new deletion consent. Failed, canceled or
   superseded reads cannot certify freshness. Independently inspect **Sources**
   (`s`), source details and daemon logs: external partial health can exist even
   when this managed-mutation marker is false.
3. For an anchor missing/restored event, inspect `workspace partial` / `workspace
   anchor is missing`, retained registration and the next authoritative read.
   Watch degradation/restoration logs describe coverage, not provider recovery.
   Missing events fall back to normal reconciliation; synchronous
   `radar refresh-local` is available for an explicit fresh read. It does not
   retry the original destructive command.
4. A CLI write/read/decode error reports **partial or unknown; do not replay
   automatically**. Only a failed socket dial proves non-dispatch and permits
   startup/reissue. Reconnect and inspect actual authoritative state/resources
   before a new action. Cleanup retry refreshes/repreviews the original identity
   and requires explicit confirmation again. A transport error, vanished file,
   restart or cleared spinner never proves no effects or successful cleanup.

## Measurements: before, integrated and recovery

Historical raw data and exact boundaries remain in [baseline](reactivity-baseline.md)
and [native responsiveness](tui-responsiveness.md). No production rendering or
provider optimization is attributed to this qualification. These are different
fixture runs, **not paired before/after speedup measurements**.

| Boundary | Historical | Integrated / current |
| --- | --- | --- |
| Input → renderer write (largest per-input p95) | Native burst fixture: 40.237ms; blocked Enter was only one smoke sample | Native cleanup + B activation: 39.676ms live / 36.299ms reopen; successful paths, 20 fresh programs each. Unchanged 100ms provisional budget. |
| Publication call entry → renderer write p95 | 33.155ms, native volatile publication | 33.345ms live / 17.513ms reopen; unchanged 250ms provisional budget. Provider execution is deliberately parked, not charged as render time. |
| Supported external detection | No event-driven trigger; explicit read or next eligible poll | Real anchor rename/remove/recreate: receipt p95 0.797ms; fixed-window receipt-to-read-start p95 101.447ms on the idle fixture. No worst-case outage guarantee. |
| Provider / read-publication / model render | Initial explicit one-missing-anchor provider p95 1.18ms; complete refresh p95 52.92ms; separate native catch-up/apply/View fixture | Fresh filesystem observations below separate actual provider duration, whole read/publication, watch and model/View. Different operation mix; do not subtract independent percentiles. |

Fresh filesystem samples: five serial runs × four changes = **20 observations**
on 2026-12-04, Linux amd64 shared QEMU sandbox, Go 1.26.10, warm workspace-backed
fixtures, one real registered anchor, isolated HOME/config/SQLite. No cache
flush, live runtime/provider, periodic tick or profiler. Fixture construction is
excluded. All tails remain in [reactive-workflow-filesystem.csv](performance/reactive-workflow-filesystem.csv).
Milliseconds, median / nearest-rank p95 / max:

| Stage | Median / p95 / max |
| --- | --- |
| Filesystem change entry → invalidation receipt | 0.465 / 0.797 / 1.707 |
| Receipt → local read start (includes fixed window) | 100.947 / 101.447 / 101.626 |
| Actual workspace provider Collect | 1.922 / 2.663 / 2.693 |
| Whole read and publication | 31.643 / 39.536 / 40.937 |
| Read start → native watch return | 4.307 / 7.283 / 225.189 |
| Watch return → model Update and View construction | 8.167 / 13.634 / 16.385 |

The read and watch intervals overlap; watch can return before the refresh call
finishes and its long tail is retained. Neither is pure publication time. This
filesystem test constructs View, not actual terminal output. The native input
fixture separately measures parser/queue/Update/View/default renderer output;
neither fixture measures physical keyboard or terminal-emulator paint.

## Reproduction and validation boundaries

```sh
# Native event/restart/reconnect and loss/recovery ordering (no live accounts).
go test -p 2 ./internal/workspacewatch ./internal/localrefresh ./internal/tui \
  -run '^(TestWatch.*|TestNativeWatch.*|TestLocalRefreshRequests.*|TestWorkspaceWatcher.*)$' -count=1

# Five runs produce the 20 filesystem timing observations above.
go test -v ./internal/tui -run '^TestWorkspaceWatcherUpdatesRealSourceHealthWithoutPeriodicTick$' -count=5

# Actual CLI transport, safe cold start and production polling fallback.
go test ./cmd/radar -run 'TestCLIRequestDoesNotReplay|TestDaemonRequestStartup|TestRefreshPollRecovers|TestManagedInvalidation|TestRefreshSlowFull' -count=3

# Native cleanup/activation + parser/renderer, including all 40 activation fixtures.
go test -v ./internal/tui -run '^TestResponsiveness' -count=1 -timeout=240s

# Pi confirmation, partial/unknown outcomes and session publication.
node --experimental-strip-types --test test/pi-radar/extension.test.ts
```

Local unskipped TUI passed **901 test/package events**, including these native
fixtures; full TUI race passed the same 901 with no race report. Core client,
server, state, task-service, watcher, scheduler, cleanup, lease and GC suites
passed 2739 events; core race passed 2155. Selected whole-bundle/workspace
regressions passed 290; CLI passed 637, excluding only the existing foreground
authentication/dashboard-session fixtures that execute scripts on sandbox's
noexec temporary filesystem. Three-repeat recovery race passed 102 events.
`go vet ./...`, `make build`, TypeScript typecheck, all **106** extension tests
and Darwin arm64 CLI/TUI test compilation passed. Cross-compilation is not native
macOS qualification; exact-commit Linux/macOS CI evidence belongs in Linear.

The unrestricted local `pnpm test` attempt is **not green**: 2804 passed and 40
failed, including offline-Pi launch/installed-package and release/SSH fixture
executions blocked by the sandbox temporary-filesystem/tool environment. No
release/publishing workflow was dispatched; these were offline test fixtures.
A direct Python launch of the local pnpm shim returned ENOEXEC; invoking it
through bash restored typecheck. No sandbox mount, credential, policy or
production safeguard was changed to obtain a pass. Earlier red reconnect/poll
probes also exposed incorrect fixture assumptions (pinned error-dialog titles,
provider-specific retention and task-title authority); final tests assert the
actual source/view contracts rather than changing those product semantics.
