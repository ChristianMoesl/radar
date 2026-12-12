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

`protocol.DiagnosticAgentStart` and the pure private daemon projector describe
finite identity, capture/dispatch/handler facts, prospective category/counts and
the independently read finite observations inventoried below. They do not expose
the exact private policy tables above. The public dispatcher does not route
startup; a strict staged client contract is not an enabled control. The private
synchronous approval hook is also not proof of interactive consent.

The pure daemon projector requires the complete canonical startup request through
`ValidDiagnosticAgentStartRequest`, as well as a matching finite response. Missing,
relative or unclean private selectors, feedback-path mismatches and installation
workspace selectors refuse without echoing paths, I/O or consuming admission.
Wire-shape validation alone cannot check those withheld request paths. Canonical
selectors are not registered-path attestation, effect approval or outcome proof.

### Staged observation inventory

This inventory follows `protocol.DiagnosticAgentStartObservation`, the native
`integration.AgentStartObservation` vocabulary and the original bounded lifecycle
reads. It is not enabled startup routing, not complete exact-effect disclosure,
not fresh interactive consent and not proof that all resources succeeded. Every
state member is required, including explicit unknown; `observed_at` is omitted
when evidence is unknown. A positive fact never fills another unknown member.

| Field | Public vocabulary | Grounding and limit |
| --- | --- | --- |
| `evidence` | `unknown_not_observed`; `bounded_native_start_reads` | No retained observation versus bounded native reads after original effect-sequence entry. Not a complete or durable operation history. |
| `registration` | `unknown`; `matching_desired_definition`; `original_preserved` | Matching decoded desired definition, or original registration leaf continuity. Not loaded code, completed startup or ownership attestation. |
| `runner` | `unknown`; `matching_listener_present`; `no_listener_and_no_live_observed_owner` | Original native hello/snapshot and observed owner liveness. Not PID incarnation, process attribution, completed work or absence of other resources. |
| `runner_log` | `unknown`; `original_regular_log_retained`; `accepted_created_log_present`; `original_log_absence_preserved` | Stable original or natively accepted regular-leaf identity/mode, or original absence preserved. Not contents, append success or byte attribution. |
| `shared_directory` | `unknown`; `private_directory_pair_present` | Stable real immediate parent/child identities with required 0700 permissions at the original ensure-private target. Not creation attribution, contents or sandbox access. |
| `registry` | `unknown`; `planned_final_registry_record_present` | Equality to the original planned final normalized record through the native provider's post-attempt acquisition gate. Not writer attribution, intermediate checkpoint completion, setup success or member/resource outcomes. |
| `listener_directory` | `unknown`; `listener_directory_present` | Stable real socket-parent and its immediate parent identities/modes. Not all ancestors, private permissions, listener creation or readiness. |
| `note_link` | `unknown`; `planned_note_link_and_regular_target_present` | Stable original exact link bytes, real immediate directories and regular target metadata. Not note contents, linking-key/title identity, authoring, ownership or sandbox access. |
| `worktree_directories` | `unknown`; `planned_worktree_directories_present` | Stable real anchor and every original EnsureWorktree destination identity/mode, with a nonzero original worktree count. Directory metadata only, not Git checkout, branch/base, registration, repository identity, copied-file contents, setup or sandbox access. |
| `sandbox_runtime` | `unknown`; `original_sandbox_lifetime_running` | Same original retain/resume lifetime independently listed running across the listener probe. Not creation/resume attribution, ownership, mounts, ports, readiness or work. Create/recreate outcomes remain unknown. |
| `observed_at` | Omitted with unknown evidence; otherwise canonical UTC `RFC3339Nano` | Retained observation completion time within original admission bounds, not an atomic snapshot, continuously fresh evidence or a reservation. |

No private selectors, paths, commands, records, hashes, filesystem identifiers,
PIDs, contents or provider error strings enter this inventory's wire values.
The strict staged client checks the complete finite nested shape and original
preview binding; supported fact vocabulary is not permission to change captured
effects, counts, targets or one-use admission. A native handler error can retain
independently observed facts without becoming success; cancellation/expiry
withholds the whole observation. Known-empty policy is not positive presence or
resource absence. Unsupported, unsafe or unavailable evidence remains unknown,
never rollback, repair authority or permission for automatic retry.

The detailed resource sections below state each acquisition boundary. Registry
record equality and worktree-directory presence do not establish actual Git,
setup, runtime, mount or port outcomes. Those remaining independent outcomes,
exact public effect disclosure/fresh private-effect approval and separate
restart/shutdown/partial-failure acceptance remain incomplete. This audit leaves
schema 44, `runtime_controls:false`, persisted formats, ordinary native execution
and consent authority unchanged.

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

## Real-provider pre-readiness failure qualification

The actual explicit provider/native workspace/Node-host integration fixture now
imports an entrypoint that deliberately exits before listener readiness, both
with status zero and with a nonzero status. Neither exit is successful startup.
The failed one-use attempt still retains independently read desired-registration,
created-log, final-registry-record and original note-link facts, with no listener
or live observed owner. The disposable fixture separately reads the persisted
registration and a private child marker in the log to prove that native launch
was reached; production observation never reads log contents or returns that
marker, entrypoint, log path or raw child error.

Replacing the log after return cannot refresh the frozen observation, restore
admission, invoke the original guard again, repair the log or launch another child. This is
qualification of existing partial effects, not a new resource state, rollback,
complete resource outcome or restart/shutdown acceptance. The other resource and
public exact-effect/consent gaps remain in the
[staged observation inventory](#staged-observation-inventory).

## Independent runner-log target observation

After the original native effect sequence is entered, `Observation().RunnerLog`
adds one independently grounded resource fact, separate from handler success and
from prospective `Effects.RunnerLog` policy. Two bounded `Lstat` metadata reads
bracket the existing native listener probe under the original directory/leaf
continuity checks and earliest caller/original deadline. No log contents, sizes,
timestamps, paths, inode identifiers or provider errors enter the finite result.

* `original_regular_log_retained`: both reads match the original accepted regular
  log identity and mode; the captured policy was append-original.
* `accepted_created_log_present`: both reads match the exact target accepted by
  native exclusive creation after original absence, not an arbitrary new file.
* `original_log_absence_preserved`: original absence and no accepted creation are
  still observed; absence after an accepted creation is not this state.
* `unknown`: unavailable, unsafe, replaced, permission-changed or interval-drifting
  log evidence. **Log-only uncertainty does not erase registration/listener facts.**

Each log metadata read now independently brackets its leaf lookup with the
**original immediate root and instance directory identities and modes**. An absent
leaf or a hard-linked original log under a replaced/symlinked/permission-changed
parent is unknown, even when the earlier registration capture still matched.
Unrelated directory writes remain allowed. A late log-parent failure withholds
only the log fact; earlier registration/listener captures remain separate,
non-atomic evidence. These checks cover the immediate native root/instance, not
all ancestors, aliases or changes restored between reads.

Regular-file growth is allowed; metadata is not contents, append success, byte
attribution, loaded code or completed startup. External writers/hard-link aliases
and changes restored between reads are not excluded. These point-in-time facts
are not a reservation, rollback or permission to replay. Preview, pre-native
refusal and cancellation/expiry do not gain observations. Shared observation
inspection is immutable and performs no I/O. Invalid/private enums are withheld.

The strict staged `runner_log` member is required, including explicit unknown;
missing/null/duplicate/folded/private members and policy-inconsistent claims
refuse. Log facts can survive a native error without rewriting handler status.
This adds no public startup routing, consent authority, schema/capability or
persisted-format change. Complete exact-effect consent and other independently
grounded per-resource outcomes remain required; restart remains separate.

## Native shared-directory observation

After entering the original native effect sequence, `Observation().SharedDirectory`
may report `private_directory_pair_present`. This is independently observed
metadata at the captured `ensure_private` target, not execution success or
attribution: an externally created pair can produce the same fact after a native
error. Prospective shared-directory policy alone never proves this outcome.

Two bounded metadata observations bracket the existing native listener probe.
Each uses only `Lstat` on the immediate parent, child and parent again: both must
be real directories with permission bits 0700, and their identities and modes
must remain stable across the probe. No listing, content read, symlink following
at either target, creation, chmod or repair occurs. Unrelated parent writes and
child-content changes do not invalidate this metadata-only fact.

Missing/known-none policy, missing paths, unsafe types, symlinks, permission drift
or replacement leave this field `unknown`, independently of registration,
listener and runner-log facts. These reads share the earliest original/caller
deadline and cooperative five-second observation budget; cancellation/expiry
withholds the whole observation. Before execution or after denied approval,
no resource fact is inferred. Inspection remains immutable and performs no I/O;
native error and consumed one-use admission are not rewritten.

This verifies only the immediate pair, not all ancestors, OS ownership, contents,
sandbox mounts/access, native creation, restored-between-reads changes or future
stability. It is not an atomic snapshot, reservation, rollback or safe-retry grant.
Only the finite state is retained, never paths, identities or native errors.

The private staged response now carries this finite fact as required
`observation.shared_directory`, including explicit `unknown`. The adapter retains
only the two native finite states under the existing execution-time checks;
private or unsupported enum strings withhold provider observations rather than leaking
payloads or triggering another read. The pure projector performs no I/O.
`private_directory_pair_present` is valid only with original `ensure_private`
effect policy. Unknown policy, handler success or captured counts cannot invent it.
Missing/null/duplicate/escaped-duplicate/folded/private members and inconsistent
policy claims refuse in the strict client. A native error can coexist with this
resource fact without becoming successful startup or restoring retry authority.

This extends only the version-matched staged contract, not public startup routing,
schema 44, capability, persisted-format or consent. No compatibility fallback or
new inspection endpoint. Public effect disclosure, fresh exact-effect consent
and other resource outcomes remain unfinished; restart/shutdown and
partial-failure handling remain separate.

## Native final registry-record observation

After entering the original native effect sequence, `Observation().Registry`
may report `planned_final_registry_record_present`. Two independently read
normalized target records must match the original planned final `after_setup`
checkpoint. This is record equality, not proof that the native writer reached
that checkpoint, setup ran, or any worktree, note, mount, sandbox or port exists.
An externally written record, or an already-equal original record, can produce
this fact even after a native error. Handler status and one-use admission remain
separate; there is no attribution, rollback or safe-retry permission.

The required `AgentWorkspaceStartPlan.ObserveRegistry` capability keeps concrete
registry acquisition and schema validation inside the native workspace provider.
Core lifecycle code receives only opaque transient metadata snapshots, compares
them without I/O across its existing probe, then discards them. These snapshots
serialize as `{}`; they retain no paths, records, callbacks or errors and cannot
be restored by decoding. Unattempted, busy or expired native plans return unknown.
Consumed admission alone is insufficient: the original native effect sequence
must have been entered after its pre-effect refusal checks and returned before
registry reads become eligible. In-flight execution, pre-effect refusals, panic,
cancellation and expiry withhold eligibility even with a fresh observation context.
This observation-only marker changes no native admission or execution behavior;
a returned native error can still leave independently matching final-record evidence.
There is no optional legacy provider fallback.

Each read reuses `workspacegroup.DiagnosticLoad`: at most 1 MiB and 1,024 records,
shared native schema/normalization, no-follow/nonblocking root and registry-file
acquisition. It does not create roots or coordination files, acquire native
registry locks, repair data or read the resources described by the record.
The immediate root and regular file are checked before/after each read and
across the existing listener probe. Identity/mode changes, or registry-file
size/mtime changes, withhold this field. Unrelated root-directory writes are
allowed; a concurrent whole-registry rewrite conservatively withholds the fact,
even when another record was the only change.

Unknown policy, missing/unsafe/oversized/unsupported registry data, absent or
different target records, non-final checkpoints and observed drift stay unknown,
independently of registration/listener/log/shared-directory evidence. The two
reads share the original/caller deadline and cooperative five-second observation
budget; cancellation/expiry withholds all observations. Before execution or after
denied approval, no registry fact is inferred. Inspection is immutable and
performs no I/O. Only the finite state is retained: no record, path, selector,
metadata identity, digest or provider error escapes.

This compares known normalized native fields, not unknown JSON extensions,
raw bytes or formatting. It is not ownership, complete ancestor identity, atomic
filesystem state, detection of changes restored between reads, future freshness
or proof that a declared resource is usable. Other records are not disclosed.

The private staged response carries this finite fact as required
`observation.registry`, either `unknown` or `planned_final_registry_record_present`.
The adapter retains only the two native finite states under the existing
execution-time checks. Unsupported/private provider values withhold provider
observations, never leak payloads or trigger another read. The pure projector
performs no I/O. Handler failure and runner/log/shared-directory uncertainty do
not erase matching final-record evidence; equality never rewrites handler failure
as successful startup or restores consumed admission.

Missing/null/duplicate/escaped-duplicate/folded/private registry members and
unsupported/type-invalid values refuse in the strict client. Preview and
cancellation cannot claim observed equality; a validated prospective write count
cannot invent a registry outcome. Paths, records, hashes, identities and provider
errors remain private. The staged fact does not prove that the declared resources
exist, that setup completed or that the native writer caused the match.

This extends only the version-matched staged contract, not public startup routing,
schema 44, public capabilities, persisted formats, ordinary executor or consent
authority. No compatibility fallback or new inspection endpoint. Public
startup-effect disclosure/fresh private-effect approval and other resource
outcomes remain unfinished; restart/shutdown and partial-failure handling remain
separate.

## Independent listener-directory observation

After entering the original native effect sequence, `Observation().ListenerDirectory`
may report `listener_directory_present`. Two metadata-only observations bracket
the existing listener probe. Each uses `Lstat` on the declared `ListenerSocket`'s
immediate directory and its parent, with a second parent check around the child
lookup. Both complete observations must retain identity and mode. No directory
contents, paths, permissions, identities or provider errors enter the finite result.

This independently verifies a real directory pair at that declared target, **not
native creation attribution**, private permissions, listener creation/readiness,
all-ancestor identity or future stability. Existing non-private permissions are
allowed: native `socket.EnsureDir` retains them. An externally created directory
can match. Symlinks at either immediate target, missing/non-directory targets,
replacement or mode drift leave only this fact unknown. Unrelated directory writes
remain allowed. This cannot detect aliases, symlinks above the checked pair or
changes restored between reads. No listing, content reads, mkdir, chmod or repair
is introduced; unsafe/unknown never becomes absence or safe-retry permission.

Directory evidence can survive native handler failure or independent runner/log
uncertainty without changing handler status. Preview, denied approval and
pre-native refusal gain no observations; cancellation/expiry withholds them.
Inspection of a completed plan is immutable and performs no I/O or replay.

The version-matched private staged adapter, pure projector and strict client retain
required `observation.listener_directory`, either explicit `unknown` or
`listener_directory_present`. Unsupported/private provider values withhold all
provider observations; malformed wire evidence refuses without echoing private
values. Missing/null/duplicate/escaped-duplicate/folded/type-invalid members refuse.
The original preview still binds the apply response across all three scopes.
Prospective preparation is not observed directory presence. The staged contract
is not public routing or consent: schema 44, `runtime_controls:false`, persisted
formats and ordinary execution remain unchanged. No compatibility fallback,
automatic retry or rollback is added. Exact public effect disclosure, fresh private
effect approval and remaining independent resource outcomes stay unfinished;
restart/shutdown and partial-failure acceptance remain separate.

## Independent note-link graph observation

After entering the original native effect sequence, `Observation().NoteLink` may
report `planned_note_link_and_regular_target_present`. This independently checks
the original declared `notes.md` symlink and its regular canonical target using
only `Lstat` and `Readlink`, never note contents, a note-author call or link repair.
Link bytes must exactly equal the original absolute canonical note path. Unlike
native `ensureNoteLink`'s lexical-clean comparison, observation refuses even
normalized-equivalent link spellings: an intermediate symlink followed by `..`
can resolve to a different file despite lexical equality. A relative link is not
that relation. Native retention/repair semantics remain unchanged; unknown is
conservative, not proof that the link is broken.

Each observation brackets the link relation and leaf metadata with real immediate
workspace-anchor and canonical-note-parent directory snapshots. Leaves are checked
again before the final directory checks. Two complete observations must retain
all four identities and modes across the existing listener probe. Missing,
occupied, wrong-target, symlinked canonical-file/immediate-directory or drifting
evidence leaves only the note-link fact unknown. A FIFO is never opened. Known
none/missing policy supplies no resource fact. Retain does not repair a missing
link, and an externally created matching link can supply the same metadata fact.

This is **link-graph presence, not note identity**: no linking-key/title/content,
authorship, native creation attribution, ownership, readability or sandbox access
is attested. In-place body/size/mtime changes are allowed; contents are never read.
Aliases, ancestors above the two immediate directories and changes restored
between reads are not excluded. These point-in-time observations are not an
atomic snapshot, reservation, rollback or safe-retry permission.

Independent note-link evidence can survive native handler failure or runner/log
uncertainty without changing handler status. Preview, denied approval and
pre-native refusal gain no observations; cancellation/expiry withholds them.
Completed-plan inspection is immutable and performs no I/O or replay.

The private staged adapter, pure projector and strict original-preview-bound
client retain required `observation.note_link`: explicit `unknown` or
`planned_note_link_and_regular_target_present`. A non-unknown fact requires
original retain/attach/create-attach policy, not known none. Unsupported/private
provider values withhold provider observations. Missing/null/duplicate/
escaped-duplicate/folded/type-invalid members refuse without echoing private data.
Paths, link bytes, linking keys, titles, identities and provider errors stay
private. All three scopes preserve handler status and original-preview binding.

No ordinary native authoring/link/retention behavior, public startup routing,
schema 44, `runtime_controls:false`, persisted format or consent authority changes.
No compatibility fallback or new endpoint is introduced. Public exact-effect
disclosure/fresh private-effect approval, remaining independent resource outcomes
and separate restart/shutdown/partial-failure acceptance remain incomplete.

## Staged finite effect summary

`DiagnosticAgentStart.Effects` now summarizes validated original private policy
without serializing it. This is **not complete effect disclosure or consent**:
same-count command replacements, different private paths/arguments/records and
other same-category effects may have identical summaries. No digest or summary
is an executor, a substitute for exact-effect review or verified resource outcomes.

This extends only the strict staged startup response and its pure private daemon
projector. Public startup routing, CLI/Pi advertisement and existing public
schema 44 transport remain unchanged; `runtime_controls:false` stays explicit.
It is not a new inspection endpoint. Enabling startup still requires a coordinated
version-matched public contract and actual fresh exact-target private-effect
approval, not a routing flip or implicit approval of these counts.

Every field is required and bounded; zero/missing policy is not known none. The
projector checks each original private snapshot against the same runner workspace
before summarizing. Missing/mismatched policy refuses without I/O, native execution,
or consuming/replacing retained admission. Local no-sandbox lists and explicitly
validated empty sandbox policies retain their native distinct absence rules.
Client decoding rejects missing/null, duplicate, folded and unknown nested fields;
apply replies must retain the exact original summary, independently of handler and
observation changes. These checks do not attest hidden selectors or user consent.

| Field | Prospective category/count only; exact selectors remain private |
| --- | --- |
| `Evidence` | `captured_native_effect_categories_not_consent`, not live state. |
| `WorkspaceMode` | Original local or sbx execution policy. |
| `SetupLocation` | Known none, host or sandbox; no command/source/directory text. |
| `SetupMembers` | Members with unscheduled commands, not all workspace members. |
| `SetupCommands` | Ordered command count, not command identity or execution. |
| `Sandbox` | None, retain, resume, create or recreate; recreate can interrupt work. |
| `ReadinessArguments` | Original optional argv count, including empty arguments; not observed readiness. |
| `Note` | None, retain, attach or create_attach, not title/link/path or note outcome. |
| `SharedDirectory` | None or ensure_private mode 0700 policy, not creation or chmod success. |
| `RegistryWrites` | Conditional original checkpoint-write count, not records or completed writes. |
| `Worktrees` | Original EnsureWorktree request count, not branch/ref/copy-file authority. |
| `ReadOnlyMounts` | Read-only same-path binding count, not observed filesystem access. |
| `WritableMounts` | Writable same-path binding count, including the sandbox primary mount. |
| `DesiredPorts` | Desired localhost TCP IPv4 pair count, not all mutations or exposure. |
| `PortPublications` | Original ordered publish-command count, not successful publications. |
| `PortUnpublications` | Original removal-command count; targets all address bindings per selector. |
| `RunnerRuntime` | Explicit override or supplied materialize-or-reuse policy, not cache presence/code. |
| `RunnerLog` | Append original or exclusive-create policy, not log contents or observed creation. |
| `DesiredRegistration` | Replace with Desired=true even when already true; unknown extensions may be lost. |
| `ListenerDirectory` | Recursive mode 0700 parent preparation; existing permissions/symlinks retained. |

Counts are at most 4,096 per original collection; mount and port-change totals
share that bound. Setup known-none requires zero members/commands; a nonempty
location requires at least one member and one command per counted member.
Registry policy has at least its two native fixed checkpoints. Local policy
cannot advertise sandbox setup/readiness/shared-directory/mount/port effects;
sandbox policy requires the original writable primary mount. Unknown enum values
never become free-form public strings. All outcomes remain independently grounded
or unknown; no native, persisted-format, admission, replay or rollback changes.

## Independent planned worktree-directory observation

The staged lifecycle observation can retain `planned_worktree_directories_present`
for the real anchor and **every original EnsureWorktree destination** in its
immutable worktree preview. This is only directory metadata, not Git checkout,
registration, branch/base, repository identity, copied-file contents, setup,
ownership, creation attribution, sandbox access or completed startup. Even plain
empty directories with nonexistent repositories can satisfy this deliberately
weaker fact. Existing checkout and desired branch capture facts are not outcomes.

Two complete observations bracket the existing listener probe. Each uses `Lstat`
on the original anchor, every direct-child destination, then the anchor again.
The anchor and all destinations must be real directories, with matching identities
and modes across both reads. No special permission mode is inferred or required;
preexisting modes are retained. The immutable validated preview bounds the count
and requires canonical direct-child paths. No Git commands, directory listing,
file opening, content reads, fallback selectors, creation or repair are performed.
A FIFO is never opened, including an unrelated FIFO inside a directory. Metadata
reads check the existing bounded observation context; this is not a guarantee of
interrupting a blocked kernel filesystem call.

Unknown/invalid policy, known empty, any missing/non-directory/symlink target or
identity/mode drift leaves only this fact unknown, never absence, failed startup,
rollback, skipped effects or safe retry. An externally created directory can
satisfy the fact if already stable before observation; handler success cannot.
Contents and directory size/mtime changes do not erase metadata evidence. The
observations do not pin ancestors above the anchor, detect changes restored
between reads or provide an atomic snapshot, future freshness or reservation.
Other independently grounded registration/runner/log/resource facts survive a
worktree-directory-only failure. Runner uncertainty does not erase directory
metadata. Native handler failure can retain complete independently observed
directory evidence; one missing target cannot be hidden by another present target.
Denied approval and cancellation/expiry retain no observation. Inspection of the
retained observation is immutable and performs no I/O or replay.

The finite staged `observation.worktree_directories` field is mandatory:
`unknown`, or `planned_worktree_directories_present` only with a nonzero original
worktree effect count. Unsupported/private values are rejected without echoing
selectors or filesystem metadata. Missing/null/duplicate/escaped-duplicate/folded/
type-invalid keys are refused by the strict nested client decoder. Original-preview
binding accepts this independently read fact after success or native error without
changing the captured count, target, effects or one-use authority. All three scopes
retain the same privacy boundary.

This version-matched schema 44 extension changes the staged response only: no
public startup routing, `runtime_controls:false`, persisted format, execution or
consent authority changes. Public exact-effect disclosure/fresh private-effect
approval, remaining independent resource outcomes and separate restart/shutdown/
partial-failure acceptance remain incomplete. Native EnsureWorktree semantics and
its Git/copy/setup safeguards are unchanged.

## Unambiguous native SBX listing rows

The shared native SBX array decoder now refuses repeated row-level object
members before typed decoding or Windows path normalization can discard them.
This includes JSON-escaped equivalents and case-insensitive Unicode aliases
recognized by Go's struct decoder. A row cannot hide a different name, lifetime,
status, mount/workspace list or port exposure behind a later member. Ambiguity
in an unrelated row also makes the complete listing unavailable, not proof of
presence or absence. Duplicate-member errors contain no private keys or values.

Unique unknown extension members remain supported; opaque nested extension
contents are not new evidence. This narrows accepted provider responses, not
startup authority: capture/admission refuse unavailable evidence and a post-attempt
runtime observation stays unknown. No mutation, provider fallback, fresh admission,
public field, schema or persisted-format change is introduced. Existing limits on
point-in-time identity, ownership, readiness and all other outcomes still apply.

## Original retained/resumed sandbox runtime observation

After the original native effect sequence returns, two independent complete
identity-bound native listings bracket the existing listener probe. Only the
original captured retain/resume lifetime may produce
`observation.sandbox_runtime = original_sandbox_lifetime_running`; a reusable name
or newly observed replacement ID is not a baseline. Each provider read shares the
earliest original/caller deadline and a cooperative two-second cap, within the
existing five-second observation budget. No start, resume, stop, removal, repair,
setup, secret or policy command is dispatched by observation.

Pre-effect, in-flight, panic, cancelled/expired, busy and missing native evidence
remain unknown. The native-return gate, not consumed admission alone, is required.
Missing, stopped, renamed, duplicate, malformed or replaced lifetimes cannot prove
this fact. Create/recreate, local/no-sandbox and invalid policies remain unknown,
not absence. Uncertainty leaves other independently grounded fields intact;
cancellation/expiry withholds the whole observation. Native handler failure can
retain a fact without becoming success or permitting replay. Inspection of the
retained observation is immutable and performs no I/O.

The observed running original lifetime is not creation or resume attribution,
runtime ownership, unchanged contents, mounts, ports, application readiness or
completed work. Provider output is untrusted point-in-time evidence, not an atomic
snapshot, continuously fresh reservation or detection of changes restored between
reads. Private runtime names, IDs, provider payloads and errors never enter the
finite field. Strict staged validation requires the member, including `unknown`,
and binds positive vocabulary to original sbx retain/resume policy. Unsupported,
missing/null/duplicate/escaped-duplicate/folded/type-invalid values refuse.

This extends only the staged response vocabulary, not public startup routing,
fresh private-effect approval or consent authority. Schema 44, `runtime_controls:false`,
persisted formats and ordinary native preparation remain unchanged. Remaining
independent Git/setup/create/recreate/mount/port outcomes, exact public effects,
and separate restart/shutdown/partial-failure acceptance are still incomplete.

## Real-Git partial-copy failure qualification

The retained native workspace fixture now independently exercises an ordered
second-file copy failure after a first copy has actually succeeded. Real Git
planning, branch/worktree creation and successful cleanup run through the native
executor. A separate case injects only cleanup-command failure; another reuses an
existing checkout. The fixture independently reads Git refs/registrations, copied
files, ownership intent and registry bytes rather than treating a returned error,
prospective count or directory presence as the resource outcome.

New-checkout cleanup success removes that worktree but leaves its accepted branch;
cleanup failure can retain the checkout and first copied file. An existing checkout
is not removed: its first previously absent file can already have been copied
when the second copy fails, while unrelated existing local contents are retained. These failures publish no successful member checkpoint,
run no setup and never reach the startup continuation. The consumed capture cannot
repeat creation/copy/cleanup or overwrite later external contents on replay.

This qualifies existing partial effects, not a transaction, new rollback guarantee,
public Git/copy outcome, or permission to retry. Production worktree observation
remains directory metadata only. No native copy/cleanup semantics, consent,
startup routing, schema 44 or persisted format changes; complete independent
resource outcomes and restart/shutdown acceptance remain unfinished.

## Real-shell setup partial-failure qualification

The retained native workspace fixture now runs actual ordered local shell setup,
not an intercepted successful-command result. A later command writes its own
marker before exiting nonzero, after an earlier command has completed. Another
case reaches that failure in a later member after the first member's setup has
succeeded. A third completes all setup, then refuses in the trusted continuation
while original native bundle admission is still held. Only that continuation
error is injected; shell, Git, worktree and registry execution are native.

Independent file and registry reads distinguish dispatch from actual partial
effects. A failing command can leave its own writes as well as earlier writes;
subsequent commands and startup continuation are withheld. The final registry
checkpoint follows the whole setup loop: a later member failure leaves even an
earlier successful member's `SetupScheduled` flag false in the persisted record.
A continuation failure instead retains the final scheduled record, without
becoming successful startup. Neither state rolls back shell effects or rewrites
the original workspace ownership intent. A consumed capture cannot rerun setup,
restore continuation or overwrite later external contents.

This qualifies existing nontransactional behavior, not independent production
setup-outcome evidence, per-command history, rollback or safe-retry permission.
Registry equality is still only registry evidence; arbitrary shell commands can
have effects outside these disposable fixture markers. Exact public effect
approval and remaining resource/restart/shutdown acceptance stay incomplete.
Production execution, deadlines, schema 44, `runtime_controls:false`, consent and
persisted formats are unchanged.
