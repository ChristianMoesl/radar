# Guarded startup disclosure coverage

Diagnostic start/restart remains unsupported: schema 44 and
`runtime_controls:false` are unchanged. This inventories the current private
`integration.AgentStartPreview` and runner declaration. It is
**not proof that every native effect is disclosed**, approved or independently
verified. These are trusted in-process inspection fields, not public fields or
serialized execution authority.

See [guarded agent startup admission](guarded-agent-start.md) for native capture,
retention, freshness and one-use execution, and
[original guarded runner arguments](guarded-agent-runner.md) for runner targets.
The tables describe captured policy, not fresh observations or resource outcomes.

## Private preview fields

The source of this inventory is `internal/integration/agent_start.go`. The native
workspace capture retains the original policy in
`internal/integration/workspace/agent_start_plan.go`; `Manager.PrepareStart`
combines it with original stopped-registration and runner evidence. The explicit
native provider carries the same snapshots to private daemon trusted approval.
Missing disclosure must refuse, never trigger another planner or launcher.

| Field | Current private disclosure and limit |
| --- | --- |
| `ID` | Original registered agent identity, not permission to select another agent. |
| `Desired` | Desired intent before execution, not persisted post-attempt state or a no-write policy when already true. Native admitted startup persists Desired=true through the replacement described below. |
| `Runner` | `Declaration()` returns the original runner selectors listed below. No executable, config, log or cache contents. |
| `Setup` | `Command(i)` discloses original ordered unscheduled shell text, execution directory and repository policy source, with location/counts. Not referenced script contents or command outcomes. |
| `Sandbox` | Original reusable name and prospective none/retain/resume/create/recreate effect. Recreate interrupts processes; a name is not lifetime ownership or a reservation. |
| `Readiness` | Original optional sandbox invocation: ordered `Arg(i)`, directory and timeout. Invocation policy is not observed readiness. |
| `Note` | `Note()` discloses original canonical retain/attach/create-and-attach policy, paths, linking key and requested creation title. Not note contents or successful link attachment. |
| `Registry` | `Target()` and ordered conditional `Write(i)` disclose the original registry file, complete normalized target record and checkpoint records. Not unrelated records, whole-file bytes or continuously guarded resource state. |
| `SharedDirectory` | `Directory()` discloses none or ensure-private parent/child creation policy and mode 0700. Existing directories must already comply; no chmod or repair is promised. |
| `Worktrees` | `Worktree(i)` discloses original ordered EnsureWorktree requests, repository/destination, branch mode/base and copy-file names. Existing mode may create a local tracking branch. No removal authority or frozen Git refs/copy contents. |
| `Mounts` | `Mount(i)` discloses original ordered same-path bindings and read-only/read-write access. Not actual access or filesystem identity. |
| `DesiredPorts` | `Port(i)` gives desired pairs; ordered `Change(i)` gives native removals/publications. Unpublish targets all address bindings for its selector; publish is IPv4 TCP localhost. Desired pairs alone omit possible removals. |

## Runner selectors

The source is `internal/integration/agent_start_runner.go`. Every row describes an
original declaration, not executable/content identity or a completed effect.

| Field | Current private disclosure and limit |
| --- | --- |
| `ID` | Exact original registered agent. |
| `Workspace` | Registered workspace binding, not host process cwd. |
| `Node` | Original resolved native Node path; unchanged paths do not attest unchanged code. |
| `HostOverride` | Original explicit host override; empty selects this binary's supplied runtime. |
| `Entrypoint` | Exact registered argument, possibly relative; not resolved script contents. |
| `WorkingDirectory` | Original host cwd path pinned on the retained child command, not directory identity. |
| `LogPath` | Original runner.log append/create target for both stdout and stderr. |
| `LogExists` | Append to the original regular leaf versus exclusive creation when originally absent; not log contents. |
| `DaemonSocket` | Original injected daemon control socket path, not authenticated peer identity. |
| `RadarBinary` | Original injected Radar executable path, not executable contents. |
| `RadarBinaryOverride` | Explicit binary selection versus the current executable. |
| `DataDirectory` | Original native instance directory argument, also identifying its derived `registration.json` desired-state replacement target. |
| `ConfigPath` | Original config.json argument; configuration contents stay private. |
| `ListenerSocket` | Original agent listener path, distinct from the daemon socket. Also declares native recursive parent-directory preparation, described below; not listener creation. |
| `SuppliedRuntime` | Exact content-addressed runner target below the original agent root, or empty for an explicit override. Native materialization may reuse a tree or stage/extract/activate the embedded archive; cache presence and the execution-time staging basename are not captured. |

The original `DataDirectory` also binds its `registration.json` write target,
not a new stored selector. `Desired` is a capture fact: native admitted startup
persists Desired=true even when already true. The existing shared writer
serializes the known decoded registration, drops unknown private extensions
(including workspace extensions) and replaces formatting. It stages an
execution-time `.agent-*` file in the same directory, sets mode 0600, writes and
syncs it, closes it, then uses rename to replace the registration and syncs its
parent. Existing leaf mode/inode are not preserved. Successful persistence clears
native manager retry state. Capture/denied/already-cancelled admission leaves the
original bytes, permissions and retry evidence intact. Later failure can retain
the replacement; there is no rollback or automatic replay. Temporary-name cleanup
is attempted on normal return/error, not promised after a crash. An error after
rename may follow an accepted replacement. This is not a transaction, reserved
temporary basename, public registration payload or resource-outcome proof; see
[the native rewrite boundary](guarded-agent-runner.md#native-desired-registration-replacement).

The original `ListenerSocket` parent is also an effect target: `socket.EnsureDir`
uses `os.MkdirAll` mode 0700 before runner log/child creation, potentially creating
missing ancestors (subject to umask). This is not directory identity or a
private-parent guarantee. It retains existing permissions and follows directory
symlinks rather than repairing them. Directory preparation is not listener creation
or readiness evidence. Capture/inspection and denied admission do not create the
directories. After admitted preparation, later failure may leave these directories
and accepted workspace/desired-intent effects behind; there is no rollback or
automatic retry. The target is derived from the existing frozen listener path,
not a second stored selector or a new public field.

Retained native capture and launch checks also refuse nonempty `NODE_OPTIONS`
and `NODE_PATH`: undisclosed bootstrap/module-search overrides are not silently
approved or retained. The retained child pins both empty with the original
control paths; ordinary lifecycle inheritance is unchanged. This narrow boundary
does not attest other inherited environment, module contents or loaded code; see
[the runner boundary](guarded-agent-runner.md#retained-node-bootstrap-boundary).

## Known absence is not missing evidence

A validated known empty policy is not unknown evidence. Local mount/port
snapshots may be zero; a sandbox requires its explicit bound policy. Setup none,
no readiness command, no note/shared-directory effect and empty worktree additions
have their own native validation rules. Do not infer absence from a count, zero
struct or omitted JSON. Indexed inspection does no I/O, refresh or admission
renewal; copying a declaration cannot change its original retained authority.

Original registration/owner/listener/config evidence, workspace intent/options,
sandbox lifetime and observed port rows remain separate execution safeguards.
They are not all fields in these disclosure tables. No finite policy table proves
resource ownership, a filesystem reservation, unchanged dependencies/environment,
loaded code or detection of changes restored between point-in-time checks.

## Public approval and outcome gap

`protocol.DiagnosticAgentStart` and the pure private daemon projector expose only
finite identity, capture/dispatch/handler facts and independently read
registration/listener observations. They do not expose the policy tables above.
The public dispatcher does not route startup; a strict staged client contract
is not an enabled control. The private synchronous approval hook is also not
proof of interactive consent.

The pure daemon projector requires the complete canonical startup request through
`ValidDiagnosticAgentStartRequest`, as well as a matching finite response. Missing,
relative or unclean private selectors, feedback-path mismatches and installation
workspace selectors refuse without echoing paths, I/O or consuming admission.
Wire-shape validation alone cannot check those withheld request paths. Canonical
selectors are not registered-path attestation, effect approval or outcome proof.

Before enabling startup, bind a complete finite public effect view, strict
version-matched validation, fresh exact-target user consent and
independently grounded resource outcomes to the same retained admission.
Do not simply serialize private structs:
commands, paths, note titles and registry records may be sensitive, and repository
text is untrusted data, never authority. A PlanID is freshness, not consent.
Handler success, desired intent and a matching listener are not completed startup,
loaded-definition or per-resource success evidence. Missing outcomes stay unknown.

Restart still requires its separate shutdown/partial-failure design; start of an
already stopped registration is not atomic restart. No automatic replay or retry,
silent replan, alternate executor, capability/schema or persisted-format change is
introduced by this audit. Partial effects may survive failure, cancellation or a
lost reply without rollback or renewed admission.
