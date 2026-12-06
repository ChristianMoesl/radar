# Architecture

Radar is a CLI-first Go application with a terminal UI, scriptable commands, workspace management, and a shared backend daemon.

## Components

- `cmd/radar/`: single Go binary with TUI, CLI, and daemon modes.
- `internal/tui/`: Bubble Tea terminal UI.
- `internal/integration/`: source-neutral capability interfaces, observation model, and source-compiled implementations. Provider commands, parsers, identities, settings, and workspace drivers stay below this boundary.
- `internal/integration/obsidian/`: Obsidian-authored task notes, mutations, status, and open action.
- `internal/integration/github/`: GitHub source facts and remote state resolution.
- `internal/integration/terraform/`: personal tfctl run collection, plan summaries, bound recovery, and source actions.
- `internal/integration/datadog/`: Datadog monitor source facts and recovery reconciliation.
- `internal/integration/git/`: Git worktree source facts, repository identity, cleanup, and code-workspace provider.
- `internal/integration/jira/`: Jira Cloud issue source facts and remote state resolution.
- `internal/integration/tmux/`: tmux session source facts and active multiplexer provider.
- `internal/integration/sbx/`: Docker sbx sandbox source facts, authentication, actions, runtime naming, and cleanup.
- `internal/app/`: explicit assembly of the active integration set.
- `internal/cleanup/`: shared application service for cleanup preview aggregation and ordered provider execution.
- `internal/integration/workspace/`: managed-workspace source, workspace manager, declarative reconciliation, Pi launch arguments, provider command orchestration, and the versioned workspace-group registry.
- `internal/pi/`: Pi option validation, default agent instructions, the launch-only install notice, and extension contract tests.
- `extensions/pi-radar/`: normally installed Pi package for registered-workspace tools, instructions, skills, and activity.
- `internal/workspacegc/`: completion-based retention, registered-workspace expiry, and target selection for garbage collection.
- `internal/server/`: Unix socket API used by TUI and CLI commands.
- `internal/taskservice/`: authored mutations, source-scoped cache publication, and coordination with in-flight collections.
- `internal/collector/`: orchestrates integration collection, observation projection, and remote state resolution.
- `internal/notification/`: detects newly actionable tasks and delivers host OS notifications through the optional macOS notifier companion.
- `internal/state/`: local persistent task cache/state and durable source-ref linking.

## Process model

There is one long-running daemon per user:

```text
TUI / CLI -> Unix socket -> radar daemon -> collectors
```

Activity producers publish through the generic `ActivityPublisher` capability using `radar activity <idle|busy|waiting>`. The tmux provider owns pane state; core never parses Pi events or tmux options. Activity publication has a two-second deadline and then requests a best-effort one-second `resources-mutated` acknowledgement. The daemon marks observations pending and enqueues bounded background local collection, rather than delaying the producer on collection. The normal local poll recovers a missed notification.

All frontends share the same daemon and state. This avoids duplicated polling and keeps interactive and scriptable status reads fast. The daemon refreshes local sources every 15 seconds and performs a full refresh, including remote sources, every two minutes. After each refresh, it compares the previous and current filtered task views and sends a host notification for tasks that newly enter `immediate` or `attention`. Completed garbage-collection runs also report their result through a host notification; automatic runs notify only when they delete workspaces, while explicitly triggered runs always report their result. On macOS, the optional `RadarNotifier.app` companion delivers notifications and opens the relevant task or GitHub pull-request URL when clicked. If the companion is absent, notifications are disabled without affecting the daemon. Other operating systems currently use a no-op notifier.

Managed changes also publish volatile target-scoped operation evidence and request background local reconciliation through a fixed 100ms coalescer. Requests received during collection retain a follow-up pass; remote collection is not triggered. Pending/freshness changes wake the same revision watch even when task observations are unchanged. See [managed publication](docs/managed-publication.md) for the entry-point audit, evidence/retention limits and recovery semantics.

Registered workspace anchor presence also invalidates local observations through nonrecursive filesystem watches on the configured root and its nearest existing ancestor. Events enqueue the same bounded local scheduler; only the workspace provider determines source health. Overflow/unavailable coverage requests recovery, logs degradation and retains unchanged polling. See [watcher coverage and recovery](docs/reactivity-baseline.md#implemented-anchor-presence-watcher).

Refresh work must scale with current active work, not accumulated history. Authoring sources are read first to obtain durable tracking bindings, including after a cold cache reset. Other sources then collect concurrently from isolated copies of the previous task projection, resolving explicit bindings through provider-owned capabilities before Radar aggregates observations in integration registration order. Remote reconciliation remains sequential and deterministic because reconcilers may perform follow-up API requests for disappeared items. They must not repeatedly fetch tasks or source refs already known to be `done`; durable terminal state remains authoritative unless the source appears active again.

Radar keeps one command-line entry point; the macOS installer additionally provides a noninteractive notifier companion:

```sh
radar
radar daemon
radar status
radar tasks
radar refresh
radar reset
radar stop
radar restart
radar create --repo <repo> --base <branch> --name <name>
radar reconcile-workspace --request <json> [--workspace <path>] [--preview]
radar workspace-context [--workspace <path>]
radar repository-refs --repo <repo>
radar cleanup <task-id>
```

## Communication

The TUI and scriptable commands do not call integrations directly. They talk to the daemon over a Unix socket.

CLI results are human-readable by default and explicitly machine-readable with `--json`. Rendering lives in `cmd/radar/output.go`; it does not change the daemon protocol or persisted data. The workspace capability exposes typed introspection results so the CLI can render them without importing concrete integrations. Pi and editor JSON consumers explicitly request `--json`.

The socket protocol is newline-delimited JSON with a tiny request model:

```json
{ "method": "tasks" }
{ "method": "summary" }
{ "method": "refresh" }
{ "method": "reset" }
```

## Task model

Radar separates source-system facts from the user-facing task shown in the UI:

```text
SourceRef(s) + rebuildable TaskRecord cache => Task
```

- `SourceRef`: a normalized reference/fact from a source system, such as a GitHub PR, Jira issue, Datadog monitor, local git worktree, or tmux session. Source refs have source-stable IDs like `github:pr:owner/repo:123`, `jira:issue:ABC-544`, `datadog:monitor:123`, `git:worktree:<path>`, or `tmux:session:<server_pid>:<session_created>:<session_id>`.
- `SourceRef.Role`: every ref is explicitly `authoritative` or `informational`. Authoritative refs participate in title, attention, identity, linking, lifecycle, and active-resource decisions. Informational refs are inspectable and openable only. Providers emit authoritative refs unless they intentionally collect an informational association.
- `SourceRef.LinkingKeys`: source-owned join keys that tell Radar which authoritative refs describe the same work. Examples: `mark:ABC-544`, `workspace:/repo/worktree`, `workspace-group:<id>`, `branch:owner/repo:feature-ABC-544`, or `github:pr:owner/repo:123`. Configured linking marks use the mandatory `linking_mark_prefixes` allowlist and are extracted inside each source provider through the generic matcher; other keys remain source-owned. GitHub owns PR-to-Jira marks from exact configured references. One source-branch mark takes priority over title and PR commit references; multiple branch marks disable automatic issue/branch joins. Without a branch mark, title, complete PR commits, and an opt-in whole-line description reference contribute deduplicated marks. For an eligible PR with a conflict-blocked primary join, `SourceRef.FallbackLinkTarget` names an exact alternate source ref. Jira can discover this issue without selecting a task for it; state qualifies the alternate group before replacing any inferred link. Jira does not read GitHub identities or Development-panel relationships. Explicit authored bindings cover references with no key. Base branches and PR status do not establish or invalidate ownership. Informational refs expose no linking keys.
- `SourceRef.CanonicalKey`: the source-owned fallback identity for a standalone ref when no linking mark exists. Examples: a Git worktree uses `workspace:<path>`, while a GitHub PR uses its PR source-ref ID.
- `SourceRef.URL`: a generic openable URL. If a source ref has a URL, frontends may offer an open-link action without source-specific URL inspection.
- `SourceRef.SourceLabel` and `SourceRef.DisplayOrder`: generic presentation values stamped from the integration descriptor, so frontends and state never need source-name switches.
- `SourceRef.EntityID`: an opaque source-owned external entity identity used to correlate authoritative and informational representations without contributing task identity or linking.
- `SourceRef.Activity`: reports transient `busy` or `waiting` activity owned by that authoritative source; the zero value is idle. Active authoritative refs reduce with waiting above busy above idle, with busy/waiting vetoing completion. Authored handoffs contribute attention after activity settles.
- `SourceRef.InUse`: reports that a local resource is currently occupied, without requiring core to understand provider status metadata. Occupancy alone is not a cleanup blocker: attached tmux sessions can be removed with eligible completed workspaces, terminating their commands.
- `SourceRef.Authored`: marks the ref handled by the task-authoring capability, so frontends can offer mutations without checking a source name or metadata key.
- `SourceRef.Lifecycle`: classifies an authoritative ref as a `work_item`, `workspace`, or supporting `resource`.
- `SourceRef.Authority`: declares lifecycle ownership as `primary`, `contributing`, or `none`. Core lifecycle rules consume this generic value without source-name checks.
- `SourceRef.ProvidesWorkspace`: declares that an authoritative ref owns the persistent local working directory in its absolute `Path`. `WorkspaceEntry` selects the anchor to open, `WorkspaceID` groups related resources, and `WorkspaceAnchorPath` carries a source-owned canonical artifact such as an authored note. These fields let frontends and cleanup operate without source-name checks. The ref also emits the matching cleaned `workspace:<path>` linking key.
- `SourceRef.Presentation`: source-compiled title preference/order and workspace-name hints consumed generically by state and frontends.
- `TaskRecord`: rebuildable Radar cache state. It provides cache-local numeric task IDs, projected lifecycle, known source ref IDs, first/last seen timestamps, and acknowledgements. A record without authoritative refs is not projectable.
- `Task`: the current projected user-facing task served to the CLI/TUI. It has a Radar-owned integer ID, projects the strongest current activity from active authoritative source refs (waiting before busy), and is computed from current source refs plus the matching task record.

The pipeline is:

```text
collect integration Observations
→ project observed SourceRefs into candidate Tasks
→ match/update SourceRefRecords
→ durably link SourceRefRecords into TaskRecords
→ project Tasks
→ serve Tasks
```

The local state file persists `TaskRecord`s and `SourceRefRecord`s as a rebuildable cache. `Task`s are disposable projections for the socket protocol, CLI, and TUI. Source refs remain source-system facts with first/last seen timestamps and an active flag. Authored task mutations go through `TaskAuthoringProvider`, then collect only that provider (currently Obsidian) and re-project using cached observations from the other sources. They bump the daemon revision so watchers receive the new projection without waiting for Git, tmux, SBX, or remote collection.

Dashboard snapshots scope that revision to a volatile `daemon_id` sharing the native operation namespace. Revision watches send `watch_daemon_id`; a different identity returns a full current snapshot without waiting on the old numeric cursor, including restart between successful connections. Only the TUI's sequential watch adopts a replacement daemon, rejecting late old fetch/mutation snapshots while retaining local operation outcomes. No command is replayed, and the identifier is not provider evidence, authority or persisted state. See [daemon replacement recovery](docs/reactivity-baseline.md#daemon-replacement-recovery).

Authored task deletion uses `task-delete-preview` and `task-delete` through the same authoring capability. The confirmed preview binds the cache-local task ID to its source identity, exact target path, and provider-owned revision; a reassigned ID or changed note fails closed. Obsidian holds the shared workspace note lock while checking for workspace references and atomically moving a private directory or archived note to a unique vault `.trash/` container. The task service fences in-flight collection, excludes the deleted ref from collection fallbacks, and publishes only the refreshed authoring source. The response carries a deletion result with original/trash paths and the current task list, not a required surviving task. Remote refs are untouched and can keep the aggregate visible. Deletion needs no tombstone or cache schema change because the source artifact is outside collection; restoring it manually restores its source identity.

Radar groups authoritative work by linking mark and source-owned linking keys. Without a linking mark, authoritative source-provided canonical keys decide standalone identity; for example, Obsidian tasks use `obsidian:task:<uuid>`, local workspaces use `workspace:<path>`, GitHub PRs use `github:pr:<repo>:<number>`, and Jira issues use `jira:issue:<KEY>`. Informational refs never provide canonical or linking identity. Each source ref belongs to one task record at a time.

Source providers own all source-specific identity, linking, lifecycle, workspace capability, and presentation rules. Adding a new source should not require editing `internal/state` to teach it about the source's name, IDs, branch formats, URLs, linking-mark extraction, title precedence, or remote/local behavior. The source must populate `SourceRef.ID`, `SourceRef.EntityID`, and `SourceRef.Role`; authoritative refs also declare `SourceRef.Lifecycle`, standalone/linkable refs populate `SourceRef.CanonicalKey` and `SourceRef.LinkingKeys`, and persistent-workspace owners set `SourceRef.ProvidesWorkspace` with an absolute path. State persists refs, matches targeted observations first, links only authoritative refs, chooses linking marks first, and projects tasks.

## Task lifecycle

Radar has four active categories and one historical category:

- `immediate`
- `attention`
- `in_progress`
- `low_priority`
- `done`

The high-level categorization rules are documented in [docs/attention-algorithm.md](docs/attention-algorithm.md).

Collection and durable linking are separate steps. Integration code talks to external systems and produces observations/source refs with source-owned linking keys. Core collection projects those observations into candidate tasks. An observation may carry a generic target Radar task ID when a ref must associate with an existing task without contributing identity. State matches this stable numeric ID before canonical/source-ref matching. This is how title-discovered informational Jira refs stay on each mentioning task, and it is available to future integrations without teaching state to parse source-specific keys. The state store links only authoritative refs, merges records that describe the same work, and then projects one user-facing task per task record.

An open normal Obsidian note emits `low_priority`; urgent emits `immediate`; done emits `done`. Live supporting refs may promote an open task to `in_progress` or `attention`. If any primary work-item ref is active, only primary refs decide the projected completion and reopening. After full collection, remote reconciliation, and state linking, `collector.ReconcileAuthoredTasks` asks the primary source's `TaskLifecycleProvider` to reopen automatic completion on confirmed active work or persist completion when all authoritative contributing work items are confirmed done and the reopen baseline permits it. Explicit Done captures each contributor's stable provider-owned `SourceRef.WorkflowState` with the mutation; only a changed active state or newly linked active work can reopen that decision. The state reducer never writes source files. Without a primary, contributing Jira, GitHub, and Datadog work items retain their combined lifecycle behavior. Workspace and resource refs never own completion.

`done` is projected into task-record cache state and is terminal for attention display. If a tracked GitHub PR or Jira issue disappears from active collection, the relevant integration checks the remote state once and emits a done transition. The state store applies that transition to the existing task record. Already-done items are not remotely revalidated on subsequent refreshes. If the same source ref becomes active again later, Radar reopens the same task record instead of creating a duplicate. Done-task projections preserve historical remote refs, but omit inactive local worktree, tmux, and SBX refs after those resources are removed. While a record remains done, neither cleanup state nor display filtering may move it to `immediate`, `attention`, `in_progress`, or `low_priority`.

Automatic reopening needs one confirmed active contributor and successful note collection (and a new active contributor or changed workflow state after explicit Done); failure of another contributing source does not prevent it. Automatic authored completion requires at least one contributor and complete collections for the primary source and every contributing source. `Store.CollectionTasks` supplies retained inactive work-item refs as well as visible refs, so a missing unresolved item remains a blocker and remote reconcilers can retry it. Previously confirmed terminal refs remain valid when remote collection no longer emits them. Missing non-terminal refs are not completion evidence. Informational refs and mere workspace/resource existence cannot trigger or block completion; reported authoritative activity can veto it.

The note provider commits lifecycle decisions to SQLite before returning an observation. A version token combines note content and database revision to reject stale reconciliation. Completion safeguards store a completed-contributor hash, or pending after manual reopening, in durable task records. An optional per-contributor manual-Done state map independently remembers confirmed terminal transitions without reopening unchanged active work. Missing/incomplete facts cannot overwrite it. Explicit reopening and activity-driven handoff clear the map. Existing records without a map retain automatic lifecycle semantics until manual Done captures one; these additive JSON fields require no database reset or migration. Both safeguards survive reset/restart without rewriting note content. See [the explicit migration](docs/sqlite-state-migration.md).

Completion and local cleanup are separate. A task becomes `done` when its authoritative work is complete and no agent activity/review hold prevents completion; mere remaining local worktrees, tmux sessions, or SBX sandboxes do not keep it active. The daemon checks GC hourly. Registered workspaces retire runtimes after 24 hours done: tmux is removed and SBX is stopped, while the sandbox, its local state, all files, branches, worktrees and registration remain until day seven, even when clean. Dirty members, potentially unpublished branches, unavailable publication verification and unknown anchor files do not block this runtime-only stage. Both stages retain activity, result-review, unverifiable-activity and durable-agent ownership/lease protections. Attached tmux sessions alone do not block cleanup; removing them terminates their running shells or commands.

`internal/workspacegc.ExpiryAt` is the shared read-only deadline projection. It returns a deadline only for a done task with a valid `DoneAt` and a workspace-owning ref (`ProvidesWorkspace`) with a nonempty registered `WorkspaceID` and path. `ExpiryRetention` is seven days (168 hours). At or after that completion-based deadline, GC may discard local changes, unpublished commits in deletable Radar-owned branches, and unknown anchor content without an archive. Reopening cancels eligibility, including activity-driven reopening. Filesystem timestamps alone do not postpone it. Standalone observed worktrees have no destructive expiry. Invalid registrations, unsafe paths, provider inspection/target-identification failures, and protected resources remain hard blockers or preservation boundaries. An eligible expired workspace is attempted at the next GC run, not guaranteed to disappear at an exact instant.

Manual cleanup and garbage collection both preview and execute targets through `internal/cleanup.Service`. The selected task's explicit cleanup executes a confirmed preview in `CleanupConfirmed` mode, returns native results with its retained projection marked pending, and requests background local reconciliation on success or failure. It does not wait for that collection to acknowledge the result. GC filters each preview to one standalone workspace path or one registered workspace group and authorises local-data loss only for expired registered candidates, not through broad manual force. `radar gc` and the TUI's `X` may bypass the initial wait only for standalone conservative cleanup, never either registered-workspace deadline or structural safety checks. Providers remove only their own resources, in deterministic tmux, SBX, Git, then Workspace order. Successful cleanup removes managed members, eligible Radar-owned local branches, and the shared runtime resources once; primary repositories, protected/shared branches, remote resources, canonical notes, and external mount targets remain preserved.

This policy needs no schema or configuration change. Existing already-done registered workspaces use their existing `DoneAt`; there is no startup/update-time grace. Before installing the expiry-capable binary, disclose and inspect already-expired workspaces so needed local data can be preserved or tasks reopened. See [workspace expiry and rollout](docs/workspace-cleanup.md#workspace-expiry).

Removing a tmux session only marks that source ref inactive, while removing a local worktree marks the local workspace record done when no GitHub or Jira source remains attached.

## Agent-result handoff

Activity is a completion veto, not another lifecycle-owning work item. State keeps
busy/waiting tasks active. `ReconcileAuthoredActivity` runs on local and full
refreshes to reopen completed notes when work resumes; full lifecycle
reconciliation also holds otherwise-eligible completion while agents work.
`TaskLifecycleRequest` separates confirmed remote work from local activity and
pending handoff retries. The authoring provider persists an agent review hold in SQLite
with open lifecycle and an empty completion time, atomically merging known source
bindings so completed evidence can be resolved after cache loss. Only explicit Done clears it.
It is independent of, and stronger than, the explicit-reopen contributor baseline.

`SourceRef.AgentReview` preserves the authored hold in source snapshots.
`ProjectAttention` contributes in-progress while busy/waiting and Attention with
“Agent finished — review result” when idle, without rewriting remote terminal
facts or bypassing mute/urgency policy. Held tasks retain historical completed
work-item refs for display, not historical runtime activity. Ordinary agent turns
without a completion collision do not create a hold.

Failed writes return `AgentReviewPersistenceError`, not a successful observation.
`TaskRecord.AgentReviewPending` retains the retry intent across restart/reset and
projects unfinished until the durable author confirms persistence. SQLite is the
authority; notes contain no operational fields. See the migration qualification guide.

The `ActivityReader` capability performs bounded provider-owned live checks at
automatic completion, explicit Done and automatic GC execution. Core does not
parse tmux IDs/options. Fresh activity read failures block completion/GC, never
count as idle. Mutations also refresh activity observations, and a stale
in-flight refresh rereads author and activity sources so pre-Done busy snapshots
cannot reopen the task. Runtime reads are not an atomic lease on future starts;
Pi's existing reporting limitations still apply. Explicit confirmed cleanup is
unchanged and remains separate from GC.

## Muted preference and durable source bindings

Muted is an authored boolean preference orthogonal to lifecycle and raw attention. `SourceRef.Muted` on an authoritative authored note projects to `Task.Muted`; `Task.DisplayGroup()` chooses actual done first, then `muted`, then raw attention. Summaries count muted unfinished work separately, and attention notification paths suppress it. GitHub PR `mute` rules remain distinct: they remove only matching PR contributions, never the authored note or other independent sources. A task supported only by muted PRs is hidden, including from Done. External changes never clear the per-task preference. Completion retains it, unmute does not reopen work, and GC continues to use actual completed records rather than display grouping.

`TaskMuteProvider` adopts a source-only task by atomically creating a fully bound canonical note, or updates the existing note under the shared note lock. It creates no workspace/runtime. SQLite owns the durable preference and source bindings, enforcing unique ownership transactionally. Notes are ordinary content-only Markdown. Preferences/binding edits do not archive or restore files. `TaskBindingProvider` adds newly associated authoritative work to an already-adopted note; informational refs never become authoritative through this path.

Bindings carry provider-owned source/kind/identity and optional concrete resource lifetime keys, not remote status snapshots or numeric Radar IDs. Generic exact binding keys join freshly observed refs to their note after reset. Git and SBX supply lifetime keys so unrelated replacements at a reused path/name cannot inherit the muted preference; tmux already has a concrete lifetime source identity. Replacing a bound runtime lifetime detaches cached old ownership before ordinary relationships are evaluated again, allowing registered resources to rejoin their genuine workspace. An unreadable lifetime reports `BindingError`, preserving collection/cleanup capabilities while refusing unsafe preference authoring.

`BoundSourceResolver` handles work that left active discovery. Jira and GitHub can fetch explicit bound identities; Datadog retains its complete-filtered-search recovery semantics. A binding alone never provides source-state evidence. Missing bound contributors prevent automatic completion. Confirmed terminal facts are reused from cache; hidden adopted Done records remain resolver inputs via transient `Task.TrackingOnly`, but do not re-enter ordinary discovery/title scanning or the served projection. An unavailable authoring source preserves cached preferences without granting lifecycle completeness.

Mutations recollect only the authoring source and use the publication/revision fence. Concurrent refreshes reread authoring authority; newly linked bindings persist while stale lifecycle evidence is deferred. The runtime has one SQLite authority and no legacy field readers. Existing frontmatter/JSON is handled by the [explicit offline importer](docs/sqlite-state-migration.md).

## Local state

The daemon stores durable task records and source-ref records on disk:

```text
$XDG_STATE_HOME/radar/state.db
```

Projected tasks are rebuilt from this state. Done tasks remain in durable history but are included in the user-facing projection only for three days. Full refreshes reconcile all source refs; local refreshes reconcile refs from sources that declare themselves local and leave remote GitHub/Jira refs untouched. The file also stores source statuses so the TUI can show cached status immediately. User acknowledgement state lives on task records, not inside source-ref metadata.

`taskservice.Service` separates slow collection from short cache publication. The daemon's collection mutex still serializes background refreshes, reset, and garbage collection; authored mutations do not acquire it. A separate publication mutex serializes note mutations, source-scoped cache updates, and full-refresh automatic completion. An in-memory authoring revision fences collections started before a mutation: before publishing such a result, the service replaces its authoring and runtime-activity observations, status, and completeness evidence with fresh collections. Remote sources' results are retained, not retried. This also protects task creation, reopening, priority changes, and provider errors after partial writes. The socket mutation methods are `task-mute` and `task-unmute`, with typed `Muted` preference and binding fields. Source snapshot fields retain their wire names; SQLite schema versioning is independent of the projection format. No runtime aliases or old-field readers are provided.

`task-priority` accepts `low | normal | urgent` using the same serialized
author-only mutation/publication path. The author receives the whole current task
for source-only adoption and occurrence capture, not just an authored ref.
`taskdb.Task.LowPriorityBaseline` and `AgentReviewGeneration` are additive fields
in existing `authored_tasks.data` JSON; SQLite schema remains version 1, with no
new table, importer, compatibility reader or note metadata. Normal/Urgent clears
obsolete Low baseline data. Mute and priority share one bound-note transaction.

Providers expose native action occurrences in `SourceRef.ActionableSignals`.
`protocol.ProjectAttention` applies Low after effective acknowledgement and source
policy, retaining `Task.Priority` while new current occurrences break through.
Snapshot clones deep-copy occurrence lists and baseline maps. Prompt IDs are
allocated per real Pi UI lifetime, aggregated process-wide, serialized with
activity publication and read only from live tmux panes. Busy/idle does not create
an occurrence or change ordinary task categories. The collector retains the last
known outstanding Low action during incomplete collection, without inventing
freshness/completeness or changing lifecycle/resource checks. Notifications consume
the same effective projection and skip user mutations.

SQLite transactions serialize related state writes with full synchronous durability. `authored_tasks` and `bindings` own task decisions, stable UUIDs, note associations and safe provider identities. `task_records` retains numeric identity, acknowledgements and pending review intent; `observed_refs` stores collected observations. `documents` holds metadata/cutover bookkeeping, and `file_moves` journals no-overwrite archive/restore/trash moves for startup recovery under the note lock. Reset clears observations/derived snapshots and retains durable decisions. Unknown schemas/projection versions and corrupt data fail closed; none are silently discarded. Notes have no Radar frontmatter, including no in-note ID. Database backup uses SQLite snapshots; notes and application records require coordinated backup. The embedded driver preserves CGO-free platform builds.

## Config

Config is user-owned YAML, not daemon state:

```text
$XDG_CONFIG_HOME/radar/config.yaml
```

The foreground setup wizard creates a commented file after review. The daemon never bypasses onboarding; the TUI exposes configuration with `f`.

The config controls the required task-notes directory (optionally an Obsidian vault), repository discovery roots, the workspace root, SBX settings, GitHub filters, and Datadog monitor collection. SBX enablement, kit selection, and global additional mounts live together under `sbx`; repository-local `.radar.yaml` files use the same shape. GitHub discovery lives under `github.track`; presentation policy lives under `github.pull_request_rules` and `github.activity_rules`. CLI, TUI and notifications share the effective projection without changing raw source facts. `datadog.monitor_query` scopes Datadog collection, `datadog.monitor_statuses` selects the unhealthy states to ingest, and Jira and Datadog secrets are read from the separate owner-only `secrets.yaml`, with environment overrides. Connection metadata remains in `config.yaml`. Raw collected state stays unmodified on disk.

`$XDG_CONFIG_HOME/radar/AGENTS.md`, falling back to `~/.config/radar/AGENTS.md`, is the user-owned instruction file for Radar-managed Pi sessions. Installers copy the committed default only when the file does not exist and never update an existing file.

GitHub PR policy is source-local: `keep` leaves a contribution unchanged, `mute` removes only that PR’s display contribution, and `deprioritize` caps only that PR at low priority. All source refs remain available for linking, inspection, completion and cleanup. A task with other independent sources remains visible; one supported only by muted PRs is hidden even in Done. Explicit authored task muting remains a separate preference.

`protocol.ProjectAttention` applies acknowledgement fallback independently per ref and combines effective contributions. State projection uses it without GitHub policy; the provider reprojects the preserved refs with its policy when serving tasks. Both passes use raw per-ref facts, so an acknowledged or muted PR cannot cap a Jira/Obsidian signal. `SourceRef.Presentation.Hidden` marks collected participation without relevant activity; it retains lifecycle and linking identity without surfacing independently. `CollectionTasks` includes hidden active work for subsequent collection and reconciliation. Raw `SourceRef.Signal` never carries configured mute/deprioritize results. `Task.AttentionSourceRefID` identifies the effective notification destination.

Activity rules match a repository and comment/review actor after normal involvement-based relevance. They cannot force unrelated activity to attention, cancel a direct review request, or bypass PR policy. Author and actor matching are separate and expose equivalent bot aliases only for confirmed bots. Rule lists use first-match precedence. Task mutations do not run the external-transition notification path, preventing self-notification.

## Foreground onboarding

`internal/onboarding` coordinates the foreground setup workflow, inline prompts,
combined review, and save. Integrations implement the optional `SetupProvider`
capability: SBX and tmux prepare the environment, Git/Workspace/Obsidian configure
their directories, and GitHub/Jira/Datadog configure their connections. The
registry assembles these steps in phase and provider-defined order; the coordinator
does not import concrete providers or execute their commands.

`internal/setup` contains the shared interaction, subprocess, and deferred-plan
contract. Providers own their questions, authentication/API checks, file previews,
conflict checks, writes, and post-save actions. All plans are checked under the
setup lock before any is applied. Explicitly accepted installs, logins and SBX
probes remain foreground actions; completed effects are disclosed in review.
`internal/hostsetup` validates baseline tools and handles host Pi packages.
`internal/config` owns settings/secrets storage; previews contain only Config,
never the Secrets map. Saving config is the completion marker, with directory locking to prevent
concurrent setup bundles and exclusive publication for first-time setup.
`radar setup` also edits existing configs: a snapshot detects concurrent changes,
and a typed delta is applied to the original YAML document to preserve unedited settings, comments, and key order.
Secrets are retained on blank input and only explicit replacements are written.
Neither the daemon nor informational commands generate configuration. Automatic
setup is limited to missing configs; malformed files are not silently reset.

Tmux owns session attachment and its configuration plan. The multiplexer capability
exposes `AttachCommand`; the TUI hands terminal ownership to it through Bubble Tea's
ExecProcess only when opening a workspace. Bare `radar` always opens the dashboard
directly. Outside tmux, detaching returns to the dashboard; inside tmux, opening
switches the current client and closes the dashboard. Setup proposes a starter profile only for newly installed tmux,
or the minimal prefix + r binding for existing tmux, and preserves user config.

## GitHub integration

GitHub access currently uses the `gh` CLI. The main GraphQL request returns the viewer login together with review-requested, authored, and participated PRs. Explicit tracked-PR collection runs concurrently with that main request. Repository patterns expand through paginated owner repository connections (cached for 24 hours), then paginated open-PR connections return author identity and branch facts together. Concrete repositories avoid the search-result ceiling and unrelated repositories cannot crowd out matching PRs. Overlapping scopes share requests. Failed pages or exhausted budgets retain complete previous observations, report incomplete collection and prevent unsupported lifecycle conclusions. When creating a PR-only workspace without an existing local branch, Radar compares the pull ref with the recorded origin branch and creates a local branch from `refs/pull/<number>/head` when the origin branch is missing or points elsewhere, as with fork PRs. Radar tracks GitHub core/search rate limits through `gh api rate_limit`. When a budget is low, Radar pauses GitHub collection until GitHub's reset time instead of repeatedly retrying.

Current GitHub collectors:

- review requests assigned directly to the user -> `attention`
- open PRs authored by the user -> `in_progress`

## Jira integration

Jira access uses Jira Cloud REST APIs with two collection inputs. Assigned non-done issues are searched only for `jira.authoritative_issue_types`, which defaults to Story, Task, Bug, and Sub-task. An explicit empty list skips assigned search. Radar also scans projected titles and active non-Jira source-ref titles for ticket keys and fetches up to 50 distinct issues through one batched Jira search, preserving deterministic title order regardless of assignee or issue type. The assigned and title-reference searches run concurrently and their results are deduplicated afterward.

An assigned issue or a title discovery whose issue type matches the configured set is authoritative. Other title discoveries use per-task `jira:mention:<radar-task-id>:<key>` identities and are informational. They retain Jira URL/status/type/priority metadata but have no signal, canonical key, or linking keys. Batch failures and requested keys missing from a batch preserve previously known refs and report partial source status; complete refreshes remove derived refs whose keys disappeared. Explicit attachments remain durable. When a title contains multiple authoritative keys, the first supplies the Jira title and all must complete before the task completes.

## Datadog integration

Datadog access uses Pup 2.0.0+ as the sole authenticated transport. A named OAuth session (`datadog.org`, default `radar`) and configured site are selected for every request; Pup owns storage and refresh. Radar verifies OAuth status and the monitor-read scope, then calls `pup api` with raw JSON output. Inherited static bearer credentials are removed, the explicit named session replaces config-file bearer credentials, and invalid API-key fallback headers fail before network dispatch. Radar never extracts tokens or reads Pup storage. Legacy Radar keys are intentionally rejected with manual remediation. The user-owned `datadog.monitor_query` scopes collection, and `datadog.monitor_statuses` selects Alert, Warn and/or No Data (all three by default). Each two-minute full refresh performs one monitor search; missing totals, malformed data and over-limit results retain previous observations. The collector does not fetch logs, traces, metrics, events or historical transitions. The separate Datadog investigator uses the host MCP client for configured read-only telemetry. Provider authentication is outside SBX; workspace files/builds remain sandboxed. See [agent MCP](docs/agent-mcp.md). Live OAuth/platform qualification remains a release gate documented in the [cutover guide](docs/cli-oauth-migration.md).

Each monitor is a standalone source ref keyed by monitor ID. A configured `Alert` emits `immediate`; configured `Warn` and `No Data` states emit `attention`. A previously active monitor missing from a complete search is reconciled to `done`. Failed or truncated searches preserve the previous observations and do not resolve monitors. The source is disabled unless both credentials and a non-empty query are present.

The source ref URL points directly to the Datadog monitor. Existing actionable-transition notification handling therefore sends one macOS notification when the monitor first appears and opens that monitor when the notification is clicked.

## Git worktrees

Git worktree integration collects configured local repositories and attaches worktrees to matching tasks by configured linking mark. Worktrees that do not attach to another task become standalone `in_progress` tasks.

## tmux integration

Tmux integration collects sessions from the local tmux server. A source ref combines the server PID, session creation time, and server-local session ID so a restarted tmux server cannot reuse a historical Radar identity. Radar attaches sessions to matching tasks when their name contains a configured linking mark or when the session working directory matches a Git worktree path. Sessions that do not attach to another task become standalone `in_progress` tasks.

Open the TUI in a tmux popup with `tmux display-popup -E "radar"`. Selecting a tmux-backed task switches the current client by stable session ID.

## Docker sbx sandboxes

Docker sbx integration collects sandboxes with `sbx ls --json`. Radar attaches sandboxes to matching tasks when their name or primary workspace contains a configured linking mark, or when the primary workspace matches a Git worktree path. Sandboxes that do not attach to another task become standalone `in_progress` tasks. The sbx source owns its open action: pressing `o` then `s` opens `sbx run --name <sandbox>` in a new tmux window, creating the matching tmux session first when needed. New sandboxes mount the workspace, the linked worktree's external common Git directory, and every directory configured in `sbx.additional_mounts`. Radar expands home-relative paths and creates missing additional mount directories before invoking SBX. Optional `sbx.env_file` selects one host environment file, with repository overrides and an explicit empty-value opt-out. Radar records its resolved absolute path during workspace creation, validates the file only before provisioning/recreation, and passes it through as `sbx create --env-file`; it does not interpret or persist the contents. Existing workspaces retain their recorded selection, including no selection, and configuration/content changes do not automatically recreate a runtime. Image startup behavior remains owned by the image/kit, not Radar. Optional `sbx.ready_command` records a selected argv array and executes it inside the sandbox with a 60-second bound before setup or starting/reusing a workspace session. An absent/empty command adds no waiting. Failures retain the runtime for inspection/retry and suppress raw diagnostics. The development kit invokes its generic startup-directory runner via native SBX startup hooks; the readiness command bridges their asynchronous lifecycle without teaching Radar about scripts, Git or identities. Repository setup commands run through `sbx exec` after sandbox creation; without an effective sandbox configuration they run directly on the host.

## Integration development

New integrations are source-compiled packages under `internal/integration/<name>` and registered once in `internal/app.DefaultIntegrations`. Core packages consume registry capabilities and may not import concrete providers or invoke provider commands. Boundary tests enforce both rules. See [docs/integrations.md](docs/integrations.md) for the capability checklist, SourceRef contract, and Zellij/GitLab examples.

## Workspaces

A managed Radar workspace is a stable anchor directory with zero or more nested Git worktree members, one tmux session, one Pi session, a required canonical Obsidian note link, and at most one SBX sandbox. The anchor, not a Git member, owns workspace identity and remains Pi, tmux, configured editors, and SBX's working directory for the workspace lifetime.

`<workspace_root>/.radar-workspaces.json` is the single authoritative durable registry. Each record stores the anchor path, task linking key, canonical note path, persisted runtime settings, sandbox intent, and member records. IDs derive from anchor paths. Members must be direct children and repository-and-branch identities remain globally unique. The version 2 registry accepts empty member sets and rejects version 1 primary-worktree data without aliases or implicit migration.

The local `workspace` source emits one no-signal workspace ref per registered anchor. It links through the clean anchor path, `workspace-group:<id>`, and the persisted task key. Registered Git members emit the group and task keys but do not provide a competing logical workspace. Unmanaged external Git worktrees continue to provide their own paths.

Obsidian activation prefills a note-only workspace draft. After confirmation, Radar creates a note-only anchor with `notes.md` as an absolute symlink to the canonical note in its private task directory. Git-first creation uses the same resource planner and apply engine as note-only creation and later edits. It supports several initial members or none. Reconciliation can add or remove any member, including the first or last. Dirty checks, branch publication warnings, protected branches, and complete desired-state replacement semantics remain unchanged.

The optional `note_linking_key` adds an authored note to a workspace without replacing its original `task_linking_key` or Pi session identity. A note can be attached but never detached or replaced through normal controls. The creation planner automatically prepares a stable note identity when no existing note is provided. Creation previews return it for reuse during confirmation and apply; the canonical note is written only during apply, and its association is persisted before worktree or runtime provisioning. The editor has no manual note control. Missing vaults fail creation rather than falling back to detached local files. Opening a workspace does not change task lifecycle, and missing notes fail closed. Existing note-less records need explicit one-time local association; no migration logic is built into Radar.

SBX uses the anchor as its primary workspace. Radar adds the private note directory, distinct external Git common directories, configured mounts, and requested mounts. Nested worktrees need no separate mount because the anchor already contains them. Effective mount changes recreate SBX and may interrupt processes, while failed recreation never rolls back completed filesystem or Git changes.

Radar distributes `extensions/pi-radar/index.ts` as the `@christianmoesl/pi-radar` Pi package, installed with `pi install npm:@christianmoesl/pi-radar`. The npm package ships TypeScript without compilation or bundled Pi dependencies, and requires a separately installed Radar CLI. The CLI and extension share release versions; after binary release validation and publication, GitHub's tag workflow stages the extension using npm trusted publishing. A maintainer reviews and approves the staged package with 2FA before the npm version becomes public. Binary releases do not wait for npm approval. pnpm manages development dependencies and checks, while npm CLI handles OIDC staging.

The integration is never embedded or injected by the launcher. A separate embedded notice-only helper is materialized atomically in a content-addressed user-cache file and passed with `--extension`. After extension startup it checks the actual Pi runtime and known package declarations, respecting disabled extensions. It shows optional installation advice once per Pi agent directory in interactive mode, with a dismissal command. It has no model tools, subprocesses, automatic installs, or settings edits; detection/storage failures skip the advice. Manual Pi launches do not load this helper. Its cache and notice-seen marker are new, disposable data, not a workspace registry change.

On `session_start`, the package checks `radar workspace-context --registration-only --workspace <cwd> --json` with a bounded timeout. Only a positive registration result installs workspace hooks, tools and commands. This registry-only check avoids Git/SBX discovery, so missing runtime resources cannot hide repair tools. Pi recreates extension instances on reload and session replacement; shutdown restores the host temporary directory. Outside registered anchors and member directories the package remains inactive. The active extension provides workspace inspection, repository-ref inspection, and confirmed reconciliation tools. Before every agent turn it loads Radar's user instruction file and scopes those instructions to workspace and resource management across all members. It also contributes member skills, injects path-labelled repository instructions with repository-only scope, silently selects the first member's copy of each skill name repeated across worktrees of the same repository (workspace-context order, sorted by worktree path), reports and excludes remaining duplicate names within the selected worktree or across repositories, and reloads resources after membership changes without replacing conversation history. Member settings and extensions are not loaded.

Feedback workspaces reuse the same registry, planner, note, sandbox and Pi session
lifecycle. Optional `feedback`/`feedback_origin` fields retain their purpose and
diagnostic target without a second workspace engine. The dashboard enables **F**
only from fresh live Pi loaded-version reports advertising reachable `linear`
issue creation tools in the current profile; creation and the new/resumed session
revalidate availability. Host diagnostics are fixed read-only projections, with
separate consent for bounded private logs. Linear writes stay in Pi's existing
MCP pipeline, including nested-call confirmation; no provider credentials or raw
state are mounted into SBX. See [Improve Radar](docs/workspaces.md#improve-radar).

Workspace resolution is registry-first. The anchor, `notes.md`, member roots, and nested member paths resolve to the same workspace and compare-and-swap revision. The context result exposes only that workspace, including note metadata without note contents, rather than every registry record.

Cleanup runs tmux, SBX, Git, then Workspace providers. Conservative anchor cleanup removes configured disposable root entries, `notes.md`, and the empty anchor only when no unknown content remains. The global `workspace.cleanup.disposable_entries` allowlist defaults to empty and accepts exact direct-child names; collection and cleanup use the same policy. Previewed entries are carried as provider-owned operation data and revalidated before deletion. Explicit manual cleanup lists unknown anchor entries under REMOVE with a permanent-loss warning and permits their deletion only after confirmation; conservative GC continues to block. Expired registered-workspace GC separately authorises deletion of unknown anchor content. Both discarding modes validate registration, location, membership, and canonical-note boundaries and pin the previewed root-entry names; newly appearing entries require another preview. Rooted filesystem handles confine recursive deletion; symlinks are unlinked without following their targets, external mounts remain untouched, and managed members remain Git-owned. Cleanup never deletes the canonical Obsidian note, including one found inside a proposed recursive deletion boundary.

Registered Git member cleanup binds the complete owner and configured root/anchor/member/repository filesystem identities under the note lock before actual read-only Git identity validation. It also pins the linked administrative directory, HEAD, common-directory pointer/backlink and lock absence. Native identity reads run outside that callback with fresh short binding checks around every command, preserving the existing five-second native read budgets. The final callback rechecks the complete proof before any fallback or effects; after discard/publication checks, native removal and independent absence observations use the same guarded pattern. Actual-owner/member and protected-reference admission remains held, and the existing Git common-directory/branch lease protects native planning, removal and expected-OID deletion. Safe removal binds that native expected OID to the verified publication head rather than silently accepting a newer branch. Final member publication atomically compares the expected owner against the fresh registry and preserves unrelated updates. Failed observations or post-effect drift leave an honest partial error and retain the member record; a successful subprocess exit alone never authorizes dropping it. Safe registered branch planning and publication-head capture also run outside the callback with fresh complete member checks around every native command. A conservative keep-branch planning result remains binding even if sharing later ends; native removal still freshly plans under its branch lease. Explicit safe/confirmed cleanup of a still-unregistered linked checkout under a managed anchor first waits for the creator’s note transaction, then captures the complete owner and linked filesystem/Git-administration binding. Actual linked-checkout identity, status and removal run outside the callback with fresh checks around each command; a newly published member or other drift refuses further effects. This path keeps all branches, never publishes member metadata, and independently requires checkout and pinned administration absence before success. Detached and bare-backed linked checkouts remain supported; expiry and stale registered previews cannot use this fallback. Obsidian reference-check/relocation retains its atomic note transaction. This coordinates cooperating Radar writers, not arbitrary external Git/filesystem changes; arbitrary pauses inside the remaining atomic note transaction may still delay recovery.

After successful anchor and registry removal, the existing note lifecycle still relocates a completed note to `Tasks/Archived/<filename>.md` only if no workspace references its identity or path. Path-only associations are compared by physical canonical identity as well as exact path: a vault alias or a workspace's `notes.md` symlink must not lose its target during archive, restore or recoverable trash deletion. Resolution runs inside the existing note transaction, including fresh deletion-preview validation; an unresolved registered path refuses relocation rather than treating an unknown alias as unrelated. Ordinary missing unrelated paths can still resolve through their nearest existing parent. Shared reference admission is not a substitute for this atomic reference-check-to-move boundary. Completion may already have persisted Done when archiving fails, but a refused restore must not persist Open. This canonical-note relocation is unchanged by expiry and is not a workspace recovery archive: discarded local files and commits cannot be restored from it. Completion without a workspace uses the same check; reopening restores a private directory before activation. Obsidian collection reads both layouts without moving files. A separate workspace-root note lock coordinates mutations and relocation with creation, attachment, and anchor removal. Atomic no-replace renames avoid destination overwrites; notes with accompanying files or detected relative links remain in place with an error. Shared archive notes cannot seed, attach to, or become implicit mounts of a workspace. Garbage collection applies the same retention, expiry, and structural bundle checks to note-only and multi-member workspaces.

Whole-bundle overlap qualification in `internal/integration/workspace/bundle_overlap_test.go` runs the actual tmux, SBX, native Git and workspace providers together through `cleanup.Service`, including final unregister and completed-note archival. Paused native runtime/removal/observation commands allow unrelated registered activation; same-target, reusable-name and physically aliased protected-reference conflicts still refuse activation. Live `OpenRegisteredWorkspace` skips recovery, whereas `Create(existing)` can repair a missing sandbox even with a live session. Failed native calls retain the successful prefix, and failed post-removal observations retain registration. These offline transport fixtures do not qualify native macOS/WSL/KVM execution or arbitrary pauses inside the remaining atomic note transaction.

## Terminal UI

Cleanup and existing-target activation occupy independent local request slots. Dashboard Enter admits registered workspaces, standalone worktrees (including the existing chooser), and direct live sessions during cleanup checks/execution; the backend's canonical resource leases decide conflicts rather than numeric task IDs. Other mutation/draft routes and an occupied primary slot remain serialized, and the same admission predicate drives key hints. Modal Enter cannot fall through or accept cleanup confirmation. A late preview retains its initiating task and explicit confirmation after activation. Registered live navigation and missing-session recovery are tested separately through the actual frontend manager path and native tmux boundary while `cleanup.Service` is paused. Native transport is offline; files, registry, notes and leases are real. Reversed result delivery preserves each request/error; recovery still retains its reviewed note transaction through its native switch, so tests do not require cleanup metadata checks to bypass that boundary. Session handoff has a distinct result phase under the original request ID, rejecting duplicate earlier results; foreground attach/detach/errors keep the slot until the executor callback releases admission. Tab and Agents overview/detail inspection remain available with either request slot occupied. Associated and presented existing-workspace opens use the same canonical backend admission; read-only workspace inspection, conversations, schedules, logs and status refresh remain available, while agent start/stop/restart/interactions and workspace resource editing stay serialized. Agent views retain target-labeled local progress/errors independently of status polling and selection, including initially uncached presented workspaces. This feedback is explicitly a local request, not daemon execution; revision-watched daemon results and resource freshness retain their separate authority.

Muted and Done share a visible-entry model with selectable headers, independent in-memory expansion state, and collapsed defaults. Enter toggles a selected header; task actions resolve only task entries. Rendering, navigation, scrolling, and refresh selection use the same entries so hidden children cannot retain an invisible cursor. Active headers stay non-selectable, and completion/mute never opens a destination section automatically.

The Bubble Tea TUI is the default interface. It reads cached daemon state, groups tasks by attention, shows source details, switches tmux sessions, opens task URLs, edits config, refreshes state, and provides a workspace draft editor for creation and modification. Inspect renders the shared `workspacegc.ExpiryAt` deadline read-only, with local date/time and timezone, past **Eligible since** wording, and an explicit permanent-loss warning. It explains that clean GC can run earlier and structural safety may still block expiry; rendering does not preview cleanup or fetch remotes. `D` previews authored-task deletion in a modal with explicit `y` confirmation, separate from `d` completion and `x` workspace cleanup. Responses older than the displayed daemon revision are ignored so delayed watchers cannot undo a mutation's projection. `c` starts a new draft; `w` edits the selected task's workspace. Repository pickers only stage changes. One preview and confirmation applies the draft through workspace reconciliation.

## Logging

Daemon logging goes through `internal/logging` and writes to the user state directory by default. Routine refresh details stay at debug level so normal logs remain readable. Debug logs include status, collection, and sequential reconciliation durations per source for refresh-performance diagnosis.


### Native Linux SBX and explicit attachment

Managed provisioning requires stable SBX 0.54.0 or newer, with no upper version
bound, and validates top-level sandbox/port arrays (no legacy JSON aliases).
Linux uses KVM; native WSL additionally requires the tested virtiofs cache opt-out
on the CLI **and existing daemon**, checked without resets
or fallback. Windows `sbx.exe` remains discovery/shell/cleanup-only. Host/guest
absolute paths, canonical note symlinks and external Git common directories stay
unchanged.

The existing preview/apply engine accepts explicit nil-to-sandbox attachment;
null never detaches. `sandbox_attachment` reports eligibility independently of
existing sandbox/mount/port capabilities. Global kit defaults resolve attachment
without a primary-member heuristic. Resolved intent/mounts participate in plan
confirmation; intent is persisted before provisioning, with partial failure and
retry visible. The version-2 registry layout is unchanged.

Pi remains host-side. Sandbox launches require the verified pi-sbx 0.7.0 provider
and exact runtime name; running-session attachment uses a generic acknowledged
extension event. An absent provider or runtime cannot authorize ordinary host
execution. Resource-management tools remain on the host; deliberate `/sbx off`
and approved per-call host access remain explicit consent.

## Durable agents

The compiled agent integration supervises one Node/pi-durable host per registration through a private, bounded newline JSON-RPC socket (protocol 1). The definition supplies a native event task and owns all domain routing, conversation topology and business actions. A receipt and native task are committed atomically; the Go daemon has no second execution queue. Persisted presentation drives the CLI/TUI and optional human interaction.

Every registration is bound to a registered workspace. The workspace execution capability reuses the existing SBX client and configured local/SBX policy, without host fallback. Prepared workspace changes use the existing planner without launching interactive Pi. Registrations pin their workspace during cleanup, and active operations use OS leases. Agent SQLite, receipts and registry live outside both disposable workspaces and the rebuildable task cache. See [the host/authoring/recovery guide](docs/durable-agents.md).
