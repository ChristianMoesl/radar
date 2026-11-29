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
Plans serialize as `{}`, and expose only an immutable binding and retention data.
There is no cache, client token, migration or new persisted format.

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

## Still required before enabling start/restart

The typed adapter must bind scope/publication/explicit approval to this private
native admission and provide independently grounded outcomes. No generic Handle
replay, digest-only authority, alternate runner executor or automatic retry is allowed. Restart additionally requires its
own shutdown/partial-failure design; this prerequisite does not make restart
atomic. Runtime lifetime/PID incarnation, filesystem reservation and restored
change detection are not attested here. CLI/daemon/Pi capabilities must remain
unsupported until their full exact-target authorization and independently grounded
outcome contract is implemented and qualified.

See [durable agents](durable-agents.md) for the shipped native lifecycle and
[Pi diagnostics](integrations/pi-diagnostics.md) for the supported typed surface.
