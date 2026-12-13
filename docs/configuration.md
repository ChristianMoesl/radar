# Configuration

[Documentation](README.md) · [Guided setup](installation.md#reconfiguring-with-radar-setup)

Start with **`radar setup`**. It prefills your current settings, preserves custom
layouts and unchanged secrets, and saves only after review. For settings outside
the wizard, edit the YAML file reported by:

```sh
radar config-path
```

The default is `$XDG_CONFIG_HOME/radar/config.yaml`, or
`~/.config/radar/config.yaml`. Setup preserves comments and unedited settings;
edits may normalize whitespace. The daemon and `config-path` do not create the
file or bypass onboarding.

## Files and credentials

| File | Purpose |
| --- | --- |
| `config.yaml` | Directories, tool settings and connection metadata |
| `secrets.yaml` beside it | Other integration secrets, stored with owner-only permissions; Jira/Datadog use CLI-owned OAuth |
| `AGENTS.md` beside it | Instructions for Radar-managed Pi sessions |
| `.radar.yaml` in a repository | Repository-specific copy/setup commands and runtime overrides |

Secrets are plaintext, not encrypted. They never appear in the config preview;
see [CLI OAuth and secret storage](installation.md#settings-and-secrets).
GitHub credentials stay with `gh`, Jira with `twg`, Datadog with `pup`, Terraform with `tfctl`, and
Pi provider authentication stays with Pi.

The installer creates the default `AGENTS.md` only if missing. Edit it to change
agent behavior for Radar workspace/resource management. Pi reads it before each
turn, so instruction changes need no restart.

## Directories and linking

A minimal directory configuration looks like:

```yaml
repository_dirs:
  - ~/code
workspace:
  root_dir: ~/.local/share/radar/workspaces
obsidian:
  vault_path: ~/Documents/Radar
linking_mark_prefixes:
  - ABC
```

- **`repository_dirs`**: existing source roots searched when adding a repository. Workspace context exposes usable roots as canonical absolute host paths. The approval-gated [source cloning tool](integrations/git.md#host-source-cloning) can create a direct-child checkout under one of them; it never creates missing roots or changes configuration. Initial cloning and each browser-opening batch always require their own explicit confirmation, independently of `workspace.auto_confirm`.
- **`workspace.root_dir`**: where Radar creates workspace anchors and their worktrees.
  Defaults to `$XDG_DATA_HOME/radar/workspaces`, or `~/.local/share/radar/workspaces`.
- **`obsidian.vault_path`**: the notes parent directory. Despite the setting's name,
  an ordinary directory is fine; Obsidian is optional. Radar stores tasks in its
  `Tasks/` folder. Setup creates a missing parent only after confirmation and never
  creates `.obsidian/`. Every new workspace needs a valid notes directory.
- **`linking_mark_prefixes`**: optional ticket prefixes, such as `ABC` for `ABC-123`.
  Omitted or `[]` disables only ticket-prefix linking; source, branch and workspace
  linking still work. Prefixes are uppercased, begin with a letter, and contain only
  letters/numbers. Radar matches complete `<PREFIX>-<NUMBER>` marks, not unrelated
  suffixes such as `Origin-096e274f`.
- **`github.pr_description_jira_ref`**: optional whole-line template (for example,
  `'refs: {key}'`) for a Jira reference in a GitHub PR description. Omitted or
  empty disables description parsing. See the [GitHub linking rules](integrations/github.md#jira-links).

Changing directories does not move existing notes or workspaces. Old
`workspace_root` configs must be edited to use `workspace.root_dir`; there is no
legacy-key alias or automatic migration.

## Workspace and agent defaults

```yaml
workspace:
  auto_confirm: true
  cleanup:
    disposable_entries: []
model: github-copilot/claude-sonnet-4.5
thinking: medium
```

`workspace.auto_confirm` defaults to `true`: Pi's workspace tool automatically
applies ordinary validated changes. Set it to `false` to prompt for those changes.
[Agent-requested mount grants](workspace-reconciliation.md#requested-mount-approval)
always require approval, including new read-only mounts and write upgrades.
Pure removals and read-only downgrades never prompt. Dirty-worktree and
ownership checks still apply.

`workspace.cleanup.disposable_entries` authorizes deletion of exact workspace-root
entries, not glob patterns. The default is empty. Read the
[cleanup policy](workspace-cleanup.md#disposable-workspace-root-entries) before
adding anything; completed registered workspaces have 24-hour runtime retirement and seven-day destructive expiry.

`model` and `thinking` become Pi's `--model` and `--thinking` arguments for new
workspace sessions. Choose a model available through your Pi provider. A
repository's `.radar.yaml` can override these values. See
[repository setup](workspaces.md#repository-setup) and
[tmux layouts](integrations/tmux.md#workspace-layout) for commands and panes.

## Optional integrations

GitHub, Jira, Datadog, Terraform and SBX each accept `enabled`:

| Value | Meaning |
| --- | --- |
| Omitted | Detect prerequisites at runtime |
| `false` | Explicitly disabled |
| `true` | Enabled; missing prerequisites are an error |

For example, `github: {enabled: false}` disables GitHub collection. Setup records
your explicit choices for GitHub, Jira, Datadog, Terraform and (on macOS) SBX. New SBX
setups get a complete user-owned kit and wired startup directory; existing
explicit sandbox recipes are preserved. API failures do not silently
disable an integration. See [activation rules](installation.md#optional-integrations)
for prerequisites and [repository precedence](installation.md#repository-precedence-and-existing-workspaces)
for SBX overrides and existing-workspace behavior.

Integration-specific configuration belongs in its guide:

- [GitHub tracking and PR/activity rules](integrations/github.md)
- [Terraform CLI profiles, personal runs and workspace scope](integrations/terraform.md)
- [Jira issue types, status mapping and OAuth selectors](integrations/jira.md)
- [Datadog monitor scope and credentials](integrations/datadog.md)
- [Task notes and Obsidian](integrations/obsidian.md)
- [SBX local kits, credentials, custom images and startup scripts](integrations/sbx.md)

Existing configuration is never automatically migrated. Review the relevant
integration's rollout instructions when updating older settings.
