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

## Still required before enabling start/restart

The agent service must retain exact registration/owner/listener evidence and the
original trusted caller guard, bind scope/publication/explicit approval, consume
its own one-use admission and connect its existing startup continuation to this
workspace prerequisite. No generic Handle replay, digest-only authority, alternate
runner executor or automatic retry is allowed. Restart additionally requires its
own shutdown/partial-failure design; this prerequisite does not make restart
atomic. Runtime lifetime/PID incarnation, filesystem reservation and restored
change detection are not attested here. CLI/daemon/Pi capabilities must remain
unsupported until their full exact-target authorization and independently grounded
outcome contract is implemented and qualified.

See [durable agents](durable-agents.md) for the shipped native lifecycle and
[Pi diagnostics](integrations/pi-diagnostics.md) for the supported typed surface.
