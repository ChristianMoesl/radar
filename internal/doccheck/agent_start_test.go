package doccheck

import "testing"

func TestDocumentationNativeStartupAbsoluteExpiry(t *testing.T) {
	requireDocumentContains(t, "docs/durable-agents.md",
		"absolute caller expiry, even before timer notification", "immediately before launching the runner",
		"earlier completion deadline", "Existing native errors are preserved", "not rolled back",
		"no automatic retry", "not retained cross-request startup preview authority",
	)
}

func TestDocumentationGuardedAgentStartupPrerequisite(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"runtime_controls:false", "not an enabled agent/runtime control", "all private plan/request fields",
		"original retained native plan/request", "not a persisted schema limit",
		"original trusted caller guard", "outcomes remain unknown", "serialize as `{}`",
	)
}

func TestDocumentationRetainedNativeAgentStartup(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Manager.PrepareStart", "Every Execute consumes before refusal", "absent-listener",
		"including an unreachable", "original trusted caller guard", "at 16 MiB", "not an independently",
		"Ordinary lifecycle/supervision paths are unchanged",
		"Public transport/client approval remains required", "runtime_controls:false",
	)
}

func TestDocumentationNativeStartupProviderAndObservations(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Registry.AgentStartDiagnostics", "exactly one explicit provider", "original `AgentStartGuard`",
		"private\nin-process capability", "immutable, independently read", "separately from\nits handler error",
		"performs no I/O", "five-second cap", "even before timer notification", "original raw registration",
		"matching_desired_definition", "matching_listener_present", "no_listener_and_no_live_observed_owner",
		"not\nresource outcomes", "No cache, public schema/capability or persisted format changes",
		"Public transport/client approval remains required",
	)
}

func TestDocumentationPrivateDaemonStartupAdmission(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"prepareDiagnosticAgentStart", "cleanupPlans", "16-plan capacity", "1 MiB budget", "Apply consumes",
		"trusted approval callback", "returning a PlanID is never consent", "AFTER approval and native reads",
		"Panic unwinding", "no transport/client/CLI/Pi entry point", "not proof an interactive user consented",
		"runtime_controls:false",
	)
}

func TestDocumentationRetainedAgentStartupSetupPolicy(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Retained effective repository setup policy", "content and order", "including\nan empty policy",
		"same-count replacements and reordering", "1 MiB capture accounting", "64 KiB/no-follow",
		"before/after each setup command", "before\nthe startup continuation",
		"never added to native/public JSON previews", "Returned command slices are copied", "without rollback",
		"referenced by a captured shell command", "not user consent", "runtime_controls:false",
		"Finite prospective setup disclosure", "none/host/sandbox", "complete exact-target consent",
		"Inspection performs no I/O or refresh", "Original sandbox lifetime before native admission",
		"same name with identical mounts, ports and public changes",
		"native identity-bound complete-list reader", "not a runtime reservation",
		"Local workspaces perform no sandbox-provider I/O",
	)
}

func TestDocumentationOriginalSandboxStartupDisclosure(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original exact sandbox target and prospective effect", "none/retain/resume/create/recreate",
		"replacing it interrupts processes", "SandboxPreview()", "performs no I/O or refresh",
		"private original observation and native mount decision", "exact original workspace mode/name",
		"rechecks original", "without superseding an existing valid daemon plan", "serialize as `{}`",
		"current private declarations", "Complete public effect disclosure", "runtime_controls:false",
	)
}

func TestDocumentationExactOriginalStartupMountDisclosure(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Exact original sandbox mounts and access", "sandboxPrimaryMounts", "read-only/read-write access",
		"Count()", "Mount(i)", "no writable slice", "string backing", "explicit private indexed inspection",
		"wrong-primary", "duplicate/conflicting", "remapped or ambiguous", "4,096 entries",
		"1 MiB lexical payload budget", "retention accounting",
		"revalidates original registration/owner evidence", "underreported evidence preserves",
		"not\ncomplete workspace disclosure", "runtime_controls:false",
	)
}

func TestDocumentationOriginalDesiredStartupPortPolicy(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original desired sandbox port policy", "PortPreview()", "DesiredPorts", "127.0.0.1", "tcp4", "Port(i)",
		"not a complete list of port mutations", "explicit empty policy", "4,096 pairs", "combined",
		"after all metadata reads", "partial port errors", "runtime_controls:false",
	)
}

func TestDocumentationOriginalObservedStartupPortBindingAdmission(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original observed port-binding admission", "host addresses, protocols and multiplicity",
		"original planner's", "response reordering", "native bundle admission",
		"bracketed by original lifetime checks", "at most4,096 observed rows", "valid unzoned IP addresses",
		"DesiredPorts", "not an atomic reservation", "runtime_controls:false",
	)
}

func TestDocumentationOriginalOrderedStartupPortCommands(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original ordered native port command disclosure", "ChangeCount()", "Change(i)", "ALL address bindings",
		"plannedSandboxPortUpdates", "empty post-runtime bindings", "protocol string backing",
		"outside the original desired policy", "more than4,096 changes", "Removal precedes publication",
		"runtime_controls:false",
	)
}

func TestDocumentationOriginalExactStartupSetupCommands(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original exact setup-command disclosure", "Command(i)",
		"execution directory and repository policy source", "sh -lc",
		"copies slices and all retained string backing", "count-only authority",
		"mismatched execution locations", "more than4,096 commands", "64 KiB",
		"Exact multiline/tabbed shell content is preserved", "underreported/oversized snapshots refuse",
		"Private command/path data is omitted from JSON", "explicit trusted in-process approval hook",
		"Readiness commands",
	)
}

func TestDocumentationOriginalAgentStartupReadiness(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original exact sandbox readiness invocation", "ReadinessPreview()", "exact ordered argv",
		"60-second timeout", "without host shell evaluation", "Known no command differs from missing",
		"string backing", "Arg(i)", "4,096 arguments", "combined native/Manager/daemon",
		"without replacing an existing valid daemon plan", "Inspection performs no I/O", "cooperative15-second",
		"not a\nreadiness observation", "runtime_controls:false",
	)
}

func TestDocumentationOriginalAgentStartupWorktrees(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original ordered worktree addition requests", "WorktreePreview()", "EnsureWorktree", "Worktree(i)",
		"local tracking branch from origin", "not frozen Git argv", "detached copy-file slices",
		"Known empty differs from missing", "4,096 additions", "combined workspace/Manager/daemon",
		"Unexpected removal plans refuse", "leave an accepted local branch", "not public effect disclosure",
		"runtime_controls:false",
	)
}

func TestDocumentationOriginalAgentStartupNote(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original canonical note policy", "NotePreview()", "Note()", "retain/attach/create-and-attach",
		"Known none differs from unavailable", "not reading note", "original prepared title",
		"canonical note behind", "combined workspace/Manager/daemon", "no note author after changed intent",
		"partial creation", "not note-content/file/link attestation", "runtime_controls:false",
	)
}

func TestDocumentationOriginalAgentStartupSharedDirectory(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original private shared-directory policy", "SharedDirectoryPreview()", "Directory()", "ensure_private",
		"Known none differs from missing", "never invents a temporary path", "no chmod",
		"readiness failure can leave both directories", "combined workspace/Manager/daemon",
		"changed registry policy", "no replay", "not filesystem/content/permission attestation",
		"Complete public effect disclosure", "runtime_controls:false",
	)
}

func TestDocumentationRetainedAgentStartupRegistryCheckpoints(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Retained startup registry checkpoints", "same native registry",
		"only a successfully persisted own write advances", "concurrently removed registration",
		"Independent registrations remain editable", "Failed saves",
		"Ordinary reconciliation keeps its existing writer", "not continuously", "registry-content",
		"No transport, capability/schema or persisted", "runtime_controls:false",
	)
}

func TestDocumentationOriginalAgentStartupRegistryPolicy(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original private registry write policy", "RegistryPreview()",
		"complete normalized original target record", "ordered conditional", "whole-registry contents",
		"Core checks bounded object identity", "native in-memory", "earlier checkpoint",
		"unrelated records' payloads are not disclosed", "Zero is unavailable", "1 MiB combined",
		"4,096 checkpoints", "retention accounting", "actual fresh user consent",
		"No transport, capability/schema or persisted-format change",
	)
}

func TestDocumentationFiniteAgentStartupContract(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Finite startup response contract and strict client boundary", "DiagnosticAgentStart",
		"no public daemon dispatcher calls it", "generic response decoder", "36 KiB frame limit",
		"lossless typed", "Valid refusal errors are sanitized", "32 KiB finite projection",
		"Running-before must be false", "cancellation withholds observations", "lost-reply attempt",
		"without reconnect, fallback or automatic replay", "persisted formats are unchanged",
	)
}

func TestDocumentationCanonicalAgentStartupRequest(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Shared canonical startup request admission", "ValidDiagnosticAgentStartRequest", "Before any socket",
		"exact typed maintenance envelope", "no request was sent",
		"Feedback\nscope must select its feedback path", "installation forbids a workspace selector",
		"prior plan without native capture", "not registered-path attestation",
		"do not echo private request paths", "schema or persisted-format change",
	)
}

func TestDocumentationOriginalAgentStartupPreviewBinding(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original preview binding at the client apply boundary", "ApplyDiagnosticAgentStart",
		"before socket I/O", "complete original valid unexpired preview",
		"socket deadline cannot extend the original expiry", "every immutable capture field", "numeric task",
		"record selector", "Comparing a late reply does not refresh", "Handler failure/cancellation",
		"warn against replay", "no reconnect, replan, fallback", "not another cache", "not registered-path",
		"actual fresh exact-target effect consent", "persisted formats are unchanged",
	)
}

func TestDocumentationOriginalAgentStartupConfigAdmission(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original runner configuration admission", "original existing `config.json` leaf",
		"no-follow/nonblocking", "private contents are temporary read",
		"not stored in plans, previews, JSON, logs or approval payloads", "1 MiB diagnostic read bound",
		"before/after the original trusted guard", "final\nnative pre-launch owner check",
		"restored size/mtime", "same-byte replacement", "formatting-only changes",
		"Unrelated directory writes remain allowed", "never restore retry authority",
		"observation still performs no", "never claims loaded configuration",
		"Changes after the final check remain possible", "actual fresh user consent",
		"persisted formats remain unchanged",
	)
}

func TestDocumentationOriginalAgentStartupLauncherAdmission(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original native launcher selection admission", "original resolved Node path",
		"`RADAR_AGENT_HOST` override selector", "capture does not materialize", "at most 4096 bytes",
		"Private selectors are cloned and budgeted", "Ordinary native lifecycle override policy is unchanged",
		"before materializing a supplied runtime", "Unrelated PATH changes",
		"retry authority is never restored", "Post-attempt observation", "point-in-time selector admission",
		"Replacing contents at an unchanged path", "changes after the final check remain possible",
		"actual fresh user consent", "persisted formats remain unchanged",
	)
}

func TestDocumentationOriginalAgentStartupRunnerDisclosure(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original runner declaration for trusted approval", "AgentStartRunnerPreview", "Declaration()",
		"zero evidence is unknown", "exactly as declared", "not the host process working directory",
		"bounded to 4096 bytes", "combined\npolicy budget", "without replacing an earlier valid plan",
		"before workspace effects", "no second executor", "not actual interactive user consent",
		"persisted formats remain unchanged",
	)
}

func TestDocumentationOriginalAgentStartupWorkingDirectory(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original retained host working directory", "original host cwd path", "WorkingDirectory",
		"no empty cwd or workspace-path fallback", "combined daemon retention budgets",
		"before supplied\nruntime materialization", "pins `cmd.Dir`",
		"Ordinary native startup still inherits cwd", "without rollback or renewed retry authority",
		"not directory identity", "inherited `PWD`/environment", "Actual fresh exact-target effect consent",
		"persisted formats remain unchanged",
	)
}

func TestDocumentationNativeStartControlEnvironmentBoundary(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-start.md",
		"Original native control environment selectors", "original effective `RADAR_SOCKET` and `RADAR_BINARY`",
		"same current executable, never a PATH fallback",
		"`DaemonSocket`, `RadarBinary` and `RadarBinaryOverride`", "Switching default/explicit binary",
		"Child environment construction pins both original values",
		"Other inherited environment is neither captured",
		"no provider credentials or full environment are inspected", "not daemon peer identity",
		"not detect changes restored between reads", "one-use/no-replay rules remain",
		"Schema44/`runtime_controls:false`",
	)
}

func TestDocumentationOriginalGuardedRunnerArgumentTargets(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-runner.md",
		"[guarded agent startup admission](guarded-agent-start.md)",
		"`DataDirectory`, `ConfigPath` and `ListenerSocket`", "4096 bytes", "Strings are cloned and budgeted",
		"no paths enter public/default JSON", "without shell", "does not add a pathname reservation",
		"never authorize replay or automatic retry", "Ordinary lifecycle argv selection remains",
		"No persisted format changes",
	)
	requireDocumentContains(t, "docs/guarded-agent-start.md", "(guarded-agent-runner.md)")
}

func TestDocumentationLiveOnlyNativeStartupReadiness(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-runner.md",
		"Live-only native startup readiness", "`observeRunner` hello/snapshot",
		"not display status's cached snapshot fallback", "FIFO", "must not block startup cancellation",
		"Ordinary status inspection keeps", "both ordinary and retained startup",
		"eight-second startup timeout", "cannot replay its consumed admission", "not loaded-definition",
		"snapshot's PID to equal the native", "another PID cannot", "only the original\nchild",
		"not OS-authenticated peer credentials", "snapshot can still\nlie about its PID",
		"runtime_controls:false",
	)
}

func TestDocumentationOriginalSuppliedRuntimeMaterialization(t *testing.T) {
	requireDocumentContains(t, "docs/guarded-agent-runner.md",
		"`SuppliedRuntime`", "embedded-archive-sha256", "reads only this binary's embedded archive",
		"Capture performs no cache inspection", "development binary without the bundle refuses",
		"explicit host override does not require the bundle", "4096", "64-hex archive identity",
		"public/default JSON remains unchanged", "unique `.prepare-*` staging directory", "`.complete` marker",
		"old runtime directories are retained", "original disclosed root", "actual Node entrypoint",
		"there is no rollback, replay or automatic retry", "does not attest", "fresh exact-target",
		"`runtime_controls:false`",
	)
}
