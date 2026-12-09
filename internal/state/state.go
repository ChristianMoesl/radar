package state

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"radar/internal/cleanup"
	"radar/internal/linking"
	"radar/internal/protocol"
	"radar/internal/taskdb"
)

const maxStateFileSize = 50 * 1024 * 1024

// stateVersion changes only when the persisted format becomes intentionally
// incompatible. Additive, backward-readable state changes must keep the
// current version.
const stateVersion = 8
const doneTaskDisplayRetention = 3 * 24 * time.Hour

type Store struct {
	operations         []protocol.ManagedOperation
	operationNamespace string
	operationSequence  uint64
	operationStarts    map[string]time.Time // Monotonic start instants; active native handlers only.
	// Current-daemon evidence only; never persisted or part of task revisions.
	collectionAttempts map[string]protocol.DiagnosticCollectionEvidence

	mu         sync.RWMutex
	saveMu     sync.Mutex
	state      persistedState
	items      []protocol.Task
	path       string
	logger     *slog.Logger
	saveFailed bool
	revision   int64
	notify     chan struct{}
}

type persistedState struct {
	Version    int                     `json:"version"`
	NextTaskID int                     `json:"next_task_id"`
	Records    []TaskRecord            `json:"task_records"`
	SourceRefs []SourceRefRecord       `json:"source_refs"`
	Sources    []protocol.SourceStatus `json:"sources,omitempty"`
}

type TaskRecord struct {
	AgentReviewPending bool             `json:"agent_review_pending,omitempty"`
	ManualLifecycle    *manualLifecycle `json:"manual_lifecycle,omitempty"`

	ID           string        `json:"id"`
	NumericID    int           `json:"numeric_id"`
	CanonicalKey string        `json:"canonical_key"`
	Kind         string        `json:"kind"`
	State        string        `json:"state"`
	Reason       string        `json:"reason,omitempty"`
	DoneAt       string        `json:"done_at,omitempty"`
	FirstSeen    string        `json:"first_seen"`
	LastSeen     string        `json:"last_seen"`
	UpdatedAt    string        `json:"updated_at"`
	SourceRefIDs []string      `json:"source_ref_ids"`
	Ack          TaskAckState  `json:"ack,omitempty"`
	Snapshot     protocol.Task `json:"snapshot"`
}

type TaskAckState struct {
	Cursor string `json:"cursor,omitempty"`
}

type SourceRefRecord struct {
	ID           string             `json:"id"`
	Source       string             `json:"source"`
	Kind         string             `json:"kind"`
	TaskRecordID string             `json:"task_record_id"`
	FirstSeen    string             `json:"first_seen"`
	LastSeen     string             `json:"last_seen"`
	ObservedAt   string             `json:"observed_at"`
	Active       bool               `json:"active"`
	Snapshot     protocol.SourceRef `json:"snapshot"`
}

func Path() (string, error) { return taskdb.Path() }

func NewStore(logger *slog.Logger) (*Store, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}

	store := &Store{
		operationNamespace: rand.Text(),
		state:              persistedState{Version: stateVersion, Records: []TaskRecord{}, SourceRefs: []SourceRefRecord{}},
		items:              []protocol.Task{},
		path:               path,
		logger:             logger,
		notify:             make(chan struct{}),
	}
	if err := store.Load(); err != nil {
		return nil, fmt.Errorf("load state %s: %w", path, err)
	}
	return store, nil
}

func (s *Store) Load() error {
	legacy := filepath.Join(filepath.Dir(s.path), "tasks.json")
	if legacy != s.path {
		if _, err := os.Lstat(legacy); err == nil {
			if _, err := os.Stat(s.path); os.IsNotExist(err) {
				return fmt.Errorf("existing tasks.json requires explicit migration; run radar migrate-state --apply")
			}
			completed, err := taskdb.ReadDocument(s.path, "migration_complete")
			if err != nil {
				return err
			}
			if len(completed) == 0 {
				return fmt.Errorf("legacy state is not migrated; run radar migrate-state --apply or --resume")
			}
		}
	}
	if err := taskdb.Integrity(s.path); err != nil {
		return err
	}

	backward, e := taskdb.ReadDocument(s.path, "rollback_pending")
	if e != nil {
		return e
	}
	if len(backward) > 0 {
		return fmt.Errorf("state rollback unfinished; run radar migrate-state --rollback")
	}
	pending, err := taskdb.ReadDocument(s.path, "migration_pending")
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return fmt.Errorf("state migration is unfinished; run radar migrate-state --resume")
	}
	data, err := taskdb.ReadProjection(s.path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}

	var state persistedState
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	if state.Version != stateVersion {
		return fmt.Errorf("unsupported projection version %d; durable state was preserved", state.Version)
	}
	if state.Records == nil {
		state.Records = []TaskRecord{}
	}
	if state.SourceRefs == nil {
		state.SourceRefs = []SourceRefRecord{}
	}

	if err := validateAuthoredLinks(state); err != nil {
		return err
	}

	s.mu.Lock()
	s.state = state
	s.items = projectTasks(state)
	s.mu.Unlock()

	s.logger.Info("state loaded", "path", s.path, "records", len(state.Records), "source_refs", len(state.SourceRefs))
	return nil
}

func (s *Store) SetTasks(items []protocol.Task) {
	s.setTasks(items, nil, nil, nil)
}

func (s *Store) SetTasksForSources(items []protocol.Task, sourceNames []string) {
	s.setTasks(items, sourceScope(sourceNames), nil, nil)
}

// SetCollection publishes matching task and health observations in one revision
// and one durable projection write. A nil scope replaces all observations;
// complete identifies the fresh sources eligible to reconcile manual lifecycle.
func (s *Store) SetCollection(items []protocol.Task, sourceNames []string, statuses []protocol.SourceStatus, complete map[string]bool) {
	s.setTasks(items, sourceScope(sourceNames), &statuses, complete)
}

func sourceScope(sourceNames []string) map[string]bool {
	if len(sourceNames) == 0 {
		return nil
	}
	sources := make(map[string]bool, len(sourceNames))
	for _, name := range sourceNames {
		name = strings.TrimSpace(name)
		if name != "" {
			sources[name] = true
		}
	}
	return sources
}

func (s *Store) setTasks(items []protocol.Task, sources map[string]bool, statuses *[]protocol.SourceStatus, complete map[string]bool) {
	s.mu.Lock()
	for _, task := range items {
		if len(authoredIdentities(task.SourceRefs)) > 1 {
			s.mu.Unlock()
			s.logger.Error("collection contains conflicting authored-note identities; previous state preserved")
			return
		}
	}
	if err := validateAuthoredLinks(s.state); err != nil {
		s.mu.Unlock()
		s.logger.Error("refusing conflicting task publication", "error", err)
		return
	}
	s.state = reconcileStateForSources(s.state, items, time.Now().UTC(), sources)
	reconcileManualLifecycles(s.state, items, complete)
	s.items = projectTasks(s.state)
	if statuses != nil {
		s.state.Sources = append([]protocol.SourceStatus{}, (*statuses)...)
	}
	s.bumpRevisionLocked()
	s.mu.Unlock()

	if err := s.Save(); err != nil {
		s.logger.Warn("could not save state", "path", s.path, "error", err)
	}
}

func (s *Store) Save() error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	return s.saveProjectionLocked()
}

func (s *Store) saveProjectionLocked() (err error) {
	defer func() {
		s.mu.Lock()
		s.saveFailed = err != nil
		s.mu.Unlock()
	}()

	// Marshal while holding the read lock so nested pointers, slices, and maps
	// cannot change while JSON encoding is in progress. saveMu keeps snapshots
	// and replacements ordered, preventing an older save from winning a race.
	s.mu.RLock()
	if err := validateAuthoredLinks(s.state); err != nil {
		s.mu.RUnlock()
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	recordCount := len(s.state.Records)
	sourceRefCount := len(s.state.SourceRefs)
	s.mu.RUnlock()
	if err != nil {
		return err
	}

	if err := taskdb.WriteProjection(s.path, data); err != nil {
		return err
	}

	s.logger.Debug("state saved", "path", s.path, "records", recordCount, "source_refs", sourceRefCount)
	return nil
}

func (s *Store) Reset() error {
	s.mu.Lock()
	s.operations = nil
	s.operationStarts = nil
	retained := make([]TaskRecord, 0)
	for _, record := range s.state.Records {

		record.State = "active"
		record.Reason = ""
		record.DoneAt = ""
		if record.ManualLifecycle == nil {
			record.SourceRefIDs = nil
		}
		record.Snapshot = protocol.Task{}
		retained = append(retained, record)
	}
	s.state = persistedState{Version: stateVersion, NextTaskID: s.state.NextTaskID, Records: retained, SourceRefs: []SourceRefRecord{}, Sources: []protocol.SourceStatus{}}
	s.items = projectTasks(s.state)
	s.bumpRevisionLocked()
	s.mu.Unlock()

	if err := s.Save(); err != nil {
		return err
	}
	s.logger.Info("state reset", "path", s.path, "retained_records", len(retained))
	return nil
}

func recordByID(records []TaskRecord, id string) *TaskRecord {
	for i := range records {
		if records[i].ID == id {
			return &records[i]
		}
	}
	return nil
}

func sourceRefAcknowledgementCursor(ref protocol.SourceRef) string {
	if ref.Acknowledgement == nil {
		return ""
	}
	return ref.Acknowledgement.Cursor
}

func (s *Store) Acknowledge(itemID string) error {
	previous := TaskAckState{}
	s.mu.Lock()
	changed := false
	ackAt := time.Now().UTC().Format(time.RFC3339)
	for i := range s.state.Records {
		if fmt.Sprint(s.state.Records[i].NumericID) != itemID {
			continue
		}
		for _, sourceRef := range s.state.Records[i].Snapshot.SourceRefs {
			if latest := sourceRefAcknowledgementCursor(sourceRef); latest != "" && latest > ackAt {
				ackAt = latest
			}
		}
		previous = s.state.Records[i].Ack
		s.state.Records[i].Ack.Cursor = ackAt
		s.state.Records[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		changed = true
		break
	}
	if changed {
		s.items = projectTasks(s.state)
		s.bumpRevisionLocked()
	}
	s.mu.Unlock()

	if changed {
		if err := s.Save(); err != nil {
			s.mu.Lock()
			for i := range s.state.Records {
				if fmt.Sprint(s.state.Records[i].NumericID) == itemID && s.state.Records[i].Ack.Cursor == ackAt {
					s.state.Records[i].Ack = previous
				}
			}
			s.items = projectTasks(s.state)
			s.bumpRevisionLocked()
			s.mu.Unlock()
			return fmt.Errorf("persist acknowledgement: %w", err)
		}
	}
	return nil
}

func (s *Store) Tasks() []protocol.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]protocol.Task, len(s.items))
	copy(items, s.items)
	return items
}

// Snapshot reads the served projection and its revision together. Reading them
// separately can label an old task list with a newer mutation's revision, which
// prevents frontends from recognizing a delayed response as stale.
func (s *Store) Snapshot() ([]protocol.Task, []protocol.SourceStatus, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]protocol.Task, len(s.items))
	for i, task := range s.items {
		tasks[i] = cloneTask(task)
	}
	sources := append([]protocol.SourceStatus{}, s.state.Sources...)
	return tasks, sources, s.revision
}

// CollectionTasks includes retained work items even when they disappeared from
// collection. Providers must still resolve them, and missing active work must
// not silently stop blocking automatic completion of an authored task.
func (s *Store) CollectionTasks() []protocol.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Provider resolution must see source-derived state even when the local
	// dashboard is Done, so providers continue checking for new work.
	raw := projectTaskRecords(s.state, true, false)
	items := make([]protocol.Task, len(raw))
	byTaskID := map[int]int{}
	for i, task := range raw {
		items[i] = cloneTask(task)
		byTaskID[task.ID] = i
	}
	byRecord := map[string]int{}
	for _, record := range s.state.Records {
		if i, ok := byTaskID[record.NumericID]; ok {
			byRecord[record.ID] = i
		}
	}
	// Adopted notes remain tracking roots after Done display retention expires.
	// Keep their cached terminal facts available to bound-source resolvers instead
	// of querying all archived work again on every refresh.
	boundRecords := map[string]bool{}
	for _, ref := range s.state.SourceRefs {
		if ref.Active && ref.Snapshot.Authored && len(ref.Snapshot.Bindings) > 0 {
			boundRecords[ref.TaskRecordID] = true
		}
	}
	for _, record := range s.state.Records {
		if _, present := byRecord[record.ID]; present || !boundRecords[record.ID] {
			continue
		}
		task := cloneTask(record.Snapshot)
		task.TrackingOnly = true
		task.ID = record.NumericID
		task.SourceRefs = nil
		task.Muted = false
		if record.State == "done" {
			task.Attention = "done"
			task.DoneAt = record.DoneAt
		}
		for _, ref := range s.state.SourceRefs {
			if ref.TaskRecordID == record.ID && (ref.Active || ref.Snapshot.RetainInactive) {
				task.SourceRefs = append(task.SourceRefs, cloneSourceRefs([]protocol.SourceRef{ref.Snapshot})...)
				task.Muted = task.Muted || (ref.Active && ref.Snapshot.Authored && ref.Snapshot.Muted)
			}
		}
		byRecord[record.ID] = len(items)
		items = append(items, task)
	}
	for _, ref := range s.state.SourceRefs {
		i, ok := byRecord[ref.TaskRecordID]
		if !ok || ref.Active || !ref.Snapshot.RetainInactive || !authoritativeRef(ref.Snapshot) || ref.Snapshot.Lifecycle != protocol.SourceRefLifecycleWorkItem {
			continue
		}
		items[i].SourceRefs = mergeSourceRefs(items[i].SourceRefs, cloneSourceRefs([]protocol.SourceRef{ref.Snapshot}))
	}
	return items
}

func (s *Store) SetSources(sources []protocol.SourceStatus) {
	s.mu.Lock()
	if slices.Equal(s.state.Sources, sources) && !s.saveFailed {
		s.mu.Unlock()
		return
	}
	s.state.Sources = make([]protocol.SourceStatus, len(sources))
	copy(s.state.Sources, sources)
	s.bumpRevisionLocked()
	s.mu.Unlock()

	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.mu.RLock()
	failed := s.saveFailed
	version, nextTaskID := s.state.Version, s.state.NextTaskID
	statuses := append([]protocol.SourceStatus{}, s.state.Sources...)
	s.mu.RUnlock()
	if failed {
		if err := s.saveProjectionLocked(); err != nil {
			s.logger.Warn("could not retry state persistence", "path", s.path, "error", err)
		}
		return
	}
	if err := taskdb.WriteProjectionMetadata(s.path, version, nextTaskID, statuses); err != nil {
		s.mu.Lock()
		s.saveFailed = true
		s.mu.Unlock()
		s.logger.Warn("could not save source status", "path", s.path, "error", err)
	}
}

func (s *Store) Sources() []protocol.SourceStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sources := make([]protocol.SourceStatus, len(s.state.Sources))
	copy(sources, s.state.Sources)
	return sources
}

func (s *Store) Records() []TaskRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.effectiveRecordsLocked()
}

func (s *Store) SourceRefs() []SourceRefRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	refs := make([]SourceRefRecord, len(s.state.SourceRefs))
	copy(refs, s.state.SourceRefs)
	return refs
}

func (s *Store) Revision() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

// NotifyChange wakes subscribers for volatile publication state changes. It
// does not change or rewrite the persisted task projection.
func (s *Store) NotifyChange() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bumpRevisionLocked()
}

func (s *Store) WaitForRevision(ctx context.Context, after int64) int64 {
	for {
		s.mu.Lock()
		if s.revision > after {
			revision := s.revision
			s.mu.Unlock()
			return revision
		}
		if s.notify == nil {
			s.notify = make(chan struct{})
		}
		notify := s.notify
		s.mu.Unlock()

		select {
		case <-notify:
			continue
		case <-ctx.Done():
			return s.Revision()
		}
	}
}

func (s *Store) bumpRevisionLocked() {
	s.revision++
	if s.notify == nil {
		s.notify = make(chan struct{})
		return
	}
	close(s.notify)
	s.notify = make(chan struct{})
}

func (s *Store) Summary() protocol.Summary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return protocol.SummarizeTasks(s.items)
}

func reconcileState(previous persistedState, observed []protocol.Task, now time.Time) persistedState {
	return reconcileStateForSources(previous, observed, now, nil)
}

func reconcileStateForSources(previous persistedState, observed []protocol.Task, now time.Time, sourceScope map[string]bool) persistedState {
	if validateAuthoredLinks(previous) != nil {
		return previous // Requires an explicit repair, never an implicit history split.
	}
	for _, task := range observed {
		if len(authoredIdentities(task.SourceRefs)) > 1 {
			return previous
		}
	}
	state := detachReplacedBindings(previous, observed)
	owners := recordAuthoredIdentities(state)
	state.Version = stateVersion
	nowText := now.Format(time.RFC3339)
	if state.Records == nil {
		state.Records = []TaskRecord{}
	}
	if state.SourceRefs == nil {
		state.SourceRefs = []SourceRefRecord{}
	}

	recordsByID := map[string]*TaskRecord{}
	recordsByNumericID := map[int]*TaskRecord{}
	recordsBySourceRef := map[string]*TaskRecord{}
	recordsByKey := map[string]*TaskRecord{}
	indexRecords := func() {
		recordsByID = map[string]*TaskRecord{}
		recordsByNumericID = map[int]*TaskRecord{}
		recordsBySourceRef = map[string]*TaskRecord{}
		recordsByKey = map[string]*TaskRecord{}
		for i := range state.Records {
			record := &state.Records[i]
			if record.NumericID > state.NextTaskID {
				state.NextTaskID = record.NumericID
			}
			recordsByID[record.ID] = record
			recordsByNumericID[record.NumericID] = record
			if record.CanonicalKey != "" {
				recordsByKey[record.CanonicalKey] = record
			}
			for _, id := range record.SourceRefIDs {
				recordsBySourceRef[id] = record
			}
		}
	}
	indexRecords()

	for i := range state.SourceRefs {
		if sourceScope == nil || sourceScope[state.SourceRefs[i].Source] {
			state.SourceRefs[i].Active = false
		}
	}
	sourceRefsByID := map[string]int{}
	for i := range state.SourceRefs {
		sourceRefsByID[state.SourceRefs[i].ID] = i
	}

	for _, task := range workspaceTerminalsLast(observed) {
		task = taskWithSourceSignals(task)
		var record *TaskRecord
		if isWorkspaceTerminal(task) {
			ref := task.SourceRefs[0]
			record = attachWorkspaceTerminal(&ref, state.SourceRefs, sourceRefsByID, recordsByID, recordsByKey, owners)
			task.SourceRefs = []protocol.SourceRef{ref}
		}
		resourceOnly := record != nil
		key := canonicalTaskKey(task)
		if record == nil {
			record = matchingRecord(task, key, recordsByNumericID, recordsBySourceRef, recordsByKey, owners)
		}
		if record == nil {
			state.NextTaskID++
			record = &TaskRecord{
				ID:           fmt.Sprintf("task:%d", state.NextTaskID),
				NumericID:    state.NextTaskID,
				CanonicalKey: key,
				Kind:         recordKind(task, key),
				State:        "active",
				FirstSeen:    nowText,
			}
			state.Records = append(state.Records, *record)
			indexRecords()
			record = &state.Records[len(state.Records)-1]
		} else if !resourceOnly && key != "" && record.CanonicalKey == "" {
			record.CanonicalKey = key
		}
		if record.CanonicalKey != "" {
			recordsByKey[record.CanonicalKey] = record
		}

		owners[record.ID] = mergeStringSet(owners[record.ID], authoredIdentities(task.SourceRefs))
		record.LastSeen = nowText
		record.UpdatedAt = nowText
		record.SourceRefIDs = mergeStringSet(record.SourceRefIDs, sourceRefIDs(task.SourceRefs))
		authoritative := taskHasAuthoritativeSource(task)
		if !resourceOnly {
			if sourceScope == nil && authoritative {
				record.Snapshot = task
			} else {
				record.Snapshot = mergeTasks(record.Snapshot, task)
			}
		}
		if authoritative && !resourceOnly {
			if task.Attention == "done" {
				record.State = "done"
				record.DoneAt = firstNonEmpty(record.DoneAt, task.DoneAt, nowText)
				record.Reason = task.Reason
			} else {
				record.State = "active"
				record.DoneAt = ""
				record.Reason = ""
			}
		}

		for _, sourceRef := range task.SourceRefs {
			if sourceRef.ID == "" {
				continue
			}
			refIndex, found := sourceRefsByID[sourceRef.ID]
			if !found {
				state.SourceRefs = append(state.SourceRefs, SourceRefRecord{ID: sourceRef.ID, FirstSeen: nowText})
				refIndex = len(state.SourceRefs) - 1
				sourceRefsByID[sourceRef.ID] = refIndex
			}
			refRecord := &state.SourceRefs[refIndex]
			if sourceRef.Signal == "" {
				sourceRef.Signal = task.Attention
			}
			refRecord.Source = sourceRef.Source
			refRecord.Kind = sourceRef.Kind
			refRecord.TaskRecordID = record.ID
			refRecord.LastSeen = nowText
			refRecord.ObservedAt = nowText
			refRecord.Active = true
			if refRecord.Snapshot.FallbackLinkApplied && sourceRef.FallbackLinkTarget != "" && sourceRef.FallbackLinkTarget == refRecord.Snapshot.FallbackLinkTarget {
				// A successfully adopted ref keeps its resolved join on later
				// observations; reintroducing the rejected branch would bridge owners.
				sourceRef.LinkingKeys = refRecord.Snapshot.LinkingKeys
				sourceRef.FallbackLinkApplied = true
				sourceRef.FallbackLinkBlocked = false
			}
			refRecord.Snapshot = sourceRef
			recordsBySourceRef[sourceRef.ID] = record
		}
	}

	demotedRecords := recomputeDerivedCanonicalKeys(state.Records, state.SourceRefs)
	resetDemotedRecordLifecycles(state.Records, demotedRecords)
	state = relinkState(state)
	updateRecordLifecycles(state.Records, state.SourceRefs, nowText)

	for i := range state.Records {
		record := &state.Records[i]
		if record.State != "active" || hasActiveSourceRef(*record, state.SourceRefs) {
			continue
		}
		if hasKnownLifecycleSource(*record, state.SourceRefs, protocol.SourceRefLifecycleWorkspace) && !hasLifecycleSource(*record, state.SourceRefs, protocol.SourceRefLifecycleWorkItem) {
			record.State = "done"
			record.DoneAt = nowText
			record.Reason = "workspace closed"
			record.UpdatedAt = nowText
		}
	}

	return state
}

func relinkState(state persistedState) persistedState {
	owners := recordAuthoredIdentities(state)
	groups := sourceRefLinkGroups(state.SourceRefs)
	blocked := blockedLinkRecords(owners, groups)
	if applyLinkFallbacks(&state, owners, blocked) {
		groups = sourceRefLinkGroups(state.SourceRefs)
		blocked = blockedLinkRecords(owners, groups)
	}
	for _, group := range groups {
		ids := uniqueTaskRecordIDs(group)
		if !containsBlockedRecord(ids, blocked) {
			state = mergeRelatedRecords(state, ids)
		}
	}
	state = relinkHistoricalWorkspaceBranches(state, blocked)

	byCanonicalKey := map[string][]string{}
	for _, record := range state.Records {
		if record.CanonicalKey != "" && !blocked[record.ID] {
			byCanonicalKey[record.CanonicalKey] = append(byCanonicalKey[record.CanonicalKey], record.ID)
		}
	}
	keys := make([]string, 0, len(byCanonicalKey))
	for key := range byCanonicalKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		state = mergeRelatedRecords(state, byCanonicalKey[key])
	}
	return state
}

func mergeRelatedRecords(state persistedState, recordIDs []string) persistedState {
	if len(recordIDs) < 2 || len(combinedAuthoredIdentities(recordAuthoredIdentities(state), recordIDs)) > 1 {
		return state
	}
	winnerID := winningRecordID(state.Records, recordIDs)
	if winnerID == "" {
		return state
	}
	for i := range state.SourceRefs {
		if containsString(recordIDs, state.SourceRefs[i].TaskRecordID) {
			state.SourceRefs[i].TaskRecordID = winnerID
		}
	}
	state.Records = mergeTaskRecords(state.Records, recordIDs, winnerID, state.SourceRefs)
	return state
}

func recomputeDerivedCanonicalKeys(records []TaskRecord, refs []SourceRefRecord) map[string]bool {
	demoted := map[string]bool{}
	for i := range records {
		record := &records[i]
		if record.CanonicalKey == "" {
			continue
		}
		active := activeSourceRefRecordsForRecord(record.ID, refs)
		if canonicalKeyPresent(record.CanonicalKey, active) || !hasAuthorityDemotion(record.ID, refs) {
			continue
		}
		snapshots := make([]protocol.SourceRef, 0, len(active))
		for _, ref := range active {
			snapshots = append(snapshots, ref.Snapshot)
		}
		record.CanonicalKey = canonicalTaskKey(protocol.Task{SourceRefs: snapshots})
		demoted[record.ID] = true
	}
	return demoted
}

func resetDemotedRecordLifecycles(records []TaskRecord, demoted map[string]bool) {
	for i := range records {
		if demoted[records[i].ID] {
			records[i].State = "active"
			records[i].DoneAt = ""
			records[i].Reason = ""
		}
	}
}

func hasAuthorityDemotion(recordID string, refs []SourceRefRecord) bool {
	informationalEntities := map[string]bool{}
	for _, ref := range refs {
		if ref.TaskRecordID == recordID && ref.Active && ref.Snapshot.Role == protocol.SourceRefRoleInformational && ref.Snapshot.EntityID != "" {
			informationalEntities[ref.Snapshot.Source+"\x00"+ref.Snapshot.EntityID] = true
		}
	}
	for _, ref := range refs {
		if ref.TaskRecordID == recordID && !ref.Active && authoritativeRef(ref.Snapshot) && informationalEntities[ref.Snapshot.Source+"\x00"+ref.Snapshot.EntityID] {
			return true
		}
	}
	return false
}

func canonicalKeyPresent(key string, refs []SourceRefRecord) bool {
	for _, ref := range refs {
		if ref.Snapshot.CanonicalKey == key || containsString(ref.Snapshot.LinkingKeys, key) {
			return true
		}
	}
	return false
}

func sourceRefLinkGroups(refs []SourceRefRecord) [][]SourceRefRecord {
	keys := make([][]string, len(refs))
	for i := range refs {
		if refs[i].Active && refs[i].TaskRecordID != "" && authoritativeRef(refs[i].Snapshot) {
			keys[i] = linkKeysForSourceRef(refs[i].Snapshot)
		}
	}
	groups := make([][]SourceRefRecord, 0)
	used := make([]bool, len(refs))
	for i := range refs {
		if used[i] || !refs[i].Active || refs[i].TaskRecordID == "" || !authoritativeRef(refs[i].Snapshot) {
			continue
		}
		group := make([]SourceRefRecord, 0)
		queue := []int{i}
		used[i] = true
		for len(queue) > 0 {
			idx := queue[0]
			queue = queue[1:]
			group = append(group, refs[idx])
			for j := range refs {
				if used[j] || !refs[j].Active || refs[j].TaskRecordID == "" || !authoritativeRef(refs[j].Snapshot) {
					continue
				}
				if refs[idx].TaskRecordID == refs[j].TaskRecordID || matchesAnyString(keys[idx], keys[j]) {
					used[j] = true
					queue = append(queue, j)
				}
			}
		}
		groups = append(groups, group)
	}
	return groups
}

// relinkHistoricalWorkspaceBranches lets a removed standalone worktree preserve
// its repository/branch association while its task remains open. Registered
// membership is never task ownership, including hints retained before removal.
// Ambiguous historical branches are deliberately ignored.
func relinkHistoricalWorkspaceBranches(state persistedState, blocked map[string]bool) persistedState {
	for _, group := range historicalWorkspaceBranchGroups(state.SourceRefs) {
		if !containsBlockedRecord(group, blocked) {
			state = mergeRelatedRecords(state, group)
		}
	}
	return state
}

func historicalWorkspaceBranchGroups(refs []SourceRefRecord) [][]string {
	activeWorkspaceRecords := map[string]bool{}
	for _, ref := range refs {
		if ref.Active && ref.TaskRecordID != "" && authoritativeRef(ref.Snapshot) && ref.Snapshot.Lifecycle == protocol.SourceRefLifecycleWorkspace {
			activeWorkspaceRecords[ref.TaskRecordID] = true
		}
	}

	targetsByBranch := map[string]map[string]bool{}
	for _, ref := range refs {
		if ref.Active || !activeWorkspaceRecords[ref.TaskRecordID] || !authoritativeRef(ref.Snapshot) || ref.Snapshot.Lifecycle != protocol.SourceRefLifecycleWorkspace || strings.TrimSpace(ref.Snapshot.WorkspaceID) != "" {
			continue
		}
		for _, key := range branchLinkKeys(ref.Snapshot) {
			if targetsByBranch[key] == nil {
				targetsByBranch[key] = map[string]bool{}
			}
			targetsByBranch[key][ref.TaskRecordID] = true
		}
	}

	keys := make([]string, 0, len(targetsByBranch))
	for key := range targetsByBranch {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var candidates [][]string
	for _, key := range keys {
		targets := targetsByBranch[key]
		if len(targets) != 1 {
			continue
		}
		targetID := ""
		for id := range targets {
			targetID = id
		}
		recordIDs := []string{targetID}
		for _, ref := range refs {
			if !ref.Active || ref.TaskRecordID == "" || ref.TaskRecordID == targetID || !authoritativeRef(ref.Snapshot) || ref.Snapshot.Lifecycle != protocol.SourceRefLifecycleWorkItem {
				continue
			}
			if containsString(branchLinkKeys(ref.Snapshot), key) {
				recordIDs = append(recordIDs, ref.TaskRecordID)
			}
		}
		candidates = append(candidates, recordIDs)
	}
	// A single contributor may bridge different historical branches. Qualify
	// all proposed unions together, not one lexical branch at a time.
	var groups [][]string
	for len(candidates) > 0 {
		group := candidates[0]
		candidates = candidates[1:]
		for i := 0; i < len(candidates); {
			if matchesAnyString(group, candidates[i]) {
				group = mergeStringSet(group, candidates[i])
				candidates = append(candidates[:i], candidates[i+1:]...)
				i = 0
			} else {
				i++
			}
		}
		groups = append(groups, group)
	}
	return groups
}

func branchLinkKeys(ref protocol.SourceRef) []string {
	keys := make([]string, 0)
	for _, key := range linkKeysForSourceRef(ref) {
		if strings.HasPrefix(key, "branch:") {
			keys = append(keys, key)
		}
	}
	return keys
}

func linkKeysForSourceRef(ref protocol.SourceRef) []string {
	if !authoritativeRef(ref) {
		return nil
	}
	keys := make([]string, 0, len(ref.LinkingKeys)+1)
	if ref.ID != "" {
		keys = append(keys, ref.Binding().LinkingKey())
	}
	seen := map[string]bool{}
	for _, key := range ref.LinkingKeys {
		key = strings.TrimSpace(key)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	// Canonical-only sources can be selected when creating a workspace.
	// Match that retained association without broadening explicit-link or
	// concrete resource-lifetime ownership.
	if len(seen) == 0 && ref.BindingKey == "" {
		if canonical := strings.TrimSpace(ref.CanonicalKey); canonical != "" {
			keys = append(keys, canonical)
		}
	}
	return keys
}

func uniqueTaskRecordIDs(group []SourceRefRecord) []string {
	ids := make([]string, 0)
	seen := map[string]bool{}
	for _, ref := range group {
		if ref.TaskRecordID == "" || seen[ref.TaskRecordID] {
			continue
		}
		seen[ref.TaskRecordID] = true
		ids = append(ids, ref.TaskRecordID)
	}
	return ids
}

func winningRecordID(records []TaskRecord, ids []string) string {
	var winner *TaskRecord
	for i := range records {
		if !containsString(ids, records[i].ID) {
			continue
		}
		if winner == nil || recordMergeRank(records[i]) < recordMergeRank(*winner) || (recordMergeRank(records[i]) == recordMergeRank(*winner) && records[i].NumericID < winner.NumericID) {
			winner = &records[i]
		}
	}
	if winner == nil {
		return ""
	}
	return winner.ID
}

func recordMergeRank(record TaskRecord) int {
	switch {
	case linking.IsMarkKey(record.CanonicalKey):
		return 0
	case strings.HasPrefix(record.CanonicalKey, "workspace:"):
		return 1
	default:
		return 2
	}
}

func mergeTaskRecords(records []TaskRecord, ids []string, winnerID string, refs []SourceRefRecord) []TaskRecord {
	if len(combinedAuthoredIdentities(recordAuthoredIdentities(persistedState{Records: records, SourceRefs: refs}), ids)) > 1 {
		return records
	}
	merged := make([]TaskRecord, 0, len(records))
	winnerRecord := recordByID(records, winnerID)
	if winnerRecord == nil {
		return records
	}
	winner := *winnerRecord
	var loserSnapshots []protocol.Task
	for _, record := range records {
		if record.ID == winnerID {
			continue
		}
		if containsString(ids, record.ID) {
			loserSnapshots = append(loserSnapshots, record.Snapshot)
			winner.AgentReviewPending = winner.AgentReviewPending || record.AgentReviewPending
			if winner.Ack.Cursor == "" {
				winner.Ack = record.Ack
			}
			continue
		}
		merged = append(merged, record)
	}
	for _, snapshot := range loserSnapshots {
		winner.Snapshot = mergeTasks(winner.Snapshot, snapshot)
	}
	winner.SourceRefIDs = sourceRefIDsForRecord(winnerID, refs)
	merged = append(merged, winner)
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].NumericID < merged[j].NumericID })
	return merged
}

func updateRecordLifecycles(records []TaskRecord, sourceRefs []SourceRefRecord, nowText string) {
	for i := range records {
		decision := evaluateLifecycle(records[i], sourceRefs)
		workItems := decision.workItems
		if len(workItems) == 0 {
			continue
		}
		fallback := records[i].Snapshot.Attention
		records[i].AgentReviewPending = decision.evidence.NextReviewPending
		if decision.evidence.SourceState == "done" {
			records[i].State = "done"
			records[i].DoneAt = firstNonEmpty(completionTimestamp(workItems), records[i].DoneAt, nowText)
			records[i].Reason = firstDoneReason(workItems, fallback)
			records[i].UpdatedAt = nowText
			continue
		}
		records[i].State = "active"
		records[i].DoneAt = ""
		records[i].Reason = ""
	}
}

func lifecycleWorkItems(refs []SourceRefRecord) []SourceRefRecord {
	hasPrimary := false
	for _, ref := range refs {
		if ref.Snapshot.Lifecycle == protocol.SourceRefLifecycleWorkItem && ref.Snapshot.Authority == protocol.SourceRefAuthorityPrimary {
			hasPrimary = true
			break
		}
	}
	selected := make([]SourceRefRecord, 0)
	for _, ref := range refs {
		if ref.Snapshot.Lifecycle != protocol.SourceRefLifecycleWorkItem {
			continue
		}
		if hasPrimary && ref.Snapshot.Authority != protocol.SourceRefAuthorityPrimary {
			continue
		}
		if !hasPrimary && ref.Snapshot.Authority == protocol.SourceRefAuthorityNone {
			continue
		}
		selected = append(selected, ref)
	}
	return selected
}

func completionTimestamp(refs []SourceRefRecord) string {
	for _, ref := range refs {
		if value := strings.TrimSpace(ref.Snapshot.Metadata["completed_at"]); value != "" {
			return value
		}
	}
	return ""
}

func activeSourceRefRecordsForRecord(recordID string, refs []SourceRefRecord) []SourceRefRecord {
	active := make([]SourceRefRecord, 0)
	for _, ref := range refs {
		if ref.TaskRecordID == recordID && ref.Active && authoritativeRef(ref.Snapshot) {
			active = append(active, ref)
		}
	}
	return active
}

func firstDoneReason(refs []SourceRefRecord, fallback string) string {
	for _, ref := range refs {
		if sourceSignal(ref.Snapshot, fallback) == "done" && ref.Snapshot.Status != "" {
			return ref.Snapshot.Status
		}
	}
	return "done"
}

func sourceRefIDsForRecord(recordID string, refs []SourceRefRecord) []string {
	ids := make([]string, 0)
	for _, ref := range refs {
		if ref.TaskRecordID == recordID && ref.ID != "" {
			ids = append(ids, ref.ID)
		}
	}
	return mergeStringSet(nil, ids)
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func containsBlockedRecord(ids []string, blocked map[string]bool) bool {
	for _, id := range ids {
		if blocked[id] {
			return true
		}
	}
	return false
}

func matchingRecord(task protocol.Task, key string, byNumericID map[int]*TaskRecord, bySourceRef map[string]*TaskRecord, byKey map[string]*TaskRecord, owners map[string][]string) *TaskRecord {
	incoming := authoredIdentities(task.SourceRefs)
	compatible := func(record *TaskRecord) bool {
		return record != nil && len(mergeStringSet(slices.Clone(owners[record.ID]), incoming)) <= 1
	}
	// Stable source ownership takes precedence over a coincidental shared key.
	for _, sourceRef := range task.SourceRefs {
		if authoritativeRef(sourceRef) {
			if record := bySourceRef[sourceRef.ID]; compatible(record) {
				return record
			}
		}
	}
	if task.TargetTaskID != 0 {
		if record := byNumericID[task.TargetTaskID]; compatible(record) {
			return record
		}
	}
	if key != "" {
		if record := byKey[key]; compatible(record) &&
			(len(owners[record.ID]) == 0 || len(incoming) > 0) {
			return record
		}
	}
	return nil
}

func mergeTasks(left, right protocol.Task) protocol.Task {
	left.Activity = protocol.MergeActivity(left.Activity, right.Activity)
	if attentionRank(right.Attention) > attentionRank(left.Attention) || left.Title == "" {
		left.Kind = right.Kind
		left.Title = right.Title
		left.Repo = right.Repo
		left.URL = right.URL
		left.Attention = right.Attention
		left.Reason = right.Reason
		left.DoneAt = right.DoneAt
		left.Metadata = right.Metadata
	}
	left.SourceRefs = mergeSourceRefs(left.SourceRefs, right.SourceRefs)
	return left
}

func taskWithSourceSignals(task protocol.Task) protocol.Task {
	for i := range task.SourceRefs {
		if authoritativeRef(task.SourceRefs[i]) && task.SourceRefs[i].Signal == "" {
			task.SourceRefs[i].Signal = task.Attention
		}
	}
	return task
}

func sourceSignal(ref protocol.SourceRef, fallback string) string {
	if !authoritativeRef(ref) {
		return ""
	}
	if ref.Signal != "" {
		return ref.Signal
	}
	return fallback
}

func authoritativeRef(ref protocol.SourceRef) bool {
	return ref.Role == protocol.SourceRefRoleAuthoritative
}

func hasAuthoritativeProtocolRef(refs []protocol.SourceRef) bool {
	for _, ref := range refs {
		if authoritativeRef(ref) {
			return true
		}
	}
	return false
}

func projectTasks(state persistedState) []protocol.Task {
	return projectTaskRecords(state, false, true)
}

func projectTaskRecords(state persistedState, includeHidden, applyManual bool) []protocol.Task {
	activeSourceRefsByRecord := map[string][]protocol.SourceRef{}
	doneSourceRefsByRecord := map[string][]protocol.SourceRef{}
	for _, ref := range state.SourceRefs {
		if ref.TaskRecordID == "" || ref.ID == "" || ref.Snapshot.ID == "" {
			continue
		}
		if ref.Active {
			activeSourceRefsByRecord[ref.TaskRecordID] = append(activeSourceRefsByRecord[ref.TaskRecordID], ref.Snapshot)
		}
		if ref.Active || ref.Snapshot.RetainInactive {
			doneSourceRefsByRecord[ref.TaskRecordID] = append(doneSourceRefsByRecord[ref.TaskRecordID], ref.Snapshot)
		}
	}

	tasks := make([]protocol.Task, 0, len(state.Records))
	for _, record := range state.Records {
		refs := activeSourceRefsByRecord[record.ID]
		if applyManual && record.ManualLifecycle != nil {
			// Keep local decisions on terminal source rows whose provider only
			// retains completion for a short window. No active resource can
			// inherit this history in place of its own provider identity.
			if record.State == "done" && !hasAuthoritativeProtocolRef(refs) {
				refs = doneSourceRefsByRecord[record.ID]
			}
			record = effectiveLifecycle(record, refs)
		}
		if record.State == "done" && olderThan(record.DoneAt, doneTaskDisplayRetention) && !hasUnresolvedWorkspace(activeSourceRefsByRecord[record.ID]) {
			continue
		}
		task := cloneTask(record.Snapshot)
		task.ID = record.NumericID
		task.AgentReviewPending = record.AgentReviewPending
		task.ManualDone = applyManual && record.ManualLifecycle != nil && record.State == "done"
		task.LocalAgentReview = applyManual && record.ManualLifecycle != nil && record.ManualLifecycle.Review
		if record.ManualLifecycle == nil || !applyManual {
			refs = activeSourceRefsByRecord[record.ID]
		}
		if record.State == "done" {
			refs = doneSourceRefsByRecord[record.ID]
		} else {
			for _, ref := range refs {
				if authoritativeRef(ref) && ref.Authored && ref.AgentReview {
					// Keep the completion evidence visible alongside the handoff,
					// without reviving historical runtime resources or activity.
					for _, retained := range doneSourceRefsByRecord[record.ID] {
						if retained.Lifecycle == protocol.SourceRefLifecycleWorkItem && retained.Signal == "done" {
							refs = mergeSourceRefs(refs, []protocol.SourceRef{retained})
						}
					}
					break
				}
			}
		}
		if !hasAuthoritativeProtocolRef(refs) {
			continue
		}
		task.TargetTaskID = 0
		if record.State != "done" && task.Attention == "done" {
			task.Attention, task.Reason, task.DoneAt = "", "", ""
		}
		task.SourceRefs = cloneSourceRefs(sortSourceRefs(mergeSourceRefs(nil, refs)))
		task.Muted = false
		for _, ref := range refs {
			if authoritativeRef(ref) && ref.Authored && ref.Muted {
				task.Muted = true
			}
		}
		if title := preferredTitle(refs); title != "" {
			task.Title = title
		}
		if record.State == "done" {
			task.Attention = "done"
			task.DoneAt = record.DoneAt
			if record.Reason != "" {
				task.Reason = record.Reason
			}
		}
		task.Activity = protocol.ActivityIdle
		if record.State != "done" {
			task.Activity = protocol.SourceRefsActivity(activeSourceRefsByRecord[record.ID])
		}
		if record.Ack.Cursor != "" {
			task.AcknowledgementCursor = record.Ack.Cursor
		}
		projected, visible := protocol.ProjectAttention(task, nil)
		if !visible {
			if !includeHidden {
				continue
			}
			// Hidden active work still participates in normal collection and
			// acknowledgements. TrackingOnly is reserved for archived bindings.
		} else {
			task = projected
		}
		tasks = append(tasks, task)
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	return tasks
}

// Only current workspace resources may extend done-task visibility. Historical
// retained refs must not keep a task visible after its workspace is removed.
func hasUnresolvedWorkspace(refs []protocol.SourceRef) bool {
	for _, ref := range refs {
		if ref.ProvidesWorkspace && strings.TrimSpace(ref.Path) != "" {
			return len(cleanup.Unresolved(protocol.Task{SourceRefs: refs})) > 0
		}
	}
	return false
}

func preferredTitle(refs []protocol.SourceRef) string {
	title := ""
	bestOrder := int(^uint(0) >> 1)
	for _, ref := range refs {
		if !authoritativeRef(ref) || !ref.Presentation.PreferTitle || strings.TrimSpace(ref.Title) == "" {
			continue
		}
		if ref.Presentation.TitleOrder == nil {
			if title == "" {
				title = ref.Title
			}
			continue
		}
		if *ref.Presentation.TitleOrder < bestOrder {
			title = ref.Title
			bestOrder = *ref.Presentation.TitleOrder
		}
	}
	return title
}

func taskHasAuthoritativeSource(task protocol.Task) bool {
	return hasAuthoritativeProtocolRef(task.SourceRefs)
}

func cloneTask(task protocol.Task) protocol.Task {
	task.SourceRefs = cloneSourceRefs(task.SourceRefs)
	if task.Metadata != nil {
		task.Metadata = cloneMetadata(task.Metadata)
	}
	return task
}

func cloneSourceRefs(sourceRefs []protocol.SourceRef) []protocol.SourceRef {
	cloned := make([]protocol.SourceRef, len(sourceRefs))
	for i, sourceRef := range sourceRefs {
		cloned[i] = sourceRef
		cloned[i].ActionableSignals = slices.Clone(sourceRef.ActionableSignals)
		if sourceRef.LowPriorityBaseline != nil {
			cloned[i].LowPriorityBaseline = make(map[string][]string, len(sourceRef.LowPriorityBaseline))
			for id, signals := range sourceRef.LowPriorityBaseline {
				cloned[i].LowPriorityBaseline[id] = slices.Clone(signals)
			}
		}
		cloned[i].Bindings = append([]protocol.SourceBinding(nil), sourceRef.Bindings...)
		cloned[i].LinkingKeys = append([]string(nil), sourceRef.LinkingKeys...)
		cloned[i].CleanupIssues = append([]string(nil), sourceRef.CleanupIssues...)
		cloned[i].Presentation.PortForwards = append([]protocol.PortForward(nil), sourceRef.Presentation.PortForwards...)
		if sourceRef.Metadata != nil {
			cloned[i].Metadata = cloneMetadata(sourceRef.Metadata)
		}
		if sourceRef.Acknowledgement != nil {
			acknowledgement := *sourceRef.Acknowledgement
			cloned[i].Acknowledgement = &acknowledgement
		}
	}
	return cloned
}

func cloneMetadata(metadata map[string]string) map[string]string {
	cloned := make(map[string]string, len(metadata))
	for key, value := range metadata {
		cloned[key] = value
	}
	return cloned
}

func canonicalTaskKey(task protocol.Task) string {
	if ids := authoredIdentities(task.SourceRefs); len(ids) == 1 {
		return ids[0]
	}
	// An alternate-capable observation needs its own record until linking
	// is qualified; canonical matching must not pre-commit its branch join.
	if len(task.SourceRefs) == 1 && task.SourceRefs[0].FallbackLinkTarget != "" {
		return task.SourceRefs[0].ID
	}
	if key := firstLinkingMarkKey(task); key != "" {
		return key
	}
	for _, sourceRef := range task.SourceRefs {
		if !authoritativeRef(sourceRef) {
			continue
		}
		if key := strings.TrimSpace(sourceRef.CanonicalKey); key != "" {
			return key
		}
	}
	for _, sourceRef := range task.SourceRefs {
		if authoritativeRef(sourceRef) && sourceRef.ID != "" {
			return sourceRef.ID
		}
	}
	if task.URL != "" && hasAuthoritativeProtocolRef(task.SourceRefs) {
		return "url:" + task.URL
	}
	return ""
}

func recordKind(task protocol.Task, key string) string {
	if linking.IsMarkKey(key) {
		return "linking_mark"
	}
	if strings.HasPrefix(key, "workspace:") {
		return "workspace"
	}
	return task.Kind
}

func firstLinkingMarkKey(task protocol.Task) string {
	for _, sourceRef := range task.SourceRefs {
		if !authoritativeRef(sourceRef) {
			continue
		}
		for _, key := range sourceRef.LinkingKeys {
			key = strings.TrimSpace(key)
			if linking.IsMarkKey(key) {
				return key
			}
		}
	}
	return ""
}

func matchesAnyString(left []string, right []string) bool {
	for _, l := range left {
		for _, r := range right {
			if l == r {
				return true
			}
		}
	}
	return false
}

func sourceRefIDs(sourceRefs []protocol.SourceRef) []string {
	ids := make([]string, 0, len(sourceRefs))
	for _, sourceRef := range sourceRefs {
		if sourceRef.ID != "" {
			ids = append(ids, sourceRef.ID)
		}
	}
	return ids
}

func mergeStringSet(left, right []string) []string {
	seen := map[string]bool{}
	merged := make([]string, 0, len(left)+len(right))
	for _, value := range append(left, right...) {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		merged = append(merged, value)
	}
	return merged
}

func mergeSourceRefs(left []protocol.SourceRef, right []protocol.SourceRef) []protocol.SourceRef {
	seen := map[string]bool{}
	merged := make([]protocol.SourceRef, 0, len(left)+len(right))
	for _, sourceRef := range append(left, right...) {
		if sourceRef.ID != "" && seen[sourceRef.ID] {
			continue
		}
		merged = append(merged, sourceRef)
		if sourceRef.ID != "" {
			seen[sourceRef.ID] = true
		}
	}
	return merged
}

func sortSourceRefs(refs []protocol.SourceRef) []protocol.SourceRef {
	sort.SliceStable(refs, func(i, j int) bool {
		return refs[i].DisplayOrder < refs[j].DisplayOrder
	})
	return refs
}

func attentionRank(attention string) int {
	switch attention {
	case "immediate":
		return 5
	case "attention":
		return 4
	case "in_progress":
		return 3
	case "done":
		return 2
	case "low_priority":
		return 1
	default:
		return 0
	}
}

func hasActiveSourceRef(record TaskRecord, sourceRefs []SourceRefRecord) bool {
	ids := map[string]bool{}
	for _, id := range record.SourceRefIDs {
		ids[id] = true
	}
	for _, sourceRef := range sourceRefs {
		if ids[sourceRef.ID] && sourceRef.Active && authoritativeRef(sourceRef.Snapshot) {
			return true
		}
	}
	return false
}

func hasLifecycleSource(record TaskRecord, sourceRefs []SourceRefRecord, lifecycle protocol.SourceRefLifecycle) bool {
	ids := map[string]bool{}
	for _, id := range record.SourceRefIDs {
		ids[id] = true
	}
	for _, sourceRef := range sourceRefs {
		if ids[sourceRef.ID] && sourceRef.Active && authoritativeRef(sourceRef.Snapshot) && sourceRef.Snapshot.Lifecycle == lifecycle {
			return true
		}
	}
	return false
}

func hasKnownLifecycleSource(record TaskRecord, sourceRefs []SourceRefRecord, lifecycle protocol.SourceRefLifecycle) bool {
	ids := map[string]bool{}
	for _, id := range record.SourceRefIDs {
		ids[id] = true
	}
	for _, sourceRef := range sourceRefs {
		if ids[sourceRef.ID] && authoritativeRef(sourceRef.Snapshot) && sourceRef.Snapshot.Lifecycle == lifecycle {
			return true
		}
	}
	return false
}

func olderThan(value string, age time.Duration) bool {
	if value == "" {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return false
	}
	return time.Since(parsed) > age
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// RequireAgentReview keeps a failed source write from authorizing completion
// after the observed run settles. Successful source persistence clears it during
// reconciliation. A failed write must be retried before explicit Done.
func (s *Store) RequireAgentReview(taskID int) {
	s.mu.Lock()
	for i := range s.state.Records {
		if s.state.Records[i].NumericID == taskID {
			s.state.Records[i].AgentReviewPending = true
			s.state.Records[i].State, s.state.Records[i].DoneAt = "active", ""
		}
	}
	s.items = projectTasks(s.state)
	s.bumpRevisionLocked()
	s.mu.Unlock()
	if err := s.Save(); err != nil {
		s.logger.Warn("could not save pending agent review", "error", err)
	}
}

// InspectionSnapshot reads retained records (including dashboard-hidden ones)
// and their evidence atomically. Callers must project an explicit allowlist;
// these internal snapshots must never be serialized as a diagnostic export.
func (s *Store) InspectionSnapshot() ([]TaskRecord, []SourceRefRecord, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inspectionRecordsLocked(), s.inspectionSourceRefsLocked(), s.revision
}

func (s *Store) effectiveRecordsLocked() []TaskRecord {
	records := slices.Clone(s.state.Records)
	if slices.ContainsFunc(records, func(record TaskRecord) bool { return record.ManualLifecycle != nil }) {
		active := activeRefsByRecord(s.state.SourceRefs)
		for i, record := range records {
			records[i] = effectiveLifecycle(record, active[record.ID])
		}
	}
	return records
}

func (s *Store) inspectionRecordsLocked() []TaskRecord {
	records := s.effectiveRecordsLocked()
	for i, record := range records {
		records[i].SourceRefIDs = slices.Clone(record.SourceRefIDs)
		records[i].Snapshot = cloneTask(record.Snapshot)
	}
	return records
}

// SourceInspectionSnapshot atomically reads retained native references and cached
// installation-wide source status and current-daemon completed attempts. It never
// collects or probes providers. Callers must project an allowlist rather than
// export internal snapshots.
func (s *Store) SourceInspectionSnapshot() ([]SourceRefRecord, []protocol.SourceStatus, map[string]protocol.DiagnosticCollectionEvidence, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	attempts := make(map[string]protocol.DiagnosticCollectionEvidence, len(s.collectionAttempts))
	for name, attempt := range s.collectionAttempts {
		attempts[name] = attempt
	}
	return s.inspectionSourceRefsLocked(), slices.Clone(s.state.Sources), attempts, s.revision
}

func (s *Store) inspectionSourceRefsLocked() []SourceRefRecord {
	refs := make([]SourceRefRecord, len(s.state.SourceRefs))
	for i, ref := range s.state.SourceRefs {
		refs[i] = ref
		refs[i].Snapshot = cloneSourceRefs([]protocol.SourceRef{ref.Snapshot})[0]
	}
	return refs
}

// SourceStatusSnapshot returns only cached installation status and revision,
// without cloning retained task/reference payloads or contacting providers.
func (s *Store) SourceStatusSnapshot() ([]protocol.SourceStatus, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.state.Sources), s.revision
}
