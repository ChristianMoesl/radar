# Workspace reconciliation

Radar exposes one declarative workspace-membership mutation path: `radar_reconcile_workspace`.

## Contract

1. Call `radar_workspace_context` from the workspace anchor or any member directory.
2. Copy its revision and complete `desired` state.
3. Change only the requested resources.
4. Submit the original revision and modified state to `radar_reconcile_workspace`.
5. Radar previews the exact difference. Pi prompts once for the whole plan if any change needs approval. [Requested mount permissions](#requested-mount-approval) take precedence over `workspace.auto_confirm`.
6. If the plan changes before apply, Pi evaluates the replacement plan independently. An earlier approval does not carry over.

The machine-readable CLI equivalent is (omit `--json` for a readable summary):

```sh
radar reconcile-workspace --workspace <path> --request <json> --preview --json
radar reconcile-workspace --workspace <path> --request <json> --plan <accepted-plan-id> --json
```

## Requested mount approval

To share a host directory, append `{"path":"/absolute/host/directory"}` to
`desired.sandbox.additional_mounts`. Use `"read_only": false` only when writes
are needed. Radar resolves the existing directory and shows the actual host
path and access mode. The mount persists in this workspace until removed.
To unmount, omit that entry while retaining all other requested resources.

- A new path (including read-only) or a write upgrade **always requires approval**, even with `workspace.auto_confirm: true`. Removing a read-only override that exposes a writable parent is a write upgrade.
- Pure removals and changes from writable to read-only **never prompt**, even with `workspace.auto_confirm: false`. [SBX recreation](#sbx-mounts) still interrupts processes and discards private VM state when effective mounts change.
- Other changes follow `workspace.auto_confirm` (default `true`). For example, removing a mount and adding a port together still requires confirmation if auto-confirm is disabled. Managed mounts such as the shared clipboard directory are not agent requests.

Only a plan with `auto_confirm: true` permits automatic application by an agent.
Pi stops before applying if approval is denied or unavailable. The durable
agent tool returns the plan for a human decision instead. Granting access via
the CLI requires `--plan` with the reviewed preview ID. The ID detects drift;
the trusted adapter, not the agent, obtains consent.

## Missing source repositories

If the source repository is not checked out, inspect `repository_dirs` and `repositories` in workspace context, then call `radar_clone_repository` with the GitHub remote and an absolute direct-child destination under a returned host root. Radar previews and explicitly confirms the initial host clone, regardless of reconciliation auto-confirm. It can instead return a verified existing matching checkout without mutation. Cloning inside the sandbox is not a substitute.

After success, inspect fresh context, call `radar_repository_refs` and submit the selected branch through normal reconciliation. The clone tool never selects branches, attaches worktrees, runs setup, or changes sandbox mounts/ports. See [host source cloning](integrations/git.md#host-source-cloning).

## Workspace model

Every managed workspace has a stable anchor below `workspace_root`:

```text
<workspace_root>/plan-authentication/
├── notes.md
├── frontend--feature-auth/
└── api--feature-auth/
```

The anchor is Pi, tmux, configured editors, and SBX's working directory. Members are real Git worktrees and direct children named from repository and branch. A workspace may contain zero members. No member is primary or protected because it was added first.

`<workspace_root>/.radar-workspaces.json` remains the single authoritative registry file. It stores every anchor, canonical note path, runtime settings, sandbox intent, and worktree member. The registry is versioned and rejects the former primary-worktree schema rather than interpreting or migrating it implicitly.

## Mandatory-note rollout

Before installation, inventory existing workspaces and associate canonical notes with any note-less records in a one-time local operation. Preserve existing associations and never overwrite an existing `notes.md`. No migration logic or legacy configuration keys are added to Radar. An unconfigured or unavailable vault fails new creation, and a missing canonical note fails opening rather than silently generating a replacement.

## Filename rollout

The managed note link is named `notes.md`. Before upgrading an existing installation, stop the old daemon and rename each registered workspace's `note.md` symlink to `notes.md`. Verify that the old link targets the registry's canonical note and that the destination does not exist. Do not rename the canonical Obsidian file or overwrite user content. Update user-owned instructions that mention the old workspace filename.

This change does not alter the registry schema or migrate existing links automatically. An old link left behind is unknown anchor content and blocks cleanup.

## Manual workspace editor

Press `w` on a task to edit its workspace, or `c` to create a new workspace. Both use a draft containing zero or more Git worktrees. Every new workspace automatically gets a canonical Obsidian note; an existing task note is reused. There is no note selection control. The editor uses the same planner as the CLI and agent tools.

- `a`: add a repository and choose a new or existing branch.
- `x`: stage removal of the selected worktree. Dirty worktrees are blocked.
- `Enter`: validate, create, and open a new workspace directly, without a confirmation dialog. Edits to an existing workspace still show the full plan and require confirmation with `y` or `Enter`. Creation requests that resolve to existing workspaces also retain confirmation.
- `Esc`: return from confirmation or cancel the draft without applying it.

Notes are one-way additions. Neither the editor nor reconciliation can replace or detach an attached note. The canonical file is never deleted. The preview includes the automatic note creation and any required SBX recreation. Authoritative remote work drives the persisted lifecycle, with explicit reopening protected by the note's completion baseline. Creating its private directory and note happens only during apply.

The editor preserves requested mounts and ports. Its first version does not edit those resources or change sandbox enablement. Initial runtime settings use the first selected repository's overrides, if any; adding repositories to an existing workspace does not replace persisted runtime settings.

Task activation prefills this editor from Obsidian, GitHub, or task metadata. `radar create`, fork, and activation all use the same resource planner and apply engine. Unmanaged external worktrees retain their direct session-opening behavior.

## Desired state

```json
{
  "revision": "workspace-state-hash",
  "desired": {
    "note": null,
    "worktrees": [
      {
        "repository": "/absolute/source/repository",
        "branch_mode": "existing",
        "branch": "feature/example"
      },
      {
        "repository": "/absolute/other/repository",
        "branch_mode": "new",
        "name": "feature-example",
        "base": "origin/main"
      }
    ],
    "sandbox": {
      "additional_mounts": [
        {"path": "/absolute/host/directory", "read_only": true}
      ],
      "ports": [
        {"host_port": 3000, "sandbox_port": 3000}
      ]
    }
  }
}
```

Worktrees, requested mounts, and ports use replacement semantics. Omitting a member removes it. `worktrees: []` is valid and returns the workspace to planning without removing its anchor or note.

Members use repository-and-branch identity. One workspace may contain several repositories or several branches from one repository, while a repository-and-branch pair may belong to only one registered workspace.

`note: null` leaves the current note unchanged. To attach an existing note, provide `{"path":"/absolute/canonical/note.md","linking_key":"obsidian:task:<uuid>"}`. The Obsidian provider validates the path and identity. Retaining an attached note uses the same object returned by workspace inspection. A different note is rejected. Creation previews return a prepared `note` with stable identity and `create: true`; callers pass it back as the creation request's `Note` alongside `ExpectedPlanID` when applying. The editor retains this identity when applying creation directly and across confirmation and draft edits. The canonical file is not written during preview.

The original `task_linking_key` remains stable, including Pi session identity. An optional `note_linking_key` records a secondary authored-note association without replacing a Jira or GitHub task link. Notes that are already the workspace's task use that task key. This adds an optional registry field without changing existing records; it does not migrate or rename files. Do not run an older Radar binary after writing secondary note associations because it would not preserve the new field.

## Inspection

`radar_workspace_context` resolves the registry before trying Git. Calls from the anchor, `notes.md`, a member root, or a nested member path return the same workspace ID. The result includes:

- `workspace_path` and workspace identity
- canonical and workspace note paths, without note contents (absent only on unmigrated records)
- revision and typed capabilities
- complete desired state
- every member's repository, path, branch, dirty status, instruction files, and skill paths
- current sandbox mounts and observed ports
- repositories discovered through Radar configuration
- `repository_dirs`: existing configured source roots as canonical host paths
- `openable_resources`: provider-advertised opening targets for existing current-task refs, with exact canonical URLs
- `resource_discovery_error` when cached task facts cannot be resolved; other inspection fields remain available

The tool returns only the current logical workspace, not every record in `.radar-workspaces.json`. Opening target IDs are ephemeral selectors, not authority or new source associations. Select them through `radar_open_resource`, which rederives them and requires one explicit confirmation per batch independently of reconciliation auto-confirm.

## Safety

- Revisions cover workspace, note, member, runtime, sandbox intent, and observed port state.
- Dirty worktrees cannot be removed.
- Removing a clean member deletes its local branch unless it is a protected default branch.
- Plans warn when publication cannot be checked or commits are absent from remote-tracking refs.
- Remote branches are never deleted.
- Additional mounts require absolute paths, default to read-only, and cannot replace Radar-managed mounts.
- Host ports are unique and published as TCP4 on IPv4 loopback.
- Leave `desired.sandbox: null` for an unsandboxed workspace unless explicitly [attaching SBX](integrations/sbx.md#explicit-attachment-to-an-existing-workspace). An attached sandbox cannot be detached; retain its full desired state.

## SBX mounts

Radar derives the effective managed mount set from:

1. the workspace anchor
2. the private canonical task directory
3. one external Git common directory per repository represented by a member
4. global and member repository configured mounts
5. agent-requested mounts

Nested members are already visible through the anchor and are not mounted separately. Parent and duplicate mounts are reduced when their access mode is equivalent.

Changing the effective set removes and recreates the sandbox under the same name. This interrupts sandbox processes and discards private VM state. Radar retries transient create failures with bounded cleanup and backoff. Each removal first observes and rechecks the current lifetime, makes at most one removal call, then requires both the reusable name and observed lifetime to be absent before creating again. A renamed original, replacement, ambiguous or unavailable listing, cancellation or removal-command error stops that attempt without replaying removal or starting another create. Bounded disappearance polling waits only for the same original lifetime. Explicit confirmed recreation additionally requires its original confirmed lifetime at both pre-removal observations through the shared reconciliation handoff; disappearance or identity drift refuses before removal or creation. Failed-create cleanup observes its own attempt's lifetime, not the removed original. Explicit recreation observes a replacement's identity, supported state and mounts before port restoration. Restoration port operations, the single state-restoring stop/exec, and the final port read address the sandbox by name. Radar checks the replacement UUID before port reads and writes and before restoring state, and brackets the final port read with UUID/state/mount observations. The existing port set-difference policy is unchanged. Missing or ambiguous evidence, observed drift, cancellation, or command rejection stops the attempt without switching selectors or replaying commands; port provider errors are withheld. These checks identify the observed replacement, not which create operation produced it. Failure can follow partial creation/port/state changes. These bounded identity observations do not prove fresh ownership/activity eligibility, reserve future safety against external SBX changes or authorize a blind retry. Radar does not roll back completed note or worktree changes when SBX or port reconciliation fails.

Radar requires local SBX 0.54.0 or newer and uses sandbox names for managed workspace replacement. Runtime UUIDs from the SBX listing are identity evidence, not command selectors for replacement. Radar holds its workspace/name admission and checks the observed UUID immediately before removal and around recreation outcomes. This cannot prevent another SBX client from reassigning the name between a check and the command, or detect all intervening changes. Do not modify the target directly in SBX during reconciliation. Failed-create cleanup and other cleanup/retirement operations do not switch to name addressing.

Explicit recreation also refuses ambiguous secret/policy metadata in its preview
and fresh pre-removal check: repeated decoded object members and noncanonical
case-fold aliases of interpreted safety fields cannot hide nonempty inventories
or sandbox-local policy rules. The generated kit-policy exception requires an
explicit nonnull `editable: false` plus matching provisioning provenance. Missing
or null editability is unknown, not evidence that a rule will be regenerated.
Empty inventories, global policies and irrelevant additional metadata remain
supported. These are point-in-time metadata guards, not an external-writer lock,
secret export, recovery instruction or permission to retry after partial changes.

## Pi resources

Install the package with `pi install npm:@christianmoesl/pi-radar` and keep the separately installed `radar` binary on PATH. If replacing a Git installation, remove its source first as described in [Pi integration](integrations/pi.md#package-scope-and-switching-sources) to avoid duplicate loading. Manual `pi` and `pi -c` launches from the anchor use the same integration as Radar-launched Pi. `radar workspace-context --registration-only [--workspace <path>] --json` returns `registered` and, for registered paths, `workspace_path` without inspecting Git, sandbox resources, or discoverable repositories. This is the startup activation check, not a replacement for the full context required before reconciliation. Unregistered paths return `{"registered":false}`; invalid configuration or registry data remains an error.

The installed `pi-radar` extension activates only inside registered workspace anchors or member directories and contributes member `.pi/skills/` and `.agents/skills/` paths, injects path-labelled repository instruction files with repository-only scope, and reloads resources after membership changes without losing conversation history. For duplicate skill names across worktrees of the same repository, it silently uses the first member containing that name in workspace-context order (worktree paths sorted lexicographically); skills unique to later members remain available. Conflicts within that selected worktree or between different repositories are still excluded and reported. It reports additions, removals, and refresh failures. Member `.pi/settings.json`, extensions, prompts, and themes are not loaded.

## Partial apply

Creation registers the anchor before applying its resources. The note association is persisted before worktree and runtime provisioning. A failed apply keeps completed notes and worktrees, so retries reuse the associated note. Inspect the workspace again and stage the remaining changes instead of blindly resubmitting the old draft. The editor discards a failed apply's stale draft and refreshes local task state. Sandbox and port failures remain retryable, and pending member setup can be retried through reconciliation.

## Cleanup

Cleanup order is tmux, SBX, Git members, then the workspace anchor. The anchor provider removes Radar-owned entries and explicitly configured disposable root entries (`workspace.cleanup.disposable_entries`), and refuses unknown files during conservative GC. Explicit manual cleanup previews unknown entries with a permanent-loss warning and deletes them only after confirmation. It never removes the canonical Obsidian note.
