package workspacegc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"radar/internal/cleanup"
	"radar/internal/integration"
	"radar/internal/phasetiming"
	"radar/internal/protocol"
	"radar/internal/state"
)

const DefaultRetention = 24 * time.Hour
const ExpiryRetention = 7 * 24 * time.Hour

// ExpiryAt is shared by GC and read-only presentation. Only registered
// workspaces have an automatic destructive deadline; observed worktrees do not.
func ExpiryAt(task protocol.Task) (time.Time, bool) {
	if task.Attention != "done" {
		return time.Time{}, false
	}
	doneAt, err := time.Parse(time.RFC3339, task.DoneAt)
	if err != nil || doneAt.IsZero() {
		return time.Time{}, false
	}
	for _, ref := range task.SourceRefs {
		if ref.ProvidesWorkspace && ref.WorkspaceID != "" && ref.Path != "" {
			return doneAt.Add(ExpiryRetention), true
		}
	}
	return time.Time{}, false
}

type Options struct {
	Retention       time.Duration
	WorkspaceRoot   string
	IgnoreRetention bool
	// GuardExecution serializes final lifecycle validation and removal with
	// authored mutations. Slow previews intentionally run outside this guard.
	GuardExecution func(context.Context, protocol.Task, func() error) error
}

type Candidate struct {
	TaskID      int
	RecordID    string
	DoneAt      string
	Path        string
	WorkspaceID string
	Reason      string
	Task        protocol.Task
}

type Skipped struct {
	TaskID      int
	Path        string
	Reason      string
	Decision    string // Allowlisted planner code; runtime failures remain unclassified.
	WorkspaceID string
}

type Plan struct {
	Candidates []Candidate
	Skipped    []Skipped
}

type Result struct {
	Retired []Candidate
	Deleted []Candidate
	Skipped []Skipped
}

func BuildPlan(store *state.Store, now time.Time, options Options) (Plan, error) {
	records, refs, _ := store.InspectionSnapshot()
	return InspectPlan(records, refs, now, options)
}

// InspectPlan is the production candidate/skip planner on one immutable snapshot.
// It performs no I/O or provider preflight and never establishes execution
// eligibility, observed presence, ownership, leases or user consent.
func InspectPlan(records []state.TaskRecord, refs []state.SourceRefRecord, now time.Time, options Options) (Plan, error) {
	root := strings.TrimSpace(options.WorkspaceRoot)
	if root == "" {
		return Plan{}, fmt.Errorf("workspace root is required")
	}
	root = filepath.Clean(root)

	refsByRecord := activeRefsByRecord(refs)
	workspaceTasks := indexWorkspaceTaskLinks(refs)
	plan := Plan{}
	for _, record := range records {
		refs := refsByRecord[record.ID]
		gate := retentionGate(record, refs, now, options)
		if gate.Decision == retentionHeld {
			plan.Skipped = append(plan.Skipped, Skipped{TaskID: record.NumericID, Reason: "agent work or result review is pending", Decision: retentionHeld})
			continue
		}
		if gate.Decision != retentionPassed {
			continue
		}
		task := record.Snapshot
		task.ID = record.NumericID
		task.Attention = record.State
		task.Reason = record.Reason
		task.DoneAt = record.DoneAt
		task.SourceRefs = append([]protocol.SourceRef(nil), refs...)
		seenGroups := map[string]bool{}
		orderedRefs := append([]protocol.SourceRef(nil), refs...)
		sort.SliceStable(orderedRefs, func(i, j int) bool {
			return orderedRefs[i].WorkspaceEntry && !orderedRefs[j].WorkspaceEntry
		})
		for _, ref := range orderedRefs {
			// Manual GC may bypass standalone retention, never either registered
			// workspace deadline. Explicit confirmed cleanup is a separate action.
			if ref.WorkspaceID != "" && !doneLongEnough(record.DoneAt, now, DefaultRetention) {
				continue
			}
			if !ref.ProvidesWorkspace || strings.TrimSpace(ref.Path) == "" {
				continue
			}
			workspaceID := strings.TrimSpace(ref.WorkspaceID)
			if workspaceID != "" && seenGroups[workspaceID] {
				continue
			}
			path := filepath.Clean(ref.Path)
			if workspaceID != "" {
				seenGroups[workspaceID] = true
			}
			if reason := cleanup.LocationIssue(path, root); reason != "" {
				plan.Skipped = append(plan.Skipped, Skipped{TaskID: record.NumericID, Path: path, Reason: reason, Decision: "outside_workspace_root", WorkspaceID: workspaceID})
				continue
			}
			if workspaceID != "" && workspaceTasks.conflicts(workspaceID, path, record.ID) {
				plan.Skipped = append(plan.Skipped, Skipped{TaskID: record.NumericID, Path: path, WorkspaceID: workspaceID,
					Decision: "workspace_task_ownership_ambiguous", Reason: "workspace links to more than one task; cannot establish one owning task for automatic cleanup"})
				continue
			}
			plan.Candidates = append(plan.Candidates, Candidate{
				TaskID:      record.NumericID,
				RecordID:    record.ID,
				DoneAt:      record.DoneAt,
				Path:        path,
				WorkspaceID: workspaceID,
				Reason:      firstNonEmpty(record.Reason, "task done"),
				Task:        task,
			})
		}
	}
	return plan, nil
}

// ErrResourceRefreshPending is a pre-dispatch refusal, not an execution
// failure. Only the collected-resource guard may use it to defer a candidate.
var ErrResourceRefreshPending = errors.New("resource list refresh pending; collect local resources before cleanup")

// ErrCandidateChanged is emitted only before any provider dispatch, when the
// current task/reference snapshot cannot authorize the planned candidate.
var ErrCandidateChanged = errors.New("task completion changed or workspace candidate changed during cleanup; preview again")

// Sweep keeps only the identities of unprocessed candidates across a pause in
// scheduled GC. Each pass rebuilds the plan; it never reuses a prepared bundle.
// A sweep is owned by the daemon's serialized local refresh/cleanup path.
type Sweep struct {
	now     time.Time
	fresh   func() bool
	pending map[sweepCandidate]struct{}
}

type sweepCandidate struct {
	record, workspace, path, doneAt string
}

func sweepKey(c Candidate) sweepCandidate {
	return sweepCandidate{c.RecordID, c.WorkspaceID, c.Path, c.DoneAt}
}

func NewSweep(now time.Time, fresh func() bool) *Sweep {
	return &Sweep{now: now, fresh: fresh}
}

func (s *Sweep) Run(ctx context.Context, store *state.Store, cleanupService cleanup.Service, logger *slog.Logger, options Options) (Result, error) {
	if !s.fresh() {
		return Result{}, ErrResourceRefreshPending
	}
	return run(ctx, store, cleanupService, logger, s.now, options, s)
}

func Run(ctx context.Context, store *state.Store, cleanupService cleanup.Service, logger *slog.Logger, now time.Time, options Options) (Result, error) {
	return run(ctx, store, cleanupService, logger, now, options, nil)
}

func run(ctx context.Context, store *state.Store, cleanupService cleanup.Service, logger *slog.Logger, now time.Time, options Options, sweep *Sweep) (Result, error) {
	ctx = phasetiming.WithLogger(ctx, logger)
	plan, err := BuildPlan(store, now, options)
	if err != nil {
		return Result{}, err
	}
	var result Result
	if sweep == nil || sweep.pending == nil {
		result.Skipped = append(result.Skipped, plan.Skipped...)
		if sweep != nil {
			sweep.pending = make(map[sweepCandidate]struct{}, len(plan.Candidates))
			for _, candidate := range plan.Candidates {
				sweep.pending[sweepKey(candidate)] = struct{}{}
			}
		}
	}
	for _, candidate := range plan.Candidates {
		key := sweepKey(candidate)
		if sweep != nil {
			if _, ok := sweep.pending[key]; !ok {
				continue
			}
			if err := ctx.Err(); err != nil {
				return result, err
			}
			if !sweep.fresh() {
				return result, ErrResourceRefreshPending
			}
			delete(sweep.pending, key)
		}
		mode, err := CandidateMode(candidate, now)
		if err != nil {
			result.skip(candidate, err, logger)
			continue
		}
		var prepared candidateCleanupPlan
		var retirement RetirementPlan
		var expiry ExpiryPlan
		if mode == integration.CleanupRetire {
			retirement, err = PrepareRetirement(ctx, store, cleanupService, candidate, now, options)
			prepared = retirement.prepared
		} else if mode == integration.CleanupExpired {
			expiry, err = PrepareExpiry(ctx, store, cleanupService, candidate, now, options)
			prepared = expiry.prepared
		} else {
			prepared, err = prepareCandidateCleanup(ctx, cleanupService, candidate, now, options)
		}
		if err != nil {
			if sweep != nil {
				if !sweep.fresh() {
					// An interrupted read cannot establish a lasting refusal either.
					sweep.pending[key] = struct{}{}
					return result, ErrResourceRefreshPending
				}
				if errors.Is(err, ErrCandidateChanged) {
					sweep.pending[key] = struct{}{}
					return result, err
				}
			}
			result.skip(candidate, err, logger)
			continue
		}
		var runtimeChanged bool
		if mode == integration.CleanupRetire {
			_, runtimeChanged, err = retirement.Execute(ctx, store, cleanupService)
		} else if mode == integration.CleanupExpired {
			_, runtimeChanged, err = expiry.Execute(ctx, store, cleanupService)
		} else {
			_, runtimeChanged, err = prepared.execute(ctx, store, cleanupService)
		}
		if err != nil {
			if sweep != nil && (errors.Is(err, ErrResourceRefreshPending) || errors.Is(err, ErrCandidateChanged)) {
				// A guard refused before dispatch. Retain the identity, not the
				// prepared bundle. A new task snapshot can change eligibility.
				sweep.pending[key] = struct{}{}
				return result, err
			}
			result.skip(candidate, err, logger)
			continue
		}
		if prepared.mode == integration.CleanupRetire {
			if runtimeChanged {
				result.Retired = append(result.Retired, candidate)
			}
			continue
		}
		result.Deleted = append(result.Deleted, candidate)
		if logger != nil && !prepared.alreadyMissing {
			logger.Info("workspace gc deleted workspace", "task", candidate.TaskID, "path", candidate.Path, "expired", prepared.mode == integration.CleanupExpired)
		}
	}
	return result, nil
}

// CandidateMode is the production next-stage choice, not execution permission.
func CandidateMode(candidate Candidate, now time.Time) (integration.CleanupMode, error) {
	if candidate.WorkspaceID == "" {
		return integration.CleanupSafe, nil
	}
	deadline, ok := ExpiryAt(candidate.Task)
	if !ok {
		return integration.CleanupSafe, fmt.Errorf("registered workspace completion time is invalid")
	}
	if !now.Before(deadline) {
		return integration.CleanupExpired, nil
	}
	return integration.CleanupRetire, nil
}

// Rebuild from one owned, atomic task/reference snapshot at the final guarded
// boundary. Completion alone cannot authorize a preview whose owning workspace
// or linked resources have since changed. Share the original planner, options
// and decision time; do not escalate retirement into expiry during slow reads.
// This is a point-in-time comparison, not a reservation against later changes.
func candidateStillCurrent(store *state.Store, candidate Candidate, now time.Time, options Options) bool {
	plan, err := BuildPlan(store, now, options)
	if err != nil {
		return false
	}
	for _, current := range plan.Candidates {
		if reflect.DeepEqual(current, candidate) {
			return true
		}
	}
	return false
}

// SelectTargetsForCandidate is the production GC resource-boundary selection.
// Selection alone does not validate the candidate, establish safety or execute.
func SelectTargetsForCandidate(preview protocol.CleanupPreview, candidate Candidate) (protocol.CleanupPreview, *protocol.CleanupTarget) {
	selected := protocol.CleanupPreview{TaskID: preview.TaskID, TaskTitle: preview.TaskTitle}
	var workspaceTarget *protocol.CleanupTarget
	for _, target := range preview.Targets {
		groupResource := candidate.WorkspaceID != "" && target.WorkspaceID == candidate.WorkspaceID
		pathResource := target.WorkspaceID == "" && samePath(target.Path, candidate.Path)
		if !groupResource && !pathResource {
			continue
		}
		if target.ProvidesWorkspace && samePath(target.Path, candidate.Path) && workspaceTarget == nil {
			copy := target
			workspaceTarget = &copy
		}
		selected.Targets = append(selected.Targets, target)
	}
	return selected, workspaceTarget
}

func (r *Result) skip(candidate Candidate, err error, logger *slog.Logger) {
	r.Skipped = append(r.Skipped, Skipped{TaskID: candidate.TaskID, Path: candidate.Path, Reason: err.Error()})
	if logger != nil {
		logger.Debug("workspace gc skipped", "task", candidate.TaskID, "path", candidate.Path, "error", err)
	}
}

func activeRefsByRecord(records []state.SourceRefRecord) map[string][]protocol.SourceRef {
	refsByRecord := map[string][]protocol.SourceRef{}
	for _, record := range records {
		if !record.Active || record.TaskRecordID == "" || record.Snapshot.ID == "" {
			continue
		}
		refsByRecord[record.TaskRecordID] = append(refsByRecord[record.TaskRecordID], record.Snapshot)
	}
	return refsByRecord
}

func doneLongEnough(doneAt string, now time.Time, retention time.Duration) bool {
	if strings.TrimSpace(doneAt) == "" {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, doneAt)
	if err != nil {
		return false
	}
	return !parsed.After(now.Add(-retention))
}

func samePath(left string, right string) bool {
	return strings.TrimSpace(left) != "" && strings.TrimSpace(right) != "" && filepath.Clean(left) == filepath.Clean(right)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (p Plan) String() string {
	return fmt.Sprintf("%d candidates, %d skipped", len(p.Candidates), len(p.Skipped))
}

func pathMissing(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}
