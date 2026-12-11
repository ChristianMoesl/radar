# Original guarded runner arguments

See [guarded agent startup admission](guarded-agent-start.md). Diagnostic startup
remains unsupported: schema44 and `runtime_controls:false` are unchanged. This
private declaration is not public effect approval or a new launch path.

The immutable `AgentStartRunnerDeclaration` now includes the original native
`DataDirectory`, `ConfigPath` and `ListenerSocket` argv targets. Previously the
trusted approval snapshot disclosed the launcher, entrypoint, working directory,
log and control environment, but omitted these three explicit arguments. Capture
uses the original native instance directory and retained absent-listener path.
Constructing this declaration adds no config-content read or directory, socket or
runner creation. Native capture's separate original config-leaf checks remain;
configuration contents never enter this disclosure.

All three paths must be canonical, absolute, valid UTF-8/control-free and at most
4096 bytes. The data directory leaf must be the exact agent ID; config and log paths
must be its `config.json` and `runner.log` siblings. The listener must be distinct
from the daemon socket in its original parent directory. Native socket-name
selection remains in the existing helper, not a second implementation here.
Strings are cloned and budgeted with the existing private runner declaration.
Inspection returns immutable copies; no paths enter public/default JSON.

The existing native retained-start continuation uses these original declared
targets, with the original ID, entrypoint and workspace arguments, without shell
reconstruction or a second executor. Ordinary lifecycle argv selection remains
unchanged. Existing registration/config/owner/listener/root checks still bracket
admission; this does not add a pathname reservation, content attestation or peer
identity proof. Accepted workspace, desired-intent, log or runner effects are not
rolled back after later failure and never authorize replay or automatic retry.

Complete public effect disclosure, actual fresh exact-target startup approval and
independently grounded outcomes remain unfinished. Restart still requires its
separate shutdown and partial-failure design. No persisted format changes.

## Native desired-registration replacement

`DataDirectory` also identifies the existing native desired-state write target:
its `registration.json` child. This is derived from the original directory and
agent ID, not a new stored selector or a runner argument. The preview's `Desired`
is the original capture fact; admitted startup persists Desired=true even when
it was already true. An already-desired stopped registration is not a no-write
policy.

The shared `setDesiredWithEvidence` / `atomicJSONWithEvidence` writer serializes
the decoded registration with Desired=true, including its known workspace and
collection fields. It replaces formatting and drops unknown private extensions,
including nested workspace extensions; it does not edit one boolean in the
original bytes or preserve a whole-file payload. Native admission separately
checks the original bytes and file/directory identity before this accepted write.
No extension contents are added to trusted disclosure or public JSON.

The writer creates an execution-time `.agent-*` temporary file in that same
directory, sets mode 0600, writes and syncs it, closes it, then uses rename to
replace `registration.json` and syncs the parent directory. Existing leaf mode
and inode are not preserved. The temporary basename is not captured or reserved;
normal return/error cleanup attempts to remove the temporary pathname. This is
not a multi-resource transaction, filesystem reservation or crash-recovery
guarantee. An error after rename can follow an already accepted replacement.
Successful desired persistence also clears that manager's retry state.

Capture, denied approval and already-cancelled admission do not stage this write,
normalize extensions, change permissions or clear retry state. Later child or
readiness failure may leave the normalized desired registration and cleared
retry state in place: there is no rollback or automatic replay. Ordinary and
retained startup share this existing writer; this audit changes no runtime
behavior, persisted format or public schema/capability. Tests use real native
children to read the accepted record before deliberately exiting, for both
initial desired values, and retain refused-attempt bytes/mode/identity controls.
This disclosure is not independently grounded resource success or fresh user
consent. Public startup approval/outcomes and separate restart handling remain
unfinished.

## Native listener-directory preparation

`ListenerSocket` also declares the original native directory-preparation target:
its parent, derived from the same frozen path rather than another stored selector.
The existing `socket.EnsureDir` calls `os.MkdirAll` with mode 0700 before opening
the runner log or launching Node. It may create missing ancestors as well as the
immediate parent; the process umask still applies. Capture and inspection do not
create these directories, and denied or already-cancelled admission does not
dispatch preparation.

This is not directory identity, a private-parent guarantee or a reservation.
Native mkdir retains existing permissions and follows directory symlinks; it
does not chmod, repair or replace them. The 0700 argument applies to newly created
directories, not every existing ancestor. This is not listener creation: the
runner must separately establish its socket and live readiness.

These are possible effects through the existing ordinary/retained continuation,
not an observed outcome or a new executor. Later log/child/readiness failure may
leave created directories and accepted workspace/desired-intent effects in place:
there is no rollback, replay or automatic retry. Regression coverage exercises
recursive creation, existing permissions and symlinks through real native child
launches that subsequently fail, plus effect-free capture/denied admission.
No additional private field or public response exposes directory paths. Complete
public effect disclosure, fresh exact-target user consent/outcomes and separate
restart handling remain unfinished; schema44/`runtime_controls:false` and
persisted formats are unchanged.


## Supplied runtime materialization target

The original private runner declaration additionally retains `SuppliedRuntime`:
`<original-agent-root>/.runtime/<embedded-archive-sha256>/dist/src/runner.js`.
Previously the empty host override selected the supplied runtime but did not
disclose its exact materialization or Node entrypoint target to trusted approval.
`agentruntime.RunnerPath` reads only this binary's embedded archive and shares the
native materializer's path calculation. Capture performs no cache inspection,
creation, extraction or execution. A development binary without the bundle refuses
supplied capture; an explicit host override does not require the bundle.

The path is canonical, absolute, valid UTF-8/control-free and bounded to 4096
bytes. It must bind the original agent-root sibling `.runtime`, a lower-case
64-hex archive identity and the exact native runner suffix. A host override
requires an empty `SuppliedRuntime`; supplied selection requires the exact path.
Cloned bytes join original private retention accounting. Immutable inspection
never reads or refreshes the filesystem; public/default JSON remains unchanged.

This declares possible native materialization, not cache presence or readiness.
The existing executor may create the private `.runtime` directory, extract this
binary's archive into a unique `.prepare-*` staging directory beneath it, write
its `.complete` marker and atomically activate the content-addressed directory.
It may instead reuse an existing acceptable tree. Staging cleanup and all native
permissions, archive confinement and existing-tree checks remain authoritative;
old runtime directories are retained. The unique staging basename is chosen only
at execution, not reserved or claimed as an exact captured path.

### Bounded native completion-marker reuse

Existing-tree reuse reads `.complete` through a nonblocking, no-follow descriptor
relative to a pinned real private runtime directory. The marker must be a regular
64-byte leaf matching the original embedded-archive identity; reads are bounded
to 65 bytes and leaf identity, mode, size and mtime must remain stable through the
read and final named-leaf check. The runtime directory identity/mode is checked
again before accepting it. Symlinks, FIFOs, unsafe types, missing/malformed markers
and detected drift refuse without extraction, repair, unlink or replacement.
Both ordinary and retained startup share this native check. A regression fixture
reproduces the former symlink acceptance and writerless-FIFO block in a bounded,
killed-and-reaped child process, never an abandoned blocking test goroutine.

This is marker validation, not cache-content or OS-ownership attestation, a
filesystem reservation, all-ancestor protection or an absolute filesystem I/O
deadline. Restored-between-checks changes and future freshness remain unverified.
The existing 64-byte marker and persisted layout are unchanged; accepted earlier
workspace/desired-intent effects are not rolled back and refusal grants no retry.

### Supplied runner parent-directory reuse checks

Reuse also requires real private `dist` and `dist/src` directories beneath the
selected runtime, not just a regular `runner.js` leaf. A leaf-only `Lstat` follows
intermediate symlinks and formerly admitted a runner through a redirected parent,
even with the correct completion marker. Missing, symlinked, non-directory or
group/other-accessible runner parents now refuse without repair, extraction,
unlink or replacement. Private read-only directories remain acceptable; supported
relative dependency symlinks elsewhere in the runtime are unchanged.

These are point-in-time named-metadata checks, not descriptor-pinned execution,
all-ancestor protection, ownership/content attestation or continuous identity.
Changes after or restored between checks remain unverified. Ordinary and retained
startup use the same materializer; accepted earlier effects are not rolled back
and refusal grants no retry. Capture, persisted formats, public startup capability
and consent authority are unchanged.

Retained execution pins materialization to the original disclosed root rather
than a later ambient `RADAR_AGENT_ROOT`, and requires the actual Node entrypoint
to equal the original declaration before socket/log preparation. Ordinary startup
still selects its current native root. No alternate materializer, launcher,
provider credential read or persisted-format change is introduced. Existing root,
registration, owner, listener, config and final launch admission remain required.
Accepted desired intent, workspace or runtime effects can precede later refusal;
there is no rollback, replay or automatic retry.

The archive identity selects bytes embedded in this binary; it does not attest
an existing cache tree, dependencies, inherited environment, loaded code or an
actual resource outcome. Complete public effect disclosure, fresh exact-target
user consent/outcomes and separate restart handling remain unfinished.
Schema44 and `runtime_controls:false` are unchanged.

## Live-only native startup readiness

After launching the original child, native startup waits on the existing live
`observeRunner` hello/snapshot path, not display status's cached snapshot fallback.
An absent or invalid peer cannot become ready from `snapshot.json`. A FIFO or
symlink to a FIFO at that private checkpoint must not block startup cancellation;
readiness no longer opens the checkpoint at all. Ordinary status inspection keeps
its existing cached display behavior.

Post-launch readiness also requires the live snapshot's PID to equal the native
child PID just started. A valid matching agent identity with another PID cannot
complete this launch. Mismatched evidence does not authorize a shutdown request or
signal to that reported PID; cancellation/timeout still targets only the original
child. This correlates a reported PID number, not OS-authenticated peer credentials,
process incarnation, loaded code or completed agent work. The snapshot can still
lie about its PID; unchanged native observation and inspection semantics are not
upgraded into an ownership attestation.

This applies to both ordinary and retained startup through the same native
continuation, not another executor. Existing eight-second startup timeout, caller
cancellation, matching-peer checks and child termination remain unchanged. Accepted
desired intent and workspace/log effects are not rolled back; a cancelled retained
attempt cannot replay its consumed admission. Live matching hello/snapshot remains
point-in-time runner evidence, not loaded-definition, completed-work or independent
resource success. Public diagnostic startup, fresh exact-target consent/outcomes
and separate restart handling remain unfinished; schema44/`runtime_controls:false`
and persisted formats are unchanged.

## Retained Node bootstrap boundary

`NODE_OPTIONS` can preload code or alter Node execution; `NODE_PATH` can change
CommonJS module resolution. Neither override is part of the original runner
declaration. Retained capture and repeated native launch checks now refuse any
nonempty value, rather than retaining its contents or approving undisclosed code.
Empty or unset values are admitted. The ordinary lifecycle still inherits these
variables unchanged; this is a private retained-admission restriction only.

The retained runner's child environment pins both values empty alongside the
original daemon/Radar control paths, so an ambient change between the last check
and child creation cannot add a bootstrap/search override. Other inherited
values are unchanged. These checks do not read override modules or provider
credential files, and no override values enter retained plans or public JSON.
This is not a complete environment, dependency, executable or loaded-code
attestation; workspace setup and other inherited inputs remain separate policy.

A late refusal can follow accepted workspace, desired-intent or log effects:
there is no rollback, replay or automatic retry. Regression tests exercise both
selectors at capture, approval, workspace preparation and final native launch,
plus real Node environment-constructor and ordinary-inheritance controls.
Complete public effect disclosure, fresh exact-target consent/outcomes and
separate restart handling remain unfinished. Schema44/`runtime_controls:false`
and persisted formats are unchanged.
