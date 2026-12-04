# Native TUI responsiveness qualification

This extends the [event-first baseline](reactivity-baseline.md) from direct model calls to the actual Bubble Tea input parser, command loop, native Unix revision watch and default 60 FPS renderer. Historical production baseline: `7af9d17f95be`, measured 2026-11-20; integrated activation qualification is recorded below at `b03f4d62cded`. **No production rendering, transport, authority, action gate or snapshot-coalescing behavior is changed.** These controlled measurements do not establish OS keyboard-to-terminal paint latency or a production p95 guarantee.

## Fixture and boundaries

`internal/tui/responsiveness_test.go` constructs a 200-task, one-workspace-reference-per-task graph (199 synthetic anchors plus the registered baseline anchor), a 120×40 viewport and a warm native state/socket fixture. It seeds the model from the actual server projection: record IDs are not inferred from input IDs or row indexes. HOME/config/SQLite are isolated; no live runtime, network provider or user state is used.

An actual workspace provider collection is channel-stalled after observation. A correlated cleanup command for task A is independently channel-stalled; it is a test command, not a real cleanup. Navigation starts well down the list. Each of 20 windows sends managed-resource invalidations five milliseconds apart through `MarkResourceRefreshPending`, while bytes for navigation/search pass through an `io.Pipe` into Bubble Tea. The producer continues until that window’s publication frame is observed, with a 1024-notification safety bound; input and publication-to-output are both measured under the burst. Native responses carry the full task graph. Input and output are not injected as preconstructed model key/watch messages. The same unmodified `View` and default renderer produce the observed bytes.

While the same burst is still running, publication samples open Inspect on unrelated task B, call the native store's volatile `BeginOperation`, and observe its unique daemon operation ID in actual renderer output. Native failed outcomes are retained across subsequent revisions; the fixture checks all 20 identities/outcomes, local operation identity, correlated cleanup failure retention, ordered native revisions and non-starved input. These API-level operation publications do not execute a provider command or authorize cleanup. No polling tick is needed. That historical run measured the global Enter restriction only as blocked feedback. Current code instead reaches protected activation; its unregistered-target failure smoke sample is not successful activation evidence. The integrated fixture below separately qualifies both successful native paths.

Input acknowledgement is pipe-write entry through actual Update return; queue/decoder delivery and Update are separate raw columns. Output includes queueing, View and frame pacing until the expected new visible text is written. Escape only has an acknowledgement measurement: the selected row can remain unchanged, so its text is not valid proof of an Escape frame. Publication timing begins before the native in-memory publication call, then separates watch arrival, snapshot application and the first View of that revision. Its total is a conservative call-entry-to-output measurement, not pure notification time. A unique ID already written before the output observer is armed is recovered from bounded captured output; that timestamp can slightly overestimate the first matching write.

An earlier persistent-source-status burst probe stalled inside SQLite `fdatasync`, while the Bubble Tea loop and revision waiter were idle. That measured durable source persistence, not an Update/View lock or keyboard response. The retained loop uses the intended volatile managed-publication path instead; no database durability setting, provider code, timeout budget or safety gate was weakened. Provider execution and durable persistence remain separate costs.

## Historical local measurements (2026-11-20)

Linux amd64 shared QEMU sandbox, Go 1.26.10; the baseline model benchmark reported two execution threads. CPU/heap profiling was enabled for the retained native run, so its overhead is included. Fixture creation, initial persistent seeding and teardown are excluded from the individual timing intervals. One warmed program supplies 20 samples per main input/publication case; this is not 20 fresh processes or a production workload distribution. No cache eviction was performed.

All 161 timing observations, including tails, are retained in [tui-responsiveness.csv](performance/tui-responsiveness.csv). Median / nearest-rank p95 / maximum below are **milliseconds**; phase percentiles are not additive.

| Input | Samples | Acknowledgement | Expected output boundary |
| --- | ---: | --- | --- |
| Navigate down | 20 | 12.159 / 24.005 / 35.600 | 22.757 / 40.237 / 49.550 |
| Navigate up | 20 | 6.769 / 16.569 / 32.147 | 16.922 / 33.742 / 49.601 |
| Open search | 20 | 9.029 / 19.096 / 19.843 | 17.461 / 33.790 / 34.790 |
| Type search character | 20 | 9.879 / 20.658 / 21.563 | 16.498 / 33.772 / 36.980 |
| Open Inspect | 20 | 9.640 / 19.076 / 20.481 | 23.232 / 27.310 / 40.560 |
| Leave search / Inspect | 40 | 5.446 / 15.087 / 17.827 | Not measured |
| Blocked Enter (one smoke sample) | 1 | 12.247 / 12.247 / 12.247 | 30.882 / 30.882 / 30.882 |

| Publication stage (20 samples) | Median / p95 / maximum |
| --- | --- |
| Native in-memory BeginOperation call | 0.006 / 0.014 / 0.021 |
| Publication call entry to watch Update entry | 7.474 / 18.427 / 45.178 |
| Applying the native watch reply | 2.876 / 5.571 / 5.807 |
| First View for that publication revision | 1.136 / 2.359 / 4.287 |
| Publication call entry to renderer output | 16.989 / 33.155 / 49.446 |

The measured output fixture meets the provisional 100ms input-feedback and 250ms publication-to-output p95 budgets. It leaves useful headroom, not a reason to manufacture a rendering rewrite. The 100-iteration unchanged-production microprofile averaged roughly 5.32ms for navigation Update+View, 5.61ms for typing, 1.10ms for Inspect and 2.73ms for blocked Enter. Overview layout was about 31% cumulative CPU in that microprofile; Unicode/style rendering was also material. Those are averages/profile shares, not end-to-end percentiles or demonstrated performance defects. No snapshot dropping/coalescing or layout cache is introduced.

## Integrated activation qualification (2026-12-04)

The CHR-33 activation prerequisite is now integrated at production baseline
`b03f4d62cded`. `TestResponsivenessNativeActivationDuringCleanup` adds **20 fresh
programs for each of two paths**: switch to an existing unrelated session and
safely recreate/reopen a registered unrelated workspace. Each fixture has 200
tasks (two real registered anchors and 198 synthetic anchors), a 120×40 viewport,
isolated HOME/config/SQLite/notes, real workspace registration/canonical note
checks and native Unix revision transport. No live provider, user state or
network credentials are used.

The actual cleanup service is parked inside its tmux provider's `kill-session`.
Enter bytes pass through the real Bubble Tea parser and production workspace
manager; the offline tmux transport parks its `switch-client` independently.
After both native commands reach those boundaries, navigation, search and Inspect
continue while an actual workspace collection remains stalled and managed
invalidation revisions continue at 5ms intervals. The renderer must show Enter's
**Starting session** feedback, subsequent selected rows/query/Inspect and a new
native operation ID. A successful native switch then quits the unmodified
program while cleanup is still parked. The fixture never swallows `QuitMsg`,
fabricates an activation reply or counts provider completion as input latency.
The real registered target is recovered from the daemon projection, not a row
index. Cleanup/activation request identities, focus/scroll and nondecreasing
native revisions are checked throughout. Existing burst/removal/error and
reversed-outcome native tests retain the other correctness contracts.

These are controlled **pipe-entry-to-renderer-write** observations, not physical
keyboard, terminal-emulator paint or a portable production percentile. Enter's
output column measures acknowledgement/progress feedback, **not completion of
the native switch**. Setup/registration, deliberately stalled provider work and
teardown are outside those intervals. Each path supplies 20 fresh-program
samples per visible case and 40 acknowledgement-only Escape observations. The
shared Linux amd64 sandbox used Go 1.26.10; CPU/heap profiling was enabled during
the retained run. All **360 observations**, including every tail, are retained in
[tui-responsiveness-integrated.csv](performance/tui-responsiveness-integrated.csv).
Values below are milliseconds, median / nearest-rank p95 / maximum; phases are
not additive percentiles. Live/reopen samples ran serially, not as paired
before/after comparisons.

| Input / feedback | Live acknowledgement | Live output | Reopen acknowledgement | Reopen output |
| --- | --- | --- | --- | --- |
| Enter progress | 0.489 / 13.322 / 27.764 | 18.406 / 39.676 / 53.642 | 0.640 / 9.681 / 17.386 | 19.680 / 36.299 / 38.001 |
| Navigate down | 9.667 / 14.672 / 31.105 | 23.027 / 29.938 / 45.915 | 4.299 / 11.795 / 17.828 | 18.506 / 30.019 / 31.828 |
| Navigate up | 5.415 / 21.661 / 24.653 | 16.523 / 35.589 / 48.690 | 5.347 / 14.987 / 24.741 | 16.673 / 31.855 / 41.162 |
| Open search | 6.489 / 19.394 / 47.169 | 16.619 / 33.644 / 65.215 | 4.659 / 12.087 / 13.717 | 16.250 / 22.238 / 22.449 |
| Type search | 6.744 / 16.025 / 18.716 | 17.058 / 33.414 / 33.774 | 5.260 / 8.488 / 11.354 | 16.737 / 23.626 / 24.851 |
| Open Inspect | 8.368 / 13.886 / 14.937 | 16.012 / 27.277 / 28.224 | 6.501 / 7.405 / 10.104 | 13.633 / 23.187 / 23.264 |
| Escape (acknowledgement only) | 5.356 / 17.264 / 22.354 | Not measured | 3.515 / 10.819 / 12.020 | Not measured |

| Publication phase (20 per path) | Live | Reopen |
| --- | --- | --- |
| Native BeginOperation call | 0.006 / 0.009 / 0.010 | 0.006 / 0.007 / 0.009 |
| Call entry to watch Update entry | 7.180 / 13.613 / 66.998 | 5.576 / 8.137 / 8.412 |
| Apply native watch reply | 2.746 / 5.198 / 5.271 | 2.520 / 2.779 / 3.255 |
| First View of publication revision | 0.245 / 2.083 / 2.300 | 0.215 / 1.322 / 2.445 |
| Call entry to renderer write | 16.494 / 33.345 / 82.787 | 16.567 / 17.513 / 25.872 |

All visible input cases and native publication cases meet the unchanged
provisional **100ms input-feedback p95 / 250ms publication-to-output p95** budgets
on this integrated fixture. The largest visible-input p95 is 39.676ms; publication
p95 is 33.345ms live / 17.513ms reopen. This closes the missing controlled
activation measurement, not a production latency guarantee or the epic's
cross-entry-point recovery/convergence qualification.

The whole-fixture CPU profile included 23.81s of samples: style rendering was
21.55% cumulative and overview layout 10.75%; setup, serialization and observation
also contribute. These are workload/profile shares, not a synchronous I/O root
cause, phase percentiles or demonstrated redundant work. Together with measured
Update/View timings and continued input while native commands are parked, the
evidence justifies **no production optimization**: rendering, action gates,
transport, snapshot ordering, durability and coalescing remain unchanged.

The explicit native CI responsiveness stage now has a 240s **aggregate package
allowance** for 40 additional fresh native fixtures. The 5s liveness guards and
provisional latency budgets are unchanged; CI still checks functional
ordering/progress/focus/error contracts rather than flaky percentile assertions.
The retained profiled responsiveness run passed all 46 test/package events;
full TUI and full TUI race each passed all 900 events. The full race used a 600s
aggregate allowance and finished in 191.5s, without a race report. Local vet,
source build and TypeScript typecheck also passed. Exact native platform CI
results belong with the delivered commit; a cross-compile is not native execution.

## Regression and reproduction

`TestResponsivenessSnapshotBurstPreservesFocusAndFailures` applies 200 ordered snapshots, preserving selected identity, stable-layout scroll, a correlated failure and another active operation. Removing the selected item preserves pinned unavailable Inspect and chooses the adjacent overview fallback. A delayed older snapshot cannot resurrect that item, certify the pending graph as fresh, erase native/local errors or finish another operation. The native loop additionally checks actual keyboard decoding, renderer progress, operation history and watch ordering under bursts.

```sh
# Real parser/command-loop/renderer plus deterministic state contracts.
go test -v ./internal/tui -run '^TestResponsiveness' -count=1 -timeout=240s

# Existing model-only cost/profile comparison; no percentile assertion.
go test ./internal/tui -run '^$' -bench '^BenchmarkReactivityInput$' -benchtime=100x -count=1
```

For CPU/heap profiles add `-cpuprofile`, `-memprofile` and `-o` paths outside the checkout to the first command, then inspect them with `go tool pprof`. Functional CI gates ordering, liveness and state/focus/error contracts, not flaky percentile thresholds. The existing native matrix includes these tests on Linux amd64, Linux arm64 and macOS arm64. Local cross-compilation is not native macOS execution; exact CI evidence belongs with the delivered revision.

## Remaining acceptance limits

A pipe/output writer is not a physical keyboard, PTY/terminal emulator, tmux paint or OS scheduling trace. The current fixture cannot rule out a real user's terminal/input problem. It does not qualify replacement-version checksum handling, all payload sizes, all viewport shapes or production source/provider latency. The integrated section closes the previously missing controlled unrelated-workspace activation measurement under the shared pipe-to-visible-output contract. It does not complete the epic: cross-entry-point convergence, watcher loss/unavailability and restart recovery remain CHR-36 qualification scope. Physical input/terminal paint and real-provider latency remain unmeasured; the controlled results cannot rule out a user-specific terminal problem.
