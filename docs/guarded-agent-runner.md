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
