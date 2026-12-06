# GitHub integration

GitHub supplies code-review work items through the `gh` CLI.

Registered durable agents can subscribe to this same collection with `radar agent add ... --collection github`. Tracking patterns are reused; filtering/posting policy belongs to the definition. See [collection events and Renovate tagging](../durable-agents.md#events-from-radars-github-collection) for baseline, catch-up, recovery and failure behavior.

## Getting started

GitHub integration uses the GitHub CLI. Its main GraphQL request includes the current viewer and runs concurrently with explicit tracked-PR collection. Make sure authentication works first:

```sh
gh auth status
```

Radar currently tracks:

- outstanding direct and team PR review requests as `needs attention`
- open PRs authored by you as `in progress`

Radar checks GitHub rate limits before collection. When a budget is low, Radar pauses GitHub collection until GitHub's reset time. TUI and CLI status reads use cached daemon state and do not trigger GitHub requests.

## Capabilities

`Source`, `StatusReporter`, `Reconciler`, `TaskFilterProvider`, `RateLimitReporter`, `WorkspaceSeedProvider`, `BoundSourceResolver`, `ResourceOpenProvider`, and the `CodeReviewProvider` composite role.

## Configuration and authentication

Authentication is the existing `gh auth` state. Radar does not store GitHub credentials. Omitted `github.enabled` activates collection when `gh` is installed and has a locally configured token; `false` skips collection and reconciliation, and `true` reports missing prerequisites as an error. Expired credentials and API failures are errors, not missing prerequisites.

Tracking and presentation use three independent lists:

- `github.track`: additional open PR discovery. Each entry requires `repos` and optionally exact `authors`. Omit authors to collect everyone's open PRs, including drafts. Repository patterns require a concrete owner, e.g. `acme/platform-*`, not `*/platform`. Entries are additive.
- `github.pull_request_rules`: match `repos`, `authors`, or both on **the same PR**. Actions: `keep`, `mute`, `deprioritize`.
- `github.activity_rules`: match `repos`, `actors`, or both for relevant comment/review activity. Actions: `keep`, `ignore`.

Rule lists use first-match precedence independently per PR/actor. Place specific exceptions before broad policies. Fields use AND, list values use OR; omitted selectors are unrestricted, but at least one nonempty selector is required. Rules can have a descriptive `name`. Rule patterns are case-insensitive and support `*`. Confirmed bots match `name` and `name[bot]`; humans do not acquire bot aliases. Unknown keys, actions, empty patterns and unsupported tracking scopes fail validation.

Fresh configuration contains empty lists, explanatory comments and commented-out examples. Setup preserves hand-authored comments and never rewrites an unchanged document merely to add guidance.

## Reviews after merge

By default, merging a PR completes its GitHub contribution. Opt specific
repositories into post-merge review work when the team's workflow still requires
requested reviews after merge:

```yaml
github:
  review_requests:
    include_merged_pull_requests: ["acme/team-*", "acme/shared-library"]
    merged_pull_request_max_age_days: 30
```

`include_merged_pull_requests` is a repository-pattern list, not a boolean. It is
empty by default. Patterns are case-insensitive, support `*` in repository names,
and require a concrete owner, just like `github.track`.

`merged_pull_request_max_age_days` defaults to **30** and accepts positive whole
days (1–36500). The cutoff is measured from the merge timestamp, not PR creation,
last activity, or the review-request timestamp. It applies to **both discovery and
already-tracked reviews**: at the cutoff an outstanding merged review stops
keeping the task active, even if GitHub still requests it. A request on an older
merged PR is therefore intentionally outside this policy. Increasing the cutoff
can bring such work back into scope. Open PRs are unaffected.

Within the configured scope and age, a merged PR with a current direct or team
review request contributes `attention`, with **merged — review requested**.
Submitting a review for the current request or withdrawing that request completes
that review contribution; an earlier review does not satisfy a later re-request.
A retained request that a later submitted review already satisfied does not keep
work active. Requests on the viewer's own PR do not create self-review work.
Closed-but-unmerged PRs remain done.

This uses the existing task model, not a separate review inbox. An outstanding
review can reopen a linked authored task and delays automatic workspace cleanup.
The remote PR remains merged and Jira is not reopened. Once a tracked review is
completed or expires, its new completion observation starts the cleanup grace
period rather than backdating it to merge. Other active linked work still keeps
the task open. Acknowledging activity does not complete a requested review, and
existing mute/deprioritization rules retain their normal semantics.

Merged review searches are paginated and scoped to configured repository owners,
then matched against the repository patterns. They do not expand authored-PR or
explicit tracking discovery to all merged PRs, or subscribe to unrelated
historical discussions. Search truncation (including GitHub's 1,000-result search
ceiling), incomplete review facts, and API failures retain previous observations
and report incomplete collection instead of implying completion. Cached Done
facts are rechecked while a bound PR is eligible for post-merge reviews.

Enabling this policy can surface older requests within the age limit. Preview
matching requests before rollout if the team has an existing backlog; Radar does
not automatically change configuration, clear requests, or reset cached tasks.

## Contribution, not whole-task policy

PR policy changes only the matching PR's effective presentation contribution:

- `keep`: normal contribution.
- `mute`: no independent visibility or attention from that PR.
- `deprioritize`: cap that PR's active contribution at low priority.

A Jira issue, authored note, other PR or local workspace keeps its own contribution. Informational refs do not independently surface work. Local-only tasks cannot match GitHub rules. A task supported only by muted PRs is hidden, including from Done and counts; linked tasks retain every PR for inspection and opening. Explicit whole-task muting (`radar-muted`, the Muted section) remains separate.

Muting does not delete refs, break linking, change completion or authorize cleanup. A muted open PR still prevents automatic completion and can reopen a completed authored note. Done remains terminal for attention. Acknowledgements affect only the source feedback they acknowledge, never another source's signal.

## Involvement and activity

Normal relevance comes first: feedback on your own PRs and replies in unresolved review threads you joined can raise attention. Actor rules then filter that activity. `keep` means normal relevance, not a subscription to all discussions. `ignore` does not cancel a direct request for your review. PR policy applies after activity rules; an activity exception cannot override PR mute/deprioritization.

Explicit tracking adds visibility but does not fetch every tracked PR's discussion stream. Existing authored, review-requested and participated collection supplies personal activity. Collected participation refs without relevant activity remain linkable and lifecycle-aware without surfacing independently.

## Collection and refs

Refs use `github:pr:<owner/repository>:<number>` identities, directly openable URLs, branch linking keys, per-PR author metadata and typed acknowledgement contracts. Authored, review, participation, explicit tracking and bound-PR resolution share the same policy semantics.

Extra tracking runs concurrently with the personal GraphQL request. Repository patterns expand through paginated owner repository connections, cached for 24 hours. Each concrete repository's open-PR connection is paginated, including branch and author facts; no global search limit lets unrelated repositories crowd out the configured scope. Overlapping scopes reuse requests and deduplicate PRs.

Missing active PRs become done only after a confirmed terminal state. Failed pages, inaccessible repositories and exhausted API budgets retain prior observations and report incomplete collection. A partial response never replaces a complete repository cache. Core/GraphQL budgets come from `gh api rate_limit`; collection pauses when low.

## Jira links

Radar links collected PRs to Jira without the GitHub for Atlassian app. It recognizes exact issue keys and URLs matching `linking_mark_prefixes`:

- One distinct key in the PR's source branch takes precedence. For example, `ABC-124-feature` normally links to `ABC-124`, even if the PR title, description, or commits mention `ABC-123`.
- A source branch with multiple distinct keys needs an explicit binding; Radar emits no automatic issue or branch join for that PR.
- With no configured key in the source branch, Radar uses keys in the PR title, the messages of commits belonging to that PR, and an opted-in description reference. Repeated keys are deduplicated. Multiple distinct title or commit references can still link all named issues; all contributing work must finish before the task is done.
- If a single-key branch join is blocked by conflicting authored notes, Radar can try an opted-in description reference for a standalone, unbound PR. It substitutes the exact Jira issue for the inferred ticket and repo/branch joins and checks the resulting group again before merging. Existing attachments and worktree ownership aren't moved. If the alternate can't be joined safely, the PR stays separate and its source row shows the related Jira key and that automatic linking was blocked.
- With no usable reference, use the existing [authored-note bindings](obsidian.md#muting-and-durable-source-bindings).

PR descriptions are **not parsed for Jira links by default**, including in existing configurations that omit the setting. To opt in, uncomment the generated example or set:

```yaml
linking_mark_prefixes: [ABC]
github:
  pr_description_jira_ref: 'refs: {key}'
```

This accepts a whole line such as `refs: ABC-123`. The format is literal except for the single `{key}` placeholder, which must match a key with a configured prefix. Free-text mentions and lines with extra text do not match. If matching lines name different keys, the description contributes no link. Set the format to an empty string or omit it to disable parsing. Disabling parsing does not split previously grouped tasks.

These rules apply to open, closed, and merged PRs. The target branch does not establish ownership. Jira issues referenced only by a new PR's configured description line or commits become discoverable on the following refresh. PR discovery still follows personal work, `github.track`, and explicit bindings; an issue reference does not subscribe to every PR in GitHub.

For branches without a key, Radar reads the PR's commit connection through `gh`, in pages of 100. It checks identity, unchanged head, counts, cursors, and every page. Enrichment uses at most four concurrent requests within a 15-second phase and the existing GraphQL budget. Inaccessible or truncated results report incomplete collection and retain the previous links; a partial commit list cannot replace a complete one. There are no Teamwork Graph requests or Rovo credit charges for linking.

Links stored only in Jira's Development panel are not imported. Add an explicit reference or binding before switching if those links matter. Existing merged task records are not automatically split. Task, note, and workspace formats remain unchanged; derived commit marks use the existing source metadata map.

## Workspace behavior

The workspace seed capability finds a matching local repository, resolves the PR head, fetches pull refs when necessary, and returns a generic existing-branch seed.

## Provider-owned browser opening

`radar_workspace_context.openable_resources` advertises targets from GitHub PR refs already associated with the current workspace's cached task:

| Target | Canonical URL |
| --- | --- |
| PR overview | `https://github.com/<owner>/<repo>/pull/<number>` |
| PR Changes / Files changed | `https://github.com/<owner>/<repo>/pull/<number>/files` |
| Associated repository home | `https://github.com/<owner>/<repo>` |

For example, select `github:open:pr:acme/app:123:changes` through `radar_open_resource`. Treat IDs as opaque selectors. The integration strictly validates repository segments, the positive PR number and consistent source identity, then builds the URL. It does not append paths to a caller-provided URL or trust the raw `SourceRef.URL`. Closed/merged PRs remain openable while associated; repository-home targets are deduplicated.

The generic service requires an unambiguous current-task association by stable workspace ID and rejects unknown, cross-task and changed targets before launching. A new PR needs normal Radar collection/association before it appears. Task-fact errors are reported through `resource_discovery_error`, without breaking unrelated workspace inspection. Opening performs only a bounded cached-daemon read: it neither starts the daemon nor triggers collection.

Each batch of up to 16 selected IDs requires **one explicit confirmation showing all exact URLs**, regardless of `workspace.auto_confirm`. Without an approval channel there are no launches. Fixed host `open` (macOS) or `xdg-open` (Linux) launches the default browser; no `gh --web`, API call, HTTP validation or browser automation is involved.

This is a narrow host-browser exception: browser traffic, redirects, assets and authenticated sessions are **outside SBX network policy**. Results report `launch_requested`, not page load. There is no response/DOM/cookie/tab access. Arbitrary URLs, query/fragment payloads, local files/HTML and non-HTTPS schemes are not accepted. Validate the whole batch before launching; runtime failures return per-target outcomes without undoing or retrying successful launches.

## Configuration example

```yaml
github:
  track:
    - repos: ["acme/platform-*"]
      authors: ["renovate[bot]"]
  pull_request_rules:
    - repos: ["acme/important"]
      authors: ["renovate[bot]"]
      action: keep
    - authors: ["renovate[bot]"]
      action: deprioritize
    - repos: ["acme/noisy-repo"]
      action: mute
  activity_rules:
    - actors: ["review-bot[bot]"]
      action: ignore
```

Tracking is not a subscription to unrelated discussions. For matching rules,
fields combine with AND and values within a field with OR; the first match wins.
See [configuration](../configuration.md) for other settings.

## Rollout

This is an intentional configuration and policy change, not a compatibility layer. Edit existing `github.filters` configuration manually before installing/running the new binary:

1. Put additional repository/author discovery into `track`.
2. Convert repository/user presentation rules to `pull_request_rules`, using `authors`.
3. Put comment/review suppression into `activity_rules`, using `actors` and `ignore`.
4. Reorder policies for first-match precedence. Old unconditional mute behavior requires mute rules first, but now applies only to PR contributions.
5. Remove the old fields. They are rejected rather than silently ignored.

The rebuildable task cache stays at version 8. `SourceRef.Presentation.Hidden` and `Task.AttentionSourceRefID` are additive fields; existing records, IDs, bindings and acknowledgements remain readable. No note, workspace registry or authored preference schema changes. A full refresh supplies new author/activity metadata to old cached refs. Do not assume old cached authorless observations can match author rules before that refresh.

Repository and tracked-PR cache files keep their JSON envelopes. The tracked cache now keys observations by concrete repository rather than owner/author pairs; old entries are unused and can be removed manually, but no reset is required for correctness. New queries repopulate those entries. Before installation, inventory the actual config/state/cache paths and perform a read-only preflight; do not reset user data or install an incompatible config without an explicit rollout decision.

## Validation

```sh
go test ./internal/integration/github/... ./internal/state ./internal/protocol ./internal/collector ./internal/notification ./internal/config ./internal/server ./cmd/radar
radar rate-limit
```
