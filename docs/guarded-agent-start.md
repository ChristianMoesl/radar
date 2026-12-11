# Guarded agent startup admission

Diagnostic start/restart remains unsupported (`runtime_controls:false`, schema44).
A resource PlanID is freshness, never approval or retained startup authority.
Ordinary native agent add/start/restart and supervision keep their existing path.

## Retained native workspace prerequisite

`PrepareAgentWorkspaceStart` is an in-process prerequisite for a future typed
agent-start adapter, **not an enabled agent/runtime control**. It supports only an
existing agent-owned registered workspace, not initial creation or explicit
bindings. Capture accepts no client plan ID, prepared note or completion selector.
It retains one full original private native preparation plan/request, immutable
options and original ownership-intent bytes' hash and leaf/parent identities.
Capture does not provision, resume or run a startup continuation, and holds no
workspace bundle lease after returning. Ordinary native metadata locks can be used.

Apply consumes the shared admission before cancellation, expiry, busy or drift
refusals. Its original30-second monotonic expiry and caller deadline bound a
cooperative15-second execution cap. Capture uses a cooperative5-second bound.
Retained intent/options/full-plan evidence each has a1MiB admission budget; this
is **not a persisted schema limit** and does not change ordinary preparation or
inspection. RetainedBytes conservatively budgets private data and fixed metadata;
the eventual caller must additionally budget its own closures and authorization.
Plans serialize as `{}` and expose an immutable binding, retention data and the
private policy declarations below. No cache, client token, migration or new
persisted format is introduced.

Apply rechecks original ownership file/root/instance evidence and effective
creation options. Under existing creation/note locks it replans **only to compare
all private plan/request fields**, never to adopt a new plan from a public digest.
The original retained native plan/request goes through the existing executor,
current/desired bundle leases, final registration validation, sandbox resumption
and verification. The trusted in-process completion runs synchronously inside
that same native admission. Native/continuation failure, cancellation, late expiry
or panic never restores admission or implies rollback or safe retry. Unknown
outcomes remain unknown; success is not proof of agent readiness or completed work.

## Retained native agent startup admission

`Manager.PrepareStart` now retains one existing stopped registration, exact raw
registration/owner hashes and stable leaf/root/instance identities, absent-listener
evidence and the original trusted caller guard together with that workspace plan.
It refuses live/unknown owners and any existing listener, including an unreachable
one. Capture is effect-free; it does not invoke the guard or native executor.
Metadata is copied, retained native bytes are bounded at 16 MiB (the trusted caller
budgets its own guard graph), and `StartPlan` serializes as `{}`.

Every Execute consumes before refusal, preserving the earliest original native
expiry, caller deadline and 15-second cap. The original guard covers the entire
existing native preparation/startup sequence. There is no generic Handle replay,
public-digest authority, replacement guard or second launcher. The full retained
workspace plan runs through the shipped synchronous startup continuation. Exact
registration/owner/listener evidence is checked again before desired persistence;
after its own accepted write the native executor retains writer-owned registration
continuity and checks original owner/listener evidence immediately before launch.
A newly running peer is refused, never adopted or stopped for recovery. Accepted
resource/intent/runner effects are not rolled back, and errors, panic, cancellation
or expiry never restore retry authority. Native completion is not an independently
grounded readiness observation. Ordinary lifecycle/supervision paths are unchanged.
No persisted format, cache, public selector, migration or reset is introduced.

## Private typed provider and independent observations

`Registry.AgentStartDiagnostics` requires exactly one explicit provider, never a
first generic agent manager, stop provider or fallback. The native agent Source
retains the original `AgentStartGuard` and full `StartPlan`; capture performs no
execution or guard call. Missing or duplicate providers refuse. This private
in-process capability does not enable daemon/client/CLI/Pi startup controls.

After the original native effect sequence is entered, `Observation()` publishes
only immutable, independently read registration/listener/log/shared-directory facts, separately from
its handler error. A failed workspace preparation or launch may leave the
original registration or accepted desired intent; a later error may leave a
matching listener. None of these observations attributes effects to this attempt
or grants retry permission. Before execution, during execution, and after a
pre-native callback refusal, observations are unknown. Inspecting the shared
result performs no I/O and never restores one-use admission.

Reads share the earliest original expiry/caller deadline and a cooperative
five-second cap within the existing execution budget. They reuse bounded no-follow
registration/owner reads and native live hello/snapshot checks, never cached
snapshots or private config/token/schedule/collection checkpoints. Original root
and instance identities plus observed registration/owner/listener leaves must
remain stable across both reads and the probe. Cancellation/expiry withholds the
entire observation, even before timer notification; unsafe/replaced evidence
remains unknown. Observation failure does not rewrite the native handler result.

`matching_desired_definition` means the captured decoded definition with only
Desired=true; stable unknown private extensions are not definition fields.
`original_preserved` additionally binds the original raw registration.
`matching_listener_present` means matching native hello/snapshot, not independently
verified startup completion, loaded definition, completed work, OS peer identity
or PID incarnation. `no_listener_and_no_live_observed_owner` requires both no
listener and no live recorded owner; unsafe/unreadable/invalid owner evidence is
never silently treated as a dead process. These are bounded point-in-time reads, not
resource outcomes, an atomic snapshot, lease release or workspace/sandbox absence.
No private paths, PID, snapshot payload, registration or native errors are exposed
in these finite facts. No cache, public schema/capability or persisted format changes.

## Private daemon scope and approval admission

`prepareDiagnosticAgentStart` now retains the original explicit native provider
plan in the existing bounded per-task `cleanupPlans` machinery. Startup, stop,
removal and cleanup share supersession and the 16-plan capacity; no second cache,
serialized native authority or fabricated cleanup target is introduced. The daemon
counts the original native bytes and full private scope/request closure against
its existing 1 MiB budget, even though native admission can support more.
Failed capture/retention preserves a prior valid plan and never extends the
original native monotonic expiry.

The shared exact task/ref, registered workspace and feedback relation capture is
reused without broadening origin, feedback or installation scope. Apply consumes
before validation and requires a non-nil synchronous trusted approval callback
with the exact by-value preview. Missing/denied approval, changed targets, busy
admission, cancellation and expiry never restore authority. Approval sees no native
plan or execution callback and is not retained. The caller must actually obtain
fresh exact-target user consent; returning a PlanID is never consent. Approval
and native execution share the earliest original expiry/caller deadline and a
cooperative 15-second cap. Absolute deadline expiry is checked even before timer
notification. The original native guard rechecks scope and resource publication
AFTER approval and native reads, before entering the original startup sequence.

Native handler status and finite independently read registration/listener/log/shared-directory facts
remain separate. Unknown provider enums or stale/future observations are withheld,
not exposed as private payloads or refreshed by another read. Cancellation/expiry
withholds observations even when triggered during inspection. Once the original
callback is entered, accepted partial effects invalidate resource publication;
managed operation status records handler completion/failure, not verified startup
or resource success. Panic unwinding closes admission and records failure/pending
publication without suppressing the panic, rolling back accepted effects or
permitting replay. This private adapter has no transport/client/CLI/Pi entry point;
its trusted approval hook alone is not proof an interactive user consented.

## Retained effective repository setup policy

The original native workspace planner now retains the effective setup command
content and order for every member whose setup is not already scheduled, including
an empty policy. A public plan ID/change summary that only says "run repository
setup" does not bind those commands. Full retained-plan comparison now catches
same-count replacements and reordering before the original executor is admitted.
The private commands are included in the existing 1 MiB capture accounting; they
are never added to native/public JSON previews or default diagnostics. Exact
commands now reach only the private explicit trusted approval snapshot below.

Only retained agent startup uses the captured commands. The existing bounded
64 KiB/no-follow repository configuration reader and native decoder independently
check the effective policy at capture, before/after each setup command, and before
the startup continuation. Unavailable, changed or expired evidence refuses rather
than executing freshly loaded commands. Returned command slices are copied.
Formatting-only changes and unrelated settings are not new setup authority.
Ordinary preparation/reconciliation keeps its existing execution behavior; the
64 KiB bound belongs to this private policy admission, not a persisted format.
Other native planning/configuration reads retain their existing behavior and
cooperative deadlines.

An earlier original command or resource effect may already have run before a
later policy refusal. Completion/startup is then withheld without rollback or
restoring one-use admission. These point-in-time checks are not a filesystem
reservation, restored-change detection, or attestation of executables/scripts
referenced by a captured shell command. Captured setup is not user consent, a
complete public effect disclosure, or independently verified resource success.
No public startup transport/capability, new executor, cache, schema or persisted
format is introduced.

## Finite prospective setup disclosure

`SetupPreview()` projects the original retained private effective setup, never a
generic change summary or newly read repository configuration. It records the
number of members with at least one unscheduled command, total ordered command
count, and a finite none/host/sandbox execution location. Empty policies are not
counted as execution. Known `none` differs from missing evidence. The native
manager snapshots this value at capture; its `AgentStartPreview.Setup` and the
private daemon's by-value trusted approval view preserve that original snapshot.
Unknown locations, inconsistent counts and missing original commands refuse
admission; an invalid new capture cannot supersede an existing valid daemon plan.

### Original exact setup-command disclosure

The same immutable snapshot now exposes indexed by-value `Command(i)` values:
original effective shell command, execution directory and repository policy source.
The existing native executor invokes `sh -lc` with that exact string, in that
worktree directory, on the host or in the separately disclosed sandbox. Member
and command ordering are preserved, including repeated commands. Already-scheduled
setup and members with an empty policy disclose no prospective command.

`NewAgentStartSetupPreview` copies slices and all retained string backing. It
refuses count-only authority, unknown or mismatched execution locations, invalid
UTF-8, ambiguous/control-containing paths, blank/NUL/unsafe-control commands,
interleaved members or conflicting repository sources, more than4,096 commands,
commands larger than64 KiB and total retained disclosure above1 MiB before allocation
overhead. Exact multiline/tabbed shell content is preserved, never normalized or
evaluated. Conservative copied bytes join native capture, Manager and daemon
retention budgets; underreported/oversized snapshots refuse before replacement.
These are private admission limits, not persisted-format or ordinary setup changes.

Inspection performs no I/O or refresh, including after refusal, expiry or partial
effects. Indexed values and changed metadata cannot mutate retained evidence or
rebind its original location. Private command/path data is omitted from JSON;
only the existing finite counts/location serialize. No new transport or public
startup capability exposes it. Only an explicit trusted in-process approval hook
receives the exact original command content. It is still untrusted repository
content, never permission to expand the caller's authority or expose secrets.

This is disclosure, not executable/script or environment attestation, evidence
that setup ran or finished, or complete exact-target consent. Readiness commands
and other private declarations follow below. Complete public effect disclosure,
strict validation and actual fresh user approval/outcome binding still need
completion before public startup.
Original policy guards and per-command native execution remain unchanged; earlier
partial effects imply no rollback, safe retry or restored one-use admission.
There is no new executor, cache, schema or persisted format in this increment.

## Original sandbox lifetime before native admission

The original native reconciliation plan now privately retains the observed
sandbox lifetime ID, presence/absence and running/stopped state. A replacement at
the same name with identical mounts, ports and public changes is not the original
target. These private facts participate in full retained-plan comparison and byte
accounting, never public plan digests, JSON previews or approval payloads.

Capture independently rechecks that original observation after policy/metadata
reads and budgeting. Apply compares the full native plan and independently checks
the original lifetime again under native bundle admission, after registration and
environment-file preflight and before resource execution. Both reads reuse the
native identity-bound complete-list reader: missing, renamed, duplicate, invalid
or replaced lifetimes, changed state, and unavailable/expired evidence refuse.
Original absence cannot adopt a runtime that appeared at the reusable name.
Local workspaces perform no sandbox-provider I/O. Refusal consumes apply admission
and never restores it; capture never adopts a later observation as its baseline.

This binds point-in-time admission, not a runtime reservation or proof of sandbox
ownership, loaded code or OS incarnation. External actors do not share native
locks and can change state after the final check. Later native effects may still
be partial or unknown; a newly created runtime after accepted native preparation
is not independently attributed or attested by this prerequisite. Ordinary native
reconciliation/recovery and the public unsupported startup contract are unchanged.

## Still required before enabling start/restart

See [disclosure coverage](guarded-agent-start-disclosure.md) for current private
policy and the public gaps. Public transport/client approval remains required:
bind complete exact startup effects, fresh user consent and independently grounded
outcomes to the private admission. No generic Handle replay, digest-only authority,
alternate executor or automatic retry is allowed. Restart requires separate
shutdown/partial-failure handling, not an atomic composition of stop/start.
CLI/daemon/Pi startup must remain unsupported until that full authorization and
outcome contract is implemented and qualified.

See [durable agents](durable-agents.md) for the shipped native lifecycle and
[Pi diagnostics](integrations/pi-diagnostics.md) for the supported typed surface.


## Original exact sandbox target and prospective effect

The original native workspace planner captures the exact reusable sandbox name
and finite `none/retain/resume/create/recreate` prospective runtime effect.
`none` is known no sandbox for a local workspace, not absent/unknown evidence.
`retain` keeps an originally running runtime with matching planned mounts;
`resume` keeps an originally stopped lifetime. `create` means the original native
observation found no runtime. `recreate` means an originally present runtime has
incompatible mounts: replacing it interrupts processes inside that runtime.
These facts come from the private original observation and native mount decision,
not public change summaries, a digest, later configuration or a new SBX read.

`SandboxPreview()` performs no I/O or refresh. The full private plan includes the
original effect in comparison and retention accounting. Manager snapshots once,
validates against the exact original workspace mode/name and rechecks original
registration/owner evidence after metadata reads. The explicit provider carries
that same by-value snapshot to private daemon retention and trusted approval.
Unknown effects, unsafe/different names, missing evidence and inconsistent local
or sandbox modes refuse without superseding an existing valid daemon plan.
Returned copies, approval mutations, refusal and accepted partial effects cannot
change the retained original disclosure or restore one-use admission.

Only the reusable name and finite prospective effect escape this private
projection: no runtime lifetime ID, paths, commands or provider output. Native
plans and the daemon approval view still serialize as `{}`. These are not new
public protocol fields, actual user consent or independently verified effects.
A retained/resumed lifetime is not proof of ownership or a runtime reservation;
external changes after point-in-time admission can still cause partial/unknown
outcomes. The current private declarations below also cover other workspace
policy. Complete public effect disclosure and transport/client approval remain required;
schema44/`runtime_controls:false`, ordinary lifecycle and persisted formats stay
unchanged. No new cache, executor, migration or reset is introduced.


## Exact original sandbox mounts and access

`MountPreview()` exposes an immutable data-only snapshot of all original effective
same-path sandbox CLI bindings and their read-only/read-write access, not just
explicit mount changes. Capture reuses `sandboxPrimaryMounts` over the original
full native plan: the exact writable primary workspace is first, followed by the
native ordered bindings, including implicit note/shared/Git directories, ancestor
mounts and more-specific access overlays. Public summaries, PlanID and later
configuration are never mount authority. These are planned arguments, not proof
of actual OS access, ownership or independently verified resource outcomes.

The snapshot has no executor, native plan, provider or read callback. `Count()`
and indexed `Mount(i)` return immutable facts/by-value entries without I/O;
there is no writable slice. Constructor input slices and string backing are
copied. Snapshot equality means the same immutable data, never execution authority
or content equivalence. Its JSON representation is `{}`; exact paths are available
only through explicit private indexed inspection for trusted approval, not added
to public protocol, logs or default diagnostics. No command, env-file content,
runtime lifetime ID or private provider response is disclosed.

The empty list is valid only for a known local no-sandbox binding. Sandbox
admission requires the exact original writable primary path and safe target name.
Unknown/missing, wrong-primary, read-only-primary, duplicate/conflicting,
noncanonical, control-bearing, remapped or ambiguous mount evidence refuses;
it is never repaired or silently reinterpreted. Private construction is bounded
to 4,096 entries, 4,096 bytes per path and a 1 MiB lexical payload budget, with
conservative copied-data retention accounting added to the existing native and
daemon admission budgets. These limits do not change ordinary native mount
semantics or persisted formats. Existing native execution and full private-plan
comparison remain the only authority; there is no second cache or executor.

Manager snapshots once and revalidates original registration/owner evidence after
metadata reads. The same immutable snapshot reaches the private daemon's exact
trusted approval, with no refresh after input changes, refusal, original execution
or partial native failure. Missing/invalid/underreported evidence preserves an
existing valid daemon plan. Mutation of input/returned values or the approval
copy cannot change retained data or restore consumed admission. Local native
capture performs no sandbox-provider I/O.

This is exact mount/access disclosure inside the private prerequisite, not
complete workspace disclosure or actual fresh user consent. Other private
policies are disclosed below. Complete public effect disclosure, strict
client validation and approval/outcome binding still precede public startup.
Schema44/`runtime_controls:false`, ordinary lifecycle and storage remain unchanged.
Point-in-time admission is not a runtime/filesystem reservation; later external
drift and partial/unknown effects still imply no rollback or safe retry.


## Original desired sandbox port policy

`PortPreview()` carries the original full native desired IPv4 TCP localhost
policy (`127.0.0.1`/`tcp4`) into Manager/provider `DesiredPorts` and private daemon
trusted approval. `Count()` and indexed `Port(i)` disclose exact host/sandbox port
pairs in native normalized order, including an explicit empty sandbox policy.
`Port(i)` alone is desired policy, **not a complete list of port mutations**,
an observed exposure, binding success or user consent. The same immutable snapshot
now also carries original ordered command selectors as described below. Actual
fresh approval and independently grounded outcomes remain required for public startup.

The bounded immutable data-only snapshot copies its input slice and returns
by-value entries, with no provider/read/execution callback or writable slice.
Inspection performs no I/O or refresh after mutation, refusal, original native
execution or partial failure; equality is snapshot identity, not authority.
It serializes as `{}` and adds no public protocol fields or default diagnostics.
Missing sandbox evidence differs from an explicit empty policy; local no-sandbox
has no ports and performs no sandbox-provider I/O. Unknown mode, unsafe sandbox
name, invalid/out-of-range pairs, conflicting host ports, unsorted evidence and
more than 4,096 pairs refuse rather than normalize or repair private admission.
Copied-data bytes join existing native and daemon retention budgets; combined
mount/port underreporting refuses without superseding a prior valid daemon plan.
Manager rechecks original registration/owner evidence after all metadata reads.

The original full native plan/options comparison remains execution authority,
never public changes, PlanID, this snapshot or freshly read configuration. Tests
compare disclosed desired pairs to actual native publish arguments and cover
changed-policy refusal and accepted partial port errors without continuation or
restored retry. These checks are not a reservation: external drift after admission
can still affect native reconciliation. Ordered port commands are disclosed below.
Complete public effect disclosure, strict client validation and fresh
approval/outcome binding remain required. Schema44/`runtime_controls:false`,
ordinary native lifecycle and persisted formats are unchanged. No new executor,
cache, rollback, automatic retry or public startup control is introduced.

## Original observed port-binding admission

Retained startup now privately binds the original complete observed port rows,
including host addresses, protocols and multiplicity, not only logical port pairs
or a generic `replace` summary. Two different IPv6/UDP exposures can otherwise
have the same logical pairs, revisions and public changes. The original planner's
port read is retained with the full private plan and its byte budget; a later
metadata/provider read never becomes the original baseline. Canonical row order
ignores response reordering but preserves exact address/protocol strings.

Capture rechecks this original evidence after metadata reads; apply compares the
full private plan and independently checks again under native bundle admission,
after registration/environment preflight and before resource effects. The
name-based port read is bracketed by original lifetime checks. Changed, missing,
duplicate, conflicting, unsafe, unknown or unavailable evidence refuses without
port mutation or the startup continuation and never restores one-use admission.
Private retention accepts at most4,096 observed rows, valid unzoned IP addresses
and finite TCP/UDP protocol variants; these limits do not change ordinary native
port execution or persisted formats. Known local/no-runtime absence has an empty
actual binding set; local capture performs no sandbox-provider I/O.

Original raw exposures remain absent from public JSON, digests, approval/default
diagnostics and logs. The `DesiredPorts` snapshot contains desired IPv4 localhost
policy and the original ordered command selectors below, not verified effects or
complete workspace consent. Ordinary reconciliation keeps its existing executor. Bracketed reads
are point-in-time admission, not an atomic reservation, ownership or binding
success; external drift after admission and accepted partial effects remain
possible, without rollback or safe retry. Schema44/`runtime_controls:false` and
all remaining exact-target consent/outcome gates are unchanged.


## Original ordered native port command disclosure

The existing immutable `DesiredPorts` snapshot now includes `ChangeCount()` and
indexed by-value `Change(i)`: original ordered publish/unpublish host/sandbox port
pairs and finite protocols. Publish means IPv4 TCP localhost. Unpublish targets
ALL address bindings for that exact host/sandbox/protocol selector, not one IP.
It includes incompatible protocol/address cleanup, compatible unwanted removals
and desired publication, even when public changes only say `replace`.

Both disclosure and the shipped port executor use `plannedSandboxPortUpdates`,
the same pure native selection/order rules: sorted incompatible selectors first,
then unwanted compatible bindings, then missing desired IPv4 publications. This
is not a second planner/executor, cached command runner or authority from public
summaries/PlanID. Retain/resume projects the original full observed bindings;
create/recreate starts from empty post-runtime bindings because runtime replacement
already drops the original exposures. The separately disclosed sandbox effect
continues to describe that interruption. No new provider read occurs on inspection.

Construction copies change slices and protocol string backing. It refuses invalid,
duplicate, inconsistent or non-native ordering, unknown protocols, publication
outside the original desired policy and more than4,096 changes, as well as the
existing desired-policy bounds. Removal precedes publication. Conservative copied
bytes join the existing native/daemon budgets; an oversized/underreported capture
refuses without replacing prior valid admission. Local no-sandbox requires both
lists empty. JSON stays `{}`; explicit trusted approval sees immutable values only.
Manager/provider/daemon carry the original snapshot through denied approval,
partial native error and replay refusal without refresh or restored authority.

These are prospective command selectors, not proof of execution, actual port
exposure, ownership or fresh user consent. Original observed-binding/lifetime
admission remains required. Later external drift can still change native effects;
no reservation, rollback or safe retry is implied. Exact readiness/setup snapshots
do not complete note/worktree/branch/registry disclosure, strict public client validation or actual
fresh approval/outcome binding; these still precede public startup. Restart keeps its
separate shutdown/partial-failure design. Schema44/`runtime_controls:false` and
persisted formats remain unchanged.


## Original exact sandbox readiness invocation

`ReadinessPreview()` retains the original optional sandbox readiness invocation,
including exact ordered argv, sandbox target, execution directory and native
60-second timeout. The existing executor uses `sbx exec --workdir Path Sandbox`
followed by those arguments, without host shell evaluation. Empty arguments,
whitespace and repetitions are preserved. Known no command differs from missing
readiness evidence, for both local workspaces and unconfigured sandboxes.

The immutable private snapshot copies the slice and string backing. `Count()` and
`Arg(i)` provide indexed inspection without a writable slice. Invalid UTF-8,
blank executables, NUL/unsafe controls, unsafe or mismatched targets/directories,
more than4,096 arguments, arguments larger than64 KiB and total lexical payload
above1 MiB refuse private admission. These bounds do not change ordinary native
readiness configuration or persisted formats. Public JSON contains none of the
command, target or directory; the snapshot serializes as `{}`.

The Manager/provider and private daemon trusted approval view retain this same
original snapshot. Conservative copied bytes join combined native/Manager/daemon
retention budgets; missing, tampered, underreported or overbudget evidence refuses
without replacing an existing valid daemon plan. Inspection performs no I/O or
refresh after refusal, expiry or partial effects. Full original private plan and
option/registration admission remain authoritative; no new executor is added.

The 60-second native cap is shortened by the original startup/caller deadline
and its cooperative15-second execution cap; approval cannot extend either.
Readiness failure withholds startup completion, retains possible runtime effects
and never restores one-use admission. This discloses prospective policy, not a
readiness observation, completed effects, executable/script or environment
attestation, user consent or safe retry. Remaining note/worktree/branch/registry
effects, strict public client validation and actual fresh approval/outcome binding
are still required before public startup. Restart needs its separate shutdown and
partial-failure design. Schema44 and `runtime_controls:false` are unchanged.


## Original ordered worktree addition requests

`WorktreePreview()` carries original native `EnsureWorktree` requests, in native
addition order, through Manager/provider and explicit private trusted approval.
Each indexed `Worktree(i)` discloses its source repository, exact destination,
requested new/existing branch mode, branch and base selector, original existing
checkout observation and ordered configured copy-file names, including repeats.
Known empty differs from missing evidence and binds the original workspace anchor.
Already registered members are retained, not presented as new additions.

Existing branch mode may create a local tracking branch from origin when needed;
new mode selects its requested base. An existing checkout is an observation, not
a reservation. Native branch admission and Git/configuration revalidation still
run in the existing executor. Configured copies skip existing destinations and
missing sources, refuse nonregular sources, and do not overwrite existing files.
The disclosure is original requested policy, not frozen Git argv, immutable ref
objects, file-content attestation or independently verified creation/copy effects.
Original full private plan/options comparison remains mandatory. Late changes and
partial native effects do not authorize replay or imply complete rollback.

The snapshot copies all string backing and nested slices. Indexed returns have
detached copy-file slices; caller/provider/approval mutations cannot change the
retained original. Its paths/branches/copy policy stay outside JSON and default
diagnostics; the private snapshot serializes as `{}`. Capture and inspection
perform no new Git/configuration reads or effects. Missing/wrong-anchor snapshots,
unsafe paths/strings, duplicate destinations or repository/branch pairs, unknown
branch modes, inconsistent bases, more than4,096 additions or copy names per
addition, fields above4 KiB and total lexical payload above1 MiB refuse private
admission. Copied bytes join combined workspace/Manager/daemon retention budgets.
Underreported/overbudget evidence cannot supersede an existing valid daemon plan.
These limits are not persisted-format or ordinary worktree behavior changes.

Retained startup preserves every current member and can add missing requested
members. Unexpected removal plans refuse rather than silently omitting deletion
or turning addition disclosure into branch/worktree removal authority. Ordinary
reconciliation/removal behavior is unchanged. Tests exercise real disposable Git
worktrees and configured copies through the original native executor, changed
policy refusal and a copy failure that can leave an accepted local branch while
withholding startup completion. No second executor or public control is added.

This is not actual user consent, a filesystem/ref reservation or complete public
startup acceptance. Note/registry policies are private, not public effect disclosure.
Branch/copy freshness limitations remain explicit. Complete public effect
disclosure, strict client validation and actual fresh approval/outcome binding
still precede public startup. Restart needs its separate shutdown
and partial-failure design. Schema44/`runtime_controls:false` remains unchanged.


## Original canonical note policy

`NotePreview()` retains the original private native canonical-note policy for
Manager/provider and explicit trusted approval. Its detached `Note()` value
includes the exact target, managed `notes.md` link path, source linking identity
and retain/attach/create-and-attach effect. Create-and-attach also retains the
original prepared title for the original trusted note author; attaching an
existing note does not invoke its creation method. Known none differs from unavailable.

Retain means preserving an already registered association, not reading note
contents or repairing a missing/wrong managed link. Native retained startup does
not call the note/link executor for that case. For a pending attachment, the
original native sequence validates the note, invokes creation when requested,
ensures the managed link, then persists the association. A failed link/registry
step may leave the canonical note behind. No success, rollback or safe retry is
inferred from the original policy or native dispatch.

Capture projects only original private full-plan note facts, never generic change
summaries or newly read filesystem contents. Missing/inconsistent attachment
requests, wrong anchors, unsafe/noncanonical paths, invalid effects, inappropriate
titles, control/invalid UTF-8 and fields above 4 KiB refuse private admission.
Copied string backing joins combined workspace/Manager/daemon retention budgets.
Default diagnostics/JSON contain no note path, title, source identity or link;
the private preview serializes as `{}`. Inspection performs no new I/O, effect or
admission renewal. Native full-plan/options/ownership/lifetime checks and executor
remain unchanged, including no note author after changed intent and no replay
following denial or partial failure. Tests exercise original real note creation,
attachment and persistence through native retained startup, and partial creation
when link attachment fails, without invoking a second executor.

This is not note-content/file/link attestation, public registry disclosure,
actual user consent, verified effects or public startup acceptance. Private
registry policy is disclosed below; complete public effect disclosure, strict
validation and fresh approval/outcome binding still precede public startup;
restart requires its separate shutdown and
partial-failure design. Schema 44/`runtime_controls:false` remains unchanged.

## Original private shared-directory policy

`SharedDirectoryPreview()` retains the original recorded native shared-directory
target for Manager/provider and explicit trusted approval. Its detached
`Directory()` value contains `none` or `ensure_private`, the exact parent/child
paths and fixed `0700` permission requirement. Known none differs from missing;
an empty recorded target never invents a temporary path. Only a sandbox binding
may carry ensure-private policy. The production shared-directory identity rule
validates the canonical recorded path against the exact workspace anchor.

Ensure-private is not a claim that the directory is missing or already safe.
The native executor may create the parent and workspace child, including when
reusing a running sandbox. Existing directories must already be private `0700`
directories, not symlinks; there is no chmod, content repair or removal. A later
readiness failure can leave both directories created without completing startup.
Partial effects are not rollback or permission to replay.

Capture projects only original private plan facts, never display change summaries
or fresh filesystem observations. Inspection performs no new I/O or admission
renewal. Canonical absolute paths, valid UTF-8/control restrictions and a 4 KiB
per-path bound are enforced; copied strings join combined workspace/Manager/daemon
retention budgets. The private snapshot serializes as `{}`; default diagnostics
gain no private paths. Missing/wrong-anchor/local-effect or underreported evidence
refuses admission. Tests cover native creation/reuse, permission/symlink/file
refusal, changed registry policy, partial readiness failure, denied approval and
no replay. Native executor, full-plan/options/ownership/lifetime safeguards and
original deadlines are unchanged.

This is original policy, not filesystem/content/permission attestation, public
registry disclosure, actual user consent or verified effects. Private registry
policy is disclosed below. Complete public effect disclosure, strict validation
and fresh approval/outcome binding still precede public startup; restart requires
separate shutdown/partial-failure design.
Schema 44/`runtime_controls:false` remains unchanged.

## Retained startup registry checkpoints

Retained native preparation conditionally persists an added note association,
then each successful worktree addition, then the desired full registration before
runtime reconciliation, and finally the full registration with setup markers.
Each is a separate native write, not one transaction. A later failure may leave
earlier resource and registry effects; it never completes startup or restores
the consumed plan for replay.

For retained startup only, each checkpoint compares the complete expected target
registration and performs its existing mutation under the same native registry
update lock. The initial expectation is a detached, normalized original record;
only a successfully persisted own write advances it. This prevents a final
full-record write from overwriting setup/runtime-time target edits or recreating
a concurrently removed registration. Note/member checkpoints also refuse target
drift. Independent registrations remain editable and preserved. Failed saves do
not adopt unpersisted progress; cancellation/absolute expiry refuses admission.
Ordinary reconciliation keeps its existing writer and behavior.

Tests reproduce the former overwrite with real native setup, then verify changed
session/member/removal preservation, runtime/note checkpoint conflicts, successful
own progress, failed-save accounting, cancellation and no replay. Checks occur at
registry checkpoints, not continuously between all resource effects. This is not
a filesystem reservation, restored-change detector, rollback, public registry-content
approval disclosure or independent resource outcome. Complete public effect
disclosure, strict validation and actual fresh approval/outcome binding still
precede public startup. No transport, capability/schema or persisted
format changes; `runtime_controls:false` remains unchanged.

## Original private registry write policy

`RegistryPreview()` carries the original native registry file target and workspace
identity, the complete normalized original target record, and ordered conditional
checkpoint records through native capture, Manager/provider and explicit trusted
approval. `Target()` and indexed `Write()` return detached private values. Records
are canonical native JSON data, including the recorded session, note/source links,
tmux/model/thinking policy, sandbox recipe and member setup markers. They are not
whole-registry contents, raw file bytes, executable callbacks or fresh observations.
Core checks bounded object identity; concrete schema/ownership validation stays
inside the native workspace provider, preserving the architecture boundary.

The original order is an optional note association after attachment, each worktree
addition in native order, the full desired record before runtime reconciliation,
and the full record after successful setup with member markers set. Even empty
setup commands mark prepared members. The projection reuses native in-memory
note/member mutators and normalization, never filesystem writes or display changes.
Actual native setup/addition tests compare persisted records with this policy;
a later setup refusal leaves the earlier checkpoint, not the planned final record.
Existing compare-and-write target-drift protection and ordinary executors remain
unchanged. Writes are separate, not a transaction, rollback or safe retry promise.
The native writer still owns its lock, temporary-file/rename and complete registry
save; unrelated records' payloads are not disclosed or frozen by this target view.

Zero is unavailable, not known empty: every retained preparation has the two full
record checkpoints. Wrong target/binding, unsupported checkpoint order, unexpected
removals and malformed/oversized evidence refuse private admission. Copied records
are bounded to 1 MiB combined with allocation overhead, canonical target paths to
4 KiB and at most 4,096 checkpoints. Conservative bytes join combined native,
Manager and daemon retention accounting. Inspection performs no I/O, effects,
deadline renewal or replay. JSON/default diagnostics gain no private registry
target or record contents; the immutable capability serializes as `{}`. Missing,
wrong-binding and underreported evidence cannot replace valid retained admission.

This is original target policy disclosure, not record/file-content attestation,
continuous resource-drift protection, actual fresh user consent or independently
grounded resource outcomes. Strict public validation and fresh approval/outcome
binding remain before public startup; restart requires separate shutdown and
partial-failure design. No transport, capability/schema or persisted-format change;
schema 44/`runtime_controls:false` remains unchanged.

## Finite startup response contract and strict client boundary

`DiagnosticAgentStart` defines only bounded public identity, capture/dispatch/
handler facts and finite independently read registration/listener/log/shared-directory/registry facts.
It is not the private effect-policy approval view. A pure private daemon projector
checks this contract without I/O, native execution or retained admission changes;
no public daemon dispatcher calls it. Startup/restart remain unsupported and
`runtime_controls:false` stays false. CLI/Pi startup and actual fresh interactive
effect approval/outcome binding are not enabled by this contract.

The startup client path previously fell through the generic response decoder,
accepting arbitrary success envelopes and private `agent_result` payloads even
though the daemon rejects startup. Regressions reproduce this client-side defect.
It now uses the existing complete-projection decoder with a 36 KiB frame limit,
unique canonical keys, unknown-field rejection, bounded nesting and lossless typed
shape checking. Missing/null fields, escaped duplicates, folded keys, private
siblings, trailing frames and overclaimed outcomes fail closed without echoing
peer payloads. Valid refusal errors are sanitized, not returned verbatim.

The 32 KiB finite projection binds schema, exact agent/task-record selector,
scope/workspace identities, mode, original plan identity/expiry and safe revision.
Running-before must be false. Preview cannot claim dispatch, an operation, pending
refresh or observed outcomes. Apply requires entered-native-callback evidence,
pending recollection and an operation identity, separately from handler status.
Finite observations permit matching desired definition/original preservation and
matching listener/no-listener-plus-no-live-observed-owner, never resource success.
Unknown is explicit; cancellation withholds observations. Canonical bounded times
and exact limitations are validated. Private paths, commands, full registry and
sandbox recipes, native errors and ownership/checkpoint payloads remain withheld.

Socket tests bind replies to the exact original request and exercise a single
lost-reply attempt without reconnect, fallback or automatic replay. This response
infrastructure does not bypass unsupported daemon routing, provide user consent,
attest loaded code/completed startup, or independently prove resource outcomes.
Original native execution/admission and persisted formats are unchanged; schema
44 remains version-matched. Fresh effect approval and trustworthy outcome binding
still precede public startup; restart requires separate partial-failure design.

## Shared canonical startup request admission

The finite response contract above does not by itself validate every outgoing
request field. An additional regression reproduced malformed scope/feedback paths
and mixed RPC envelopes reaching a socket peer before validation. A peer could
reply successfully even though the real public daemon still rejects startup.

`ValidDiagnosticAgentStartRequest` now supplies one pure complete-shape gate to
both the outgoing client and private daemon startup adapter. Before any socket
I/O, the client requires only the exact typed maintenance envelope; it rejects
mixed generic-agent/task/selectors rather than sending them to a peer. Invalid
requests return a fixed error stating no request was sent, without echoing paths
or payloads. Reply validation, bounded framing and lost-reply no-replay behavior
remain separate and unchanged.

The shared gate requires the current schema, exact startup operation and bounded
agent/task selectors, valid UTF-8/control-free bounded text, canonical absolute
feedback and scoped workspace paths, and an exact mode/plan pairing. Feedback
scope must select its feedback path; installation forbids a workspace selector.
Preview forbids a plan ID, while apply requires a canonical lower-case 64-hex ID.
The private adapter uses this same rule directly, not a converted recreation
request. Rejected preview requests preserve the prior plan without native capture,
resource publication or desired-state effects.

This is lexical request validation, not registered-path attestation: canonical
syntax proves neither existence nor ownership. Native registration/current task
and agent-reference capture, original admission/expiry/drift checks and fresh
approval remain necessary. Finite replies validate their representable identity
fields; they do not echo private request paths or independently prove which path
a peer resolved. No filesystem reads, new planner/executor, consent authority,
public daemon/CLI/Pi startup routing, schema or persisted-format change is added.

## Original preview binding at the client apply boundary

Generic maintenance/RPC startup apply now refuses before socket I/O: a PlanID
alone is insufficient. `ApplyDiagnosticAgentStart` is the single typed client
apply path. It requires the complete original valid unexpired preview matching
the exact canonical request and plan, not an apply result or a freshly fabricated
digest-only disclosure. This is finite response binding, not native authority,
private effect disclosure or fresh user consent. Public daemon/CLI/Pi startup
remains unsupported; the helper does not enable a dispatcher or approval UI.

Before sending, it validates the original preview and copies its limitations.
The socket deadline cannot extend the original expiry, even for an omitted or
negative caller timeout, and an expired preview never authorizes a write. The
normal bounded complete-shape decoder and exact-request checks still run first.
Apply then requires every immutable capture field to equal that original preview:
record and task identities, agent, scope, workspace identities, evidence, plan,
exact expiry, revision, desired/running-before and limitations. A numeric task
selector cannot excuse a different record; a record selector cannot excuse a
different task. Only finite mode, dispatch, handler, operation, refresh-pending and
independent-observation fields may change, and their existing contract still
applies. Comparing a late reply does not refresh or re-admit an expired preview.

Handler failure/cancellation and independently read registration/listener facts
remain separate; unknown observations never become success. Refusal errors stay
sanitized. Changed capture, partial writes, missing replies and timeouts withhold
success and warn against replay. There is no reconnect, replan, fallback or
automatic retry. Native one-use admission remains the only execution authority;
this client helper is not another cache or retained native plan.

The finite original does not carry private request paths or complete setup,
mount, note, registry or other effect policy. Equality is not registered-path,
peer identity or resource-outcome attestation, nor proof that a caller retained
an authentic preview or obtained fresh approval. The complete private admission,
actual fresh exact-target effect consent and independently grounded resource
outcomes still precede public startup. Restart still needs separate shutdown and
partial-failure design. Native executors, schema44/`runtime_controls:false` and
persisted formats are unchanged.

## Original runner configuration admission

Retained native startup now binds the original existing `config.json` leaf,
not only its surrounding registration/workspace/owner evidence. Previously,
changed bytes, same-byte replacement or permission drift could reach the trusted
startup guard with the original registration intact. The original shipped runner
reads this private configuration when it starts; registration equality alone is
not sufficient configuration freshness.

Capture reuses the bounded no-follow/nonblocking native checkpoint reader,
including stable immediate root/instance directories and regular-leaf checks.
Missing, symlink, FIFO, directory, oversized or unavailable config refuses without
native workspace execution or desired-state changes. Only original leaf identity,
metadata and a SHA256 hash are retained; private contents are temporary read
buffers, not stored in plans, previews, JSON, logs or approval payloads. The
existing 1 MiB diagnostic read bound applies to this private admission, not to the
persisted configuration format or ordinary native loaders. Fixed native capture
overhead covers this additional hash/identity metadata.

Original config checks bracket native owner reads during capture and every
retained admission check. They run before/after the original trusted guard,
before the retained workspace plan and its startup completion, and at the final
native pre-launch owner check after desired persistence and log preparation.
Changed bytes refuse even with restored size/mtime; same-byte replacement,
metadata drift and formatting-only changes also refuse rather than adopting a
new baseline. Unrelated directory writes remain allowed. Refusal consumes apply
admission; accepted workspace effects or desired intent are not rolled back and
never restore retry authority. Ordinary native lifecycle/execution is unchanged.

The immutable post-attempt registration/listener observation still performs no
config, token or checkpoint-content reads and never claims loaded configuration.
See [log target facts](guarded-agent-start-disclosure.md#independent-runner-log-target-observation).
This is point-in-time admission, not an atomic filesystem reservation, detection
of restored changes, executable/script/environment attestation, complete effect
disclosure, actual fresh user consent or an independently grounded resource
outcome. Changes after the final check remain possible. Public daemon/CLI/Pi
startup stays unsupported; schema44/`runtime_controls:false`, native executors
and persisted formats remain unchanged. Actual fresh exact-target effect consent
and independently grounded resource evidence still precede public startup;
restart retains its separate shutdown/partial-failure design.

## Original native launcher selection admission

Retained startup now binds the original resolved Node path and exact
`RADAR_AGENT_HOST` override selector. Previously, a changed host override, adding
or removing the override, or resolving a different Node path could reach the
trusted startup guard with unchanged registration, configuration and workspace
evidence. The empty override selects the supplied runtime in the same binary;
capture does not materialize that runtime, execute Node or read script contents.

Admission reuses the ordinary native launcher selection rule. Captured paths must
be absolute, clean, valid UTF-8, control-free and at most 4096 bytes; the empty
override remains valid. Missing Node or unsafe selectors refuse before retaining
the workspace plan. Private selectors are cloned and budgeted within retained
capture accounting, never added to public previews, JSON or approval payloads.
Ordinary native lifecycle override policy is unchanged.

Both sides of existing native evidence reads recheck the original selectors,
including before/after the trusted guard, after workspace preparation and at the
final pre-launch check after log preparation. The actual native command selection
also checks original equality before materializing a supplied runtime, preventing
a changed selector from selecting a replacement command between evidence reads.
Unrelated PATH changes that resolve the same Node path remain allowed. Refusal
consumes admission; earlier workspace effects and accepted desired intent are
not rolled back and retry authority is never restored. Post-attempt observation
still does not resolve a new launcher or claim what code the child loaded.

This is point-in-time selector admission, not executable or script identity,
content, symlink-target, dependency, inherited environment or loaded-code
attestation. Replacing contents at an unchanged path and changes restored between
checks are not detected; changes after the final check remain possible. No
resource outcomes or actual fresh user consent are established. Public daemon,
CLI and Pi startup stay unsupported; schema44/`runtime_controls:false` and
persisted formats remain unchanged. Actual fresh exact-target effect consent and
independently grounded resource evidence still precede public startup. Restart
retains its separate shutdown/partial-failure design.

## Original runner declaration for trusted approval

Original Node/host selector freshness was retained natively but did not reach
trusted effect approval. `AgentStartRunnerPreview` now carries that original
selection and the exact registered entrypoint argument, bound to the exact agent
and registered workspace. `Declaration()` returns a detached data-only value;
zero evidence is unknown, never known empty or no launch. An empty host override
means the supplied runtime in the same Radar binary, not an omitted executable.

This private disclosure is copied from the original capture. Inspection does not
resolve Node again, materialize a runtime, read entrypoint/script contents or
perform effects. The entrypoint is disclosed exactly as declared, including a
relative path or spaces; it is not normalized or resolved. The registered
workspace is a binding, not the host process working directory. Node and override
paths keep their existing absolute/clean selector bounds. Entrypoint text is
nonblank, valid UTF-8/control-free and bounded to 4096 bytes for this private
admission only; ordinary registration/loading semantics are unchanged.

Cloned private strings join native retention accounting and the daemon's combined
policy budget. Missing/wrong-agent/wrong-workspace or under-budget disclosure
refuses without replacing an earlier valid plan. Real Manager/provider evidence
reaches the trusted daemon approval before workspace effects, remains original
across later selector drift and survives a partial native failure. Denial and
refusal consume admission without replay. The wrapper serializes as `{}` and
cannot be reconstructed from JSON; public finite responses gain no paths or
commands. Existing selector/config freshness checks reuse the original native
launch, with no second executor. Working-directory admission below additionally
binds the original host cwd path without reading script contents.

This is original declaration disclosure, not actual interactive user consent,
entrypoint or launcher content/symlink/dependency/environment/loaded-code
attestation, or independently grounded resource evidence. All of those remaining
boundaries stay explicit. Public daemon/CLI/Pi startup remains unsupported;
schema44/`runtime_controls:false` and persisted formats remain unchanged. Actual
fresh exact-target effect consent and resource outcomes still precede public
startup; restart needs separate shutdown/partial-failure design.

## Original retained host working directory

The original native child inherits the host process working directory, not the
registered workspace path. The supplied runner resolves a relative entrypoint
against that cwd. A changed cwd previously reached the retained trusted guard
with unchanged Node, host override and registration. Retained capture now binds
the original host cwd path and discloses `WorkingDirectory` through the existing
private immutable runner declaration before approval. Missing, unavailable,
relative, unclean, control-containing, invalid UTF-8 or over-4096-byte cwd evidence
refuses; no empty cwd or workspace-path fallback is permitted. Strings are cloned
and included in native and combined daemon retention budgets, never public JSON.

The existing native admission checkpoints recheck the original cwd path before
and after the trusted guard, across workspace preparation and at final launch
admission. Actual command selection also refuses known cwd drift before supplied
runtime materialization. A late refusal preserves accepted desired intent and
partial workspace/runtime effects, without rollback or renewed retry authority.
The original child command pins `cmd.Dir` to that disclosed path, so a later
process-wide chdir cannot silently substitute a different inherited cwd between
final admission and child creation. Ordinary native startup still inherits cwd;
there is no alternate launcher, cwd mutation or new public control.

This binds a path selection, not directory identity, a filesystem reservation,
resolved entrypoint contents, symlink targets, inherited `PWD`/environment or
loaded-code attestation. Directory replacement at the same path, restored changes
and pathname changes after final checks are not excluded. Pinning cwd does not
make those paths immutable or independently verify resource outcomes. Inspection
still does not resolve entrypoint contents or materialize/execute a runtime.
Actual fresh exact-target effect consent and independently grounded resource
evidence remain required before public daemon/CLI/Pi startup; restart still needs
separate shutdown/partial-failure design. Schema44/`runtime_controls:false` and
persisted formats remain unchanged.

## Original runner log target admission and disclosure

The private immutable runner declaration now includes the original `LogPath` and
`LogExists`: stdout and stderr append to that original regular file, or exclusively
create an originally absent `runner.log` with mode 0600 subject to the current
umask. The path is canonical, control-free, at most 4096 bytes and bound to the
exact agent's instance leaf.
It is cloned and budgeted with the existing runner disclosure; missing evidence is
not an empty/no-log policy. Manager/provider and trusted daemon approval retain
this original distinction even after an accepted creation or partial failure.
No log path, contents or existence metadata is added to public/default JSON.

Capture uses metadata only and neither opens nor reads log contents. Symlinks,
FIFOs, directories and unavailable evidence refuse. Original absence, leaf
identity and mode are rechecked across retained native admission, including
before/after the trusted guard, across workspace preparation and before launch.
Same-byte replacements, removal, new leaves and permission drift refuse rather
than becoming a new target. Growth at the same original inode/mode remains
allowed: this is target admission, not log-content or writer attestation.

The existing native startup continuation opens a retained log relative to a
no-follow descriptor for the original instance directory. The leaf open is
no-follow/nonblocking, append-only, and exclusive-create when originally absent;
an existing original leaf is never recreated if removed. Descriptor and named
leaf identities/modes are checked before accepting the descriptor. Only our own
accepted creation advances log continuity; the immutable original approval view
is not changed. The final native owner/registration checks still precede launch.
Ordinary add/start/restart/supervision retain their existing log behavior.

A failed admission can follow accepted workspace, desired-intent or log-creation
effects; these are not rolled back and do not restore one-use retry authority.
Checks do not reserve pathnames, prevent subsequent external writes/replacement,
attest log contents or exclude other hard-link aliases. No new launcher, public
startup transport, schema or persisted format is introduced. Schema44 and
`runtime_controls:false` remain unchanged. Complete public effect disclosure,
actual fresh exact-target consent and independent outcomes still precede public
startup; restart retains its separate shutdown/partial-failure design.

## Original native control environment selectors

Retained startup binds the original effective `RADAR_SOCKET` and `RADAR_BINARY`.
Previously, changing the daemon socket leaf within the same parent preserved the
agent listener path while selecting another daemon. Binary override drift also
survived unchanged registration/workspace/launcher evidence.

Capture resolves only these two control paths using native rules. Empty binary
override selects the same current executable, never a PATH fallback. Paths must
be canonical, absolute, valid UTF-8/control-free and at most 4096 bytes. No daemon
connection, runtime installation, code read or execution occurs. Cloned selectors
and the explicit binary-override distinction join native/daemon retention budgets.

Private immutable `DaemonSocket`, `RadarBinary` and `RadarBinaryOverride` reach
trusted approval, never public/default JSON. Switching default/explicit binary
selection refuses even at the same path. Original selectors are rechecked with
launcher/cwd before/after the trusted guard, across preparation and at final native
owner admission. Child environment construction pins both original values against
later ambient substitution. Other inherited environment is neither captured,
disclosed nor attested; no provider credentials or full environment are inspected.

These are selectors, not daemon peer identity, executable contents/symlink target,
permissions, configuration, loaded code or future access. Point-in-time checks do
not detect changes restored between reads. Accepted workspace, desired-intent or
log effects are not rolled back; one-use/no-replay rules remain. Ordinary native
lifecycle retains its relative override/environment policy. No new launcher,
public control, schema or persisted format. Schema44/`runtime_controls:false`
remains. Complete public effect disclosure, actual fresh consent and independent
outcomes still precede public startup; restart needs separate partial-failure design.

See [original guarded runner arguments](guarded-agent-runner.md) for exact native argv targets.
