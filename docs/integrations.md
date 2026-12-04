# Integration architecture and capabilities

Radar integrations are source-compiled Go packages. Radar does not load plugins dynamically: there is no plugin discovery, manifest format, Go `plugin`, or subprocess plugin protocol. Register each integration once in `internal/app.DefaultIntegrations`; the registry discovers its capabilities through interfaces.

## Documentation layout

This document is the canonical reference for the shared integration boundary, capability interfaces, source-ref contract, and current capability matrix.

Use these locations for integration documentation:

- `docs/integrations.md`: shared contracts, capability catalog, and integration index.
- `docs/integrations/<name>.md`: the authoritative behavior of one implemented integration, including configuration, credentials, emitted refs, authority, lifecycle, actions, mutations, failure handling, limits, and operational validation.
- `docs/<feature>-plan.md`: proposed or historical implementation plans. Plans describe change; they do not replace the permanent integration document after implementation.

Each implemented integration document should answer:

1. What source or tool does the integration represent?
2. Which capability interfaces does it implement?
3. How is it configured and authenticated?
4. What does it collect, and how often?
5. Which stable IDs, entity IDs, canonical keys, and linking keys does it emit?
6. Which refs affect title, attention, lifecycle, and completion?
7. Which mutations, actions, workspace operations, or cleanup operations does it own?
8. How are partial collection, deletion, reconciliation, limits, and rate limits handled?
9. Which user workflows and commands depend on it?
10. How can its behavior be tested and operationally validated?

Implemented integrations:

- [Obsidian task authoring](integrations/obsidian.md)
- [GitHub](integrations/github.md)
- [Terraform](integrations/terraform.md)
- [Jira](integrations/jira.md)
- [Datadog](integrations/datadog.md)
- [Git](integrations/git.md)
- [tmux](integrations/tmux.md)
- [SBX](integrations/sbx.md)
- [Workspace reconciliation](workspace-reconciliation.md)

## Integration boundary

Every integration implements `Integration` by returning a descriptor with its stable name, display label, and ordering. It then implements the smallest capability set it needs:

- `Source`: collects source facts as observations.
- `StatusReporter`: reports whether collection can run.
- `LocalSource`: marks sources that can be refreshed frequently without remote API calls.
- `Reconciler`: resolves disappeared remote refs into observations, including `done` signals.
- `BoundSourceResolver`: resolves explicitly bound provider-owned identities not covered by normal active discovery, including on a cold cache start. GitHub, Jira, and Datadog implement it.
- `TaskMuteProvider`: persists a whole-task muted preference and adopts source-only work into a canonical note without provisioning workspace resources. Obsidian implements it.
- `TaskBindingProvider`: persists newly established authoritative associations on an explicitly adopted task without changing its lifecycle. Obsidian implements it.
- `ActionProvider`: exposes source-owned interactive actions for source refs; it is not an arbitrary agent action gateway.
- `ResourceOpenProvider`: advertises provider-owned canonical HTTPS browser targets for existing refs. GitHub implements it. The shared opening service resolves current-task targets; the trusted caller obtains one confirmation per batch.
- `RepositoryCloneProvider`: previews and provisions source checkouts with explicit initial-clone approval. Git implements it; it does not attach worktrees or run setup.
- `CleanupProvider`: previews and cleans up source-owned local resources through the shared cleanup service.
- `WorkspaceProvider`: owns local code workspace lifecycle. Git is the active provider.
- `WorkspaceManager`: owns managed-workspace discovery, sessions, inspection, and reconciliation. Workspace is the active provider.
- `WorkspaceSeedProvider`: translates a source ref into a provider-owned workspace creation seed. GitHub and Obsidian implement it.
- `MultiplexerProvider`: owns interactive sessions, current-client detection, task targeting, and session matching. tmux is the active provider.
- `RuntimeProvider`: resolves provider-owned runtime resource names. SBX is the active provider.
- `ActivityPublisher`: receives typed generic idle/busy/waiting states. tmux publishes those events as pane state.
- `TaskFilterProvider`: filters projected tasks using provider-owned configuration and semantics. GitHub implements it.
- `InteractiveAuthenticator`: performs provider-owned interactive startup authentication. SBX implements it.
- `OAuthReconnector`: discovers a configured connection through bounded, headless CLI metadata and native silent renewal, then verifies one connection-scoped foreground sign-in. Jira and Datadog implement it. The dashboard owns once-per-connection attempts, the Reconnect picker and terminal handoff; background collection never calls this capability. Future OAuth integrations implement the same contract without dashboard source-name switches. Connection IDs include every identity/site selector, not changing health details or credentials; unknown failures cannot set `SignInRequired`. Discovery must never run login, inspect credential stores, install tools or change configuration.
- `SetupProvider`: owns a foreground setup step and returns a reviewable, deferred file plan. SBX/tmux prepare the environment; Git/Workspace/Obsidian configure directories; GitHub/Jira/Datadog configure connections. The registry orders providers by phase and their `SetupStage` order, independently of collection order.
- `RateLimitReporter`: exposes provider diagnostics without concrete CLI imports. GitHub implements it.
- `DevelopmentLinkResolver`: validates structured PR relationships and returns provider-owned identities/linking keys. Terraform consumes GitHub's resolver without parsing GitHub source IDs.
- `CodeReviewProvider`: combines source and reconciliation capabilities for a code-review system. GitHub is the active provider.
- `WorkTracker`: combines source and reconciliation capabilities for a work tracker. Jira is the active provider.
- Runtime integrations may combine source, action, cleanup, and resource-name capabilities for an executable local environment.
- `TaskAuthoringProvider`: creates source-owned tasks, changes their open/done lifecycle and normal/urgent priority, and previews/executes recoverable deletion. Deletion previews carry source-owned revision and path information; the provider revalidates the complete confirmed plan before moving data. The registry requires exactly one provider; Obsidian is the active provider.

## Current capability matrix

| Integration | Source | Status | Local | Reconcile | Authoring | Actions | Cleanup | Workspace role | Other capabilities |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Obsidian | yes | yes | yes | no | yes | yes | no | seed | mute preferences, binding reconciliation |
| GitHub | yes | yes | no | yes | no | no | no | seed | filters, rate limits, bound lookup, development-link resolver, resource opening |
| Terraform | yes | yes | no | yes | no | yes | no | conditional seed | bound lookup |
| Jira | yes | yes | no | yes | no | no | no | no | work tracker, bound lookup, foreground OAuth reconnect |
| Datadog | yes | yes | no | yes | no | no | no | no | bound lookup, foreground OAuth reconnect |
| Workspace | yes | yes | yes | no | no | no | yes | manager | managed anchor |
| Git | yes | yes | yes | no | no | no | yes | code workspace | source repository cloning |
| tmux | yes | yes | yes | no | no | no | yes | no | multiplexer, activity publisher |
| SBX | yes | yes | yes | no | no | yes | yes | no | runtime naming, authentication |

The matrix describes compiled capabilities, not whether a source can run in the current environment. `StatusReporter` reports missing tools, credentials, configuration, or API availability at runtime. See [installation defaults](installation.md) for the shared auto/explicit-enable/explicit-disable contract. A source with `CanRun: false` is skipped for both collection and reconciliation; provider-owned explicit actions and cleanup remain available.

## Approval-gated host resources

`radar_clone_repository` and `radar_open_resource` are narrow host-side operations, not generic host execution. Both use local preview/apply plans; plan IDs detect drift, not human consent. The trusted Pi adapter obtains required confirmation and supplies the accepted plan to the CLI. Neither operation inherits `workspace.auto_confirm`.

Opening providers receive existing current-task refs and return stable target IDs, labels, source-ref associations and canonical URLs—not commands, executable names or arbitrary action arguments. Core never interprets provider IDs or falls back to raw ref URLs. The host rederives the manifest before apply; unknown, changed, or another task's targets fail before launch. No new refs or persisted resource catalog are created.

See [Git cloning](integrations/git.md#host-source-cloning), [GitHub opening](integrations/github.md#provider-owned-browser-opening), and [Pi approval behavior](integrations/pi.md#approval-gated-host-tools). Existing TUI source actions remain unchanged.

## Foreground setup

`internal/onboarding` invokes registered setup capabilities only from interactive
setup. A setup provider owns its questions, settings validation, authentication,
CLI/API operations, and proposed files. It uses the shared `internal/setup` UI and
command contracts instead of owning a second terminal interface. Baseline tool
checks and host Pi package support live in `internal/hostsetup`.

Return safe file descriptions, directory paths, and an optional summary in a
`setup.Plan`. Never put credential values in a plan; request credentials through
the shared secret callback, which preserves environment precedence and blank-input
retention. Onboarding reviews all plans together, checks the config snapshot and
every plan's `CheckUnchanged` under the setup lock, applies the approved plans,
saves secrets/instructions, and publishes config last as the completion marker.
An `Apply` callback must recheck its files to reject edits by external processes.
`AfterSave` is reserved for actions such as reloading saved tmux settings.

Installs, logins, and disposable runtime probes can happen before final review
only after their foreground consent prompts. Record completed effects through
`SetupRequest.Completed` so cancellation cannot imply those effects were undone.
Collectors and daemon startup never invoke `SetupProvider`. Setup remains a
capability of the owning integration; onboarding itself is not an integration.

## Source facts

Integrations emit `integration.Observation` values. Radar core projects observations into tasks, links refs, filters tasks, owns task IDs, and persists state.

Every emitted `protocol.SourceRef` must have:

1. Stable source-owned `ID`.
2. Stable source-owned `EntityID`; different representations of one external entity share it.
3. `Source` equal to the integration name.
4. Non-empty source-owned `Kind`.
5. An explicit `Role`: normally `authoritative`, or intentionally `informational` for an inspect/open-only association.
6. An explicit lifecycle (`work_item`, `workspace`, or `resource`) for authoritative refs.
7. Explicit lifecycle authority: `primary`, `contributing`, or `none`.
8. `CanonicalKey` when an authoritative ref can become a standalone task.
9. `LinkingKeys` for authoritative joins such as `mark:<KEY>`, `workspace:<path>`, or `branch:<repo>:<branch>`.
10. `ProvidesWorkspace` when the represented entity owns a persistent local working directory. Such a ref must be authoritative, have a non-empty absolute `Path`, and include the cleaned `workspace:<path>` linking key.
11. `Activity` reports `busy` processing or `waiting` for interaction; its zero value is idle. Task/session reducers use `waiting > busy > idle`. Activity does not change attention or lifecycle and is suppressed on done tasks.
12. `InUse` to report local-resource occupancy. Occupancy alone is not a cleanup blocker; attached tmux sessions can be removed with eligible completed workspaces.
13. `Authored` when the task-authoring provider owns mutations for the ref.
14. `WorkspaceEntry`, `WorkspaceID`, and `WorkspaceAnchorPath` when a provider owns workspace entry, grouping, or a canonical source artifact.
15. Generic presentation hints when the source owns title precedence or workspace naming.
16. `URL` only when it is directly openable.
17. `Acknowledgement` only when the provider exposes a cursor-based activity acknowledgement contract.
18. `RetainInactive` only when a provider's terminal source facts must remain in done-task history; local/deletable refs leave it false.
19. `Muted` when an authoritative authoring ref owns the task's independent persisted preference. It does not change `Signal`, lifecycle, priority, or external state.
20. `Bindings` when an authoring ref carries durable `protocol.SourceBinding` tracking intent for its aggregate. These are structured identities, not source observations or cached remote status.
21. `BindingKey` when the provider's ordinary `ID` is a locator or display-derived value that can be reused. The opaque key must distinguish the represented resource's concrete lifetime.
22. `BindingError` when the provider cannot currently establish an unambiguous durable identity. Explicit mute must report the error rather than bind an unsafe locator. This does not remove the ref from collection, disable its actions, or change lifecycle authority.
23. `WorkflowState` on contributing work items is a stable provider-owned lifecycle value used to detect meaningful remote transitions after manual Done. It must not include titles, comments, CI checks, priority, attention or relative display text. Jira normalizes the workflow status name; GitHub uses open/draft/closed/merged; Terraform uses the native run status; Datadog uses monitor status and its state-change occurrence. Empty means unknown, never evidence of a transition. Explicit `TaskAuthoringProvider.SetLifecycle` receives the latest known aggregate refs to capture this baseline without remote I/O.

`ActivityReader` supplies a bounded fresh activity check before completion or automatic cleanup; errors must not be converted to idle. `TaskLifecycleProvider` receives confirmed work items, activity, and pending-review retry intent. Authored `SourceRef.AgentReview` holds completion until explicit Done. Informational refs cannot emit activity because their facts do not participate in task projection. Workspace capability is independent of lifecycle and lifecycle authority. A registered Radar anchor provides the logical workspace, including when it has no Git members. Registered Git members link through `workspace-group:<id>` and the persisted task key but do not compete with the anchor as the preferred workspace. Unmanaged Git worktrees continue to provide their own workspace paths. Obsidian notes own work-item lifecycle, while tmux sessions and SBX sandboxes consume anchor paths as resources. Workspace capability does not emit a signal or change attention by itself.

The collector stamps source label and display order from the integration descriptor. Informational refs must not emit signals, runtime activity, lifecycle authority, canonical keys, linking keys, or workspace capability. An observation may set `TargetTaskID` to associate such a ref with a stable existing Radar task without turning source metadata into task identity. Do not invent Radar task IDs in integrations or parse another source's IDs or metadata in core state. Keep source-specific behavior tested in the source package. Core packages consume only interfaces and generic protocol fields. `internal/integration/contracttest` rejects concrete provider imports and direct `gh`, `git`, `tmux`, or `sbx` command execution outside the integration boundary.

## Durable muted preferences and bound collection

Muted is a whole-task authoring preference, not a third authored lifecycle state or a source attention signal. `protocol.Task.Muted` carries it independently of `Task.Attention`; `Task.DisplayGroup()` returns actual done → `done`, otherwise muted → `muted`, otherwise the current attention category. An unfinished muted task remains in the Muted section, contributes only to the separate muted count, and does not produce actionable attention notifications. A done task with the preference contributes only to Done. GitHub PR `mute` rules are distinct: they suppress only the matched PR contribution and cannot hide the authored note or other independent work. Tasks supported only by muted PRs are hidden, including from Done. Deprioritization and urgency cannot move per-task muted work into active sections.

The explicit mutation entry points are `radar task mute <task-id>` and `radar task unmute <task-id>`, with the TUI's `m` key toggling the preference on a selected task. Mute reuses a canonical note or creates a normal note with bindings on demand for source-only work; it creates no workspace, worktree, branch, session, sandbox, mount, or port, and does not mutate remote source state. Unmute clears only the flag, leaving the note, associations, and actual lifecycle intact. The preference and bindings remain through completion, reopening, archival, renames, restarts, cache resets, and workspace cleanup. See [Obsidian's schema and mutation guarantees](integrations/obsidian.md#muted-preference-and-durable-source-bindings) and [attention policy and TUI sections](attention-algorithm.md#muted-preference-and-history-sections).

These capabilities keep provider-owned identity and persistence separate from generic collection/projection:

```go
type TaskMuteProvider interface {
    Source
    SetMuted(context.Context, protocol.Task, bool) (AuthoredTaskIdentity, error)
}

type TaskBindingProvider interface {
    Source
    ReconcileBindings(context.Context, protocol.SourceRef, protocol.Task) (*Observation, error)
}

type BoundSourceResolver interface {
    Source
    ResolveBindings(context.Context, BindingRequest) CollectResult
}
```

`protocol.SourceBinding` has required `Source`, `Kind`, and `ID`, optional `Key`, and optional `WorkItem`. The authored task stores it transactionally in SQLite; notes contain no operational frontmatter. `Key`, when present, identifies the concrete lifetime; otherwise the provider's exact `ID` is the identity. Generic state joins using source/kind/identity, without source-name switches, title matching, or cache-local task IDs. `WorkItem: true` marks authoritative contributing work required for automatic completion. Informational refs do not become binding-owned contributors, and supporting local resources remain non-contributing.

Providers own identity validation, lookup, and terminal-state interpretation. A path, branch, or session/sandbox display name alone is not a safe durable selector for the muted preference when another resource can reuse it. Emit a provider-owned lifetime-safe `BindingKey`, or emit `BindingError` if that identity cannot be proven. The latter keeps existing collection and capabilities available but makes explicit mute fail clearly; do not hide the resource or silently substitute a broad name/path match.

Full collection first performs the short local authoring read so persisted bindings are available even with an empty cache. The remaining providers still collect in parallel. After a provider's normal discovery, a registered `BoundSourceResolver` receives only bindings for its source, the prior projected tasks, its current `CollectResult`, linking-mark matcher, and logger in a typed `BindingRequest`. It returns actual observations and completeness/status diagnostics. A provider skipped by `StatusReporter` remains skipped; bindings do not bypass configuration, credentials, or source availability.

Bound lookup must recover work that left active search while Radar was stopped, for example `github:pr:acme/app:7` after merging. Ordinary refreshes may reuse previously confirmed terminal facts instead of repeatedly fetching every completed item. Local providers resolve current concrete resource lifetimes through their normal collection and exact binding identity; a new resource reusing an old name is not the bound resource. No provider may manufacture an active or done observation merely because a binding exists.

Missing unresolved bound work items and failed, unavailable, or incomplete provider lookup block unsupported automatic completion and remain visible as source diagnostics. Keep unresolved bindings; missing data is not completion evidence. `TaskBindingProvider` adds newly established authoritative associations to already adopted notes, including after unmute, and avoids writes when nothing changed. It does not create notes for all discovered tasks, prune bindings just because an item disappeared, or change completion authority. Existing authored completion-baseline rules still apply, and local-resource disappearance neither completes a note nor clears its preference.

Durable mute preferences, bindings and review/completion safeguards live in SQLite. Runtime collection never reads legacy note or JSON fields. Existing installations [migrate automatically before startup completes](sqlite-state-migration.md); cache reset retains authored state, bindings, acknowledgements and pending review decisions.

## Cleanup providers

`internal/cleanup.Service` asks registered providers for targets in registration order and executes a confirmed or automatically selected preview sequentially in that same order. Every target's `Source` must match the provider's source name. Providers also emit a user-facing `Description`, opaque `ResourceID`, generic workspace path/group traits, provider-owned `Operation` values, and typed `Safety` messages. Core cleanup and garbage collection never interpret session names, sandbox names, branch-publication fields, or provider metadata.

Providers also supply `CleanupTarget.Presentation`: `Singular` and `Plural` name the resource for grouped counts, while optional `Label` and `Detail` identify resources that need individual summary rows. Git emits the repository and branch here; runtime resources and workspace directories are counted together. Any target carrying safety notices gets an individual row regardless of its label. The TUI consumes this presentation without parsing provider-owned operation maps or resource names.

`CleanupSafety.Summary` optionally supplies a short label for a nonblocking effect (for example, “deletes local branch”); the full `Message` remains available in details and CLI output. Blocking safety messages are always shown in full above the summary, deduplicated by message, with markers on affected resources. `BlocksAutomatic` stops conservative GC. Providers mark only local-data warnings with `Expires: true`: local changes, unpublished commits, unavailable publication verification, or unknown anchor content. Structural safety failures never expire, and unknown/future warning kinds default to conservative blocking. These cleanup fields are transient socket payloads, not a change to the persisted workspace or task schema.

Providers receive explicit typed cleanup modes for preview and execution:

```go
type CleanupPreviewRequest struct {
    Task protocol.Task
    Mode CleanupMode
}

type CleanupRequest struct {
    Target protocol.CleanupTarget
    Mode   CleanupMode
}
```

- `CleanupSafe` is the default conservative GC/collection mode. Every `BlocksAutomatic` warning blocks automatic removal.
- `CleanupConfirmed` represents the selected task's explicitly confirmed cleanup. It may discard local work but does not authorise deleting arbitrary unknown anchor content or bypassing structural safety checks.
- `CleanupRetire` is selected only for registered workspaces from 24 hours until seven days done. Git contributes no targets; tmux removes the registered session, SBX stops (never removes) the registered sandbox, and Workspace validates and retains the anchor and registration. Runtime names, paths and available lifetime identities are rechecked; unavailable runtime observation fails closed. No local-data/publication inspection is required.
- `CleanupExpired` is selected by GC only for a registered workspace at or after its seven-day completion-based deadline. It permits discarding expiring local-data warnings, not ownership/path/registration or target-identification failures. `DiscardChanges()` is true for confirmed and expired modes, but expiry is a separate authorisation from broad manual force.

Muting alone does not mark work complete, archive an open note, authorise cleanup, or establish GC eligibility. Genuinely done muted work follows the same completion-based retention and expiry policy; manual cleanup remains available.

`internal/workspacegc` owns eligibility and filters the preview to one registered group or standalone workspace path. Its shared read-only `ExpiryAt(task)` helper requires a done task, valid `DoneAt`, and a workspace-owning ref with a registered `WorkspaceID` and path; `ExpiryRetention` is seven days (168 hours). Registered-workspace runtimes retire after 24 hours, with files, worktrees, branches, sandbox state and registration retained until expiry. `radar gc` / TUI `X` cannot bypass either registered deadline; only standalone conservative cleanup may skip its initial wait. The daemon checks hourly, so expiry means an attempt at the next GC run, not guaranteed deletion at the deadline. Reopening cancels expiry; filesystem timestamps and background activity do not extend it. Existing already-done workspaces use their existing completion timestamps, with no startup grace or schema/configuration change; disclose and review local data before installing.

The provider owns removal of only its resource type. tmux removes sessions, SBX removes sandboxes, Git removes worktrees and eligible Radar-owned local branches, and Workspace removes authorised anchor contents, the managed note link, and the empty anchor. Standalone observed worktrees do not expire and retain conservative GC and branch-preservation rules. Primary repositories, protected/shared branches, remote resources, canonical Obsidian notes, and external mount targets remain preserved. Expired cleanup can permanently discard local changes, unpublished commits, and unknown anchor files, with **no recovery archive**. Existing canonical completed-note relocation remains unchanged and is not a recovery mechanism for that data. See [workspace cleanup and rollout](workspace-cleanup.md#workspace-expiry).

The active provider order is tmux, SBX, Git, then Workspace. In runtime-retirement mode, tmux is removed, SBX is stopped, Git is skipped and Workspace is retained; no files are deleted. In destructive modes, processes stop first and members disappear before the anchor. Unknown anchor contents block conservative cleanup; expired-mode previews can authorise their removal within validated boundaries. The workspace provider alone interprets the global disposable-entry allowlist and its preview operation data; it never overrides member ownership or canonical-note protections. Recursive deletion is rooted, does not follow symlink targets, and refuses protected data inside the proposed removal boundary. Do not orchestrate another integration's resources from a provider.

## Checklist

1. Choose capabilities.
2. Add `internal/integration/<name>`.
3. Implement `Source` first.
4. Emit stable source refs and observations.
5. Add source ref contract tests and provider-specific parser/API tests.
6. Register the package once in `internal/app.DefaultIntegrations`.
7. Add only the minimum config needed.
8. Add `docs/integrations/<name>.md` using the documentation questions above, and update the capability matrix.
9. Avoid fallback chains, aliases, or duplicate command paths.

## Examples

### Zellij

Capabilities:

- `Source`
- `MultiplexerProvider`

Source refs:

- `zellij:session:<stable-session-id>`

Linking keys:

- `mark:<KEY>` from session name/path when present
- `workspace:<path>` when current/session path is known

### GitLab

Capabilities:

- `Source`
- `Reconciler`
- code review behavior through the same source/reconcile interfaces GitHub uses

Source refs:

- `gitlab:merge_request:<host>/<group>/<project>:<iid>`

Linking keys:

- `mark:<KEY>` from title/branch
- `branch:<host>/<group>/<project>:<branch>`
