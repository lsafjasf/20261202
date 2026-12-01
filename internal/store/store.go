package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"gapanalysis/internal/model"
)

// Store persists all workspace state as JSON under a data directory and keeps
// each recomputed report as an immutable snapshot file.
type Store struct {
	mu          sync.Mutex
	dir         string
	statePath   string
	snapDir     string
	callLogPath string
	state       *model.State
	wasNew      bool
}

// Open loads state.json from dir. If it does not exist it creates an empty
// state and reports WasNew() == true so the caller can seed sample data.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "snapshots"), 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		dir:         dir,
		statePath:   filepath.Join(dir, "state.json"),
		snapDir:     filepath.Join(dir, "snapshots"),
		callLogPath: filepath.Join(dir, "model-calls.jsonl"),
		state:       model.NewState(),
	}
	raw, err := os.ReadFile(s.statePath)
	if errors.Is(err, os.ErrNotExist) {
		s.wasNew = true
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	if err := json.Unmarshal(raw, s.state); err != nil {
		return nil, fmt.Errorf("parse state.json: %w", err)
	}
	if s.state.Settings.SufficientThreshold <= 0 {
		s.state.Settings = model.Settings{SufficientThreshold: 3}
	}
	ensureSlices(s.state)
	return s, nil
}

// WasNew reports whether no state file existed at Open time.
func (s *Store) WasNew() bool { return s.wasNew }

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// View runs fn against the current state under the lock.
func (s *Store) View(fn func(*model.State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.state)
}

// Mutate runs fn against the state, persists state.json on success and bumps
// the revision. Any error returned by fn aborts persistence.
func (s *Store) Mutate(fn func(*model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.state); err != nil {
		return err
	}
	s.state.Revision++
	return s.persistLocked()
}

// ReplaceState swaps the whole state (used by demo load / reset) and persists.
func (s *Store) ReplaceState(next *model.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ensureSlices(next)
	next.Revision = s.state.Revision + 1
	s.state = next
	return s.persistLocked()
}

// SnapshotReport writes a report to snapshots/<file> and registers its index
// entry in the state and persists state.json. The report itself is never
// modified afterwards; repeated recomputes create new files and index rows.
func (s *Store) PersistSnapshot(rep *model.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Allocate the sequence and ID atomically with index registration so
	// concurrent recomputes never collide on report identity or file name.
	rep.Seq = len(s.state.Reports) + 1
	rep.ID = fmt.Sprintf("rpt-%04d", rep.Seq)
	base := fmt.Sprintf("%s-%s.json", rep.ID, rep.CreatedAt.Format("20060102T150405"))
	path := filepath.Join(s.snapDir, base)
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicWrite(path, raw, 0o644); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	entry := model.ReportIndexEntry{
		ID:            rep.ID,
		Seq:           rep.Seq,
		File:          base,
		CreatedAt:     rep.CreatedAt,
		Trigger:       rep.Trigger,
		TriggerDetail: rep.TriggerDetail,
		Revision:      rep.Revision,
		Summary:       rep.Summary,
	}
	s.state.Reports = append(s.state.Reports, entry)
	s.state.LatestReportID = rep.ID
	return s.persistLocked()
}

// SnapshotDir exposes the snapshot directory (used by reset cleanup).
func (s *Store) SnapshotDir() string { return s.snapDir }

// CallLogPath exposes the model-call log path (used by reset cleanup).
func (s *Store) CallLogPath() string { return s.callLogPath }

// ReadSnapshot loads a report snapshot by report ID via the index.
func (s *Store) ReadSnapshot(id string) (*model.Report, error) {
	s.mu.Lock()
	var entry *model.ReportIndexEntry
	for i := range s.state.Reports {
		if s.state.Reports[i].ID == id {
			entry = &s.state.Reports[i]
			break
		}
	}
	s.mu.Unlock()
	if entry == nil {
		return nil, ErrNotFound
	}
	raw, err := os.ReadFile(filepath.Join(s.snapDir, filepath.Base(entry.File)))
	if err != nil {
		return nil, fmt.Errorf("read snapshot file: %w", err)
	}
	var rep model.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, fmt.Errorf("parse snapshot: %w", err)
	}
	return &rep, nil
}

// LatestReport returns the newest snapshot, or nil when none exists.
func (s *Store) LatestReport() (*model.Report, error) {
	s.mu.Lock()
	id := s.state.LatestReportID
	s.mu.Unlock()
	if id == "" {
		return nil, nil
	}
	return s.ReadSnapshot(id)
}

// AppendModelCalls appends mock model call records as JSON Lines.
func (s *Store) AppendModelCalls(calls []model.ModelCallRecord) error {
	if len(calls) == 0 {
		return nil
	}
	f, err := os.OpenFile(s.callLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, c := range calls {
		if err := enc.Encode(c); err != nil {
			return err
		}
	}
	return nil
}

// ReadModelCalls returns the recorded mock model calls, newest last.
func (s *Store) ReadModelCalls(limit int) []model.ModelCallRecord {
	raw, err := os.ReadFile(s.callLogPath)
	if err != nil {
		return []model.ModelCallRecord{}
	}
	out := []model.ModelCallRecord{}
	for _, line := range splitLines(string(raw)) {
		line = trimSpace(line)
		if line == "" {
			continue
		}
		var c model.ModelCallRecord
		if json.Unmarshal([]byte(line), &c) == nil {
			out = append(out, c)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// NextSeq returns the next monotonic sequence number for audit/ops.
// Callers must hold the store lock (inside Mutate/ReplaceState callback).
func (s *Store) NextSeq() int {
	s.state.SeqCounter++
	return s.state.SeqCounter
}

// AddAudit appends an audit entry using the next sequence number.
// Must be called inside a Mutate callback.
func (s *Store) AddAudit(action, entityType, entityID, summary, basis string, detail any) model.AuditEntry {
	e := model.AuditEntry{
		ID:         fmt.Sprintf("aud-%04d", s.state.SeqCounter+1),
		Seq:        s.NextSeq(),
		At:         time.Now(),
		Actor:      "运营",
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Summary:    summary,
		Basis:      basis,
		Detail:     detail,
	}
	s.state.Audit = append(s.state.Audit, e)
	return e
}

// FindTopic returns a topic pointer by ID (lock held by caller via View/Mutate).
func FindTopic(st *model.State, id string) *model.Topic {
	for i := range st.Topics {
		if st.Topics[i].ID == id {
			return &st.Topics[i]
		}
	}
	return nil
}

// FindArticle returns an article pointer by ID.
func FindArticle(st *model.State, id string) *model.Article {
	for i := range st.Articles {
		if st.Articles[i].ID == id {
			return &st.Articles[i]
		}
	}
	return nil
}

// FindMergeOp / FindSplitOp helpers.
func FindMergeOp(st *model.State, id string) *model.MergeOp {
	for i := range st.MergeOps {
		if st.MergeOps[i].ID == id {
			return &st.MergeOps[i]
		}
	}
	return nil
}

func FindSplitOp(st *model.State, id string) *model.SplitOp {
	for i := range st.SplitOps {
		if st.SplitOps[i].ID == id {
			return &st.SplitOps[i]
		}
	}
	return nil
}

// ReportIndex returns index entries newest-first.
func (s *Store) ReportIndex() []model.ReportIndexEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.ReportIndexEntry, len(s.state.Reports))
	copy(out, s.state.Reports)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq > out[j].Seq })
	return out
}

func (s *Store) persistLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.statePath, raw, 0o644)
}

func atomicWrite(path string, raw []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func ensureSlices(st *model.State) {
	if st.Articles == nil {
		st.Articles = []model.Article{}
	}
	if st.Topics == nil {
		st.Topics = []model.Topic{}
	}
	if st.MergeOps == nil {
		st.MergeOps = []model.MergeOp{}
	}
	if st.SplitOps == nil {
		st.SplitOps = []model.SplitOp{}
	}
	if st.Audit == nil {
		st.Audit = []model.AuditEntry{}
	}
	if st.Reports == nil {
		st.Reports = []model.ReportIndexEntry{}
	}
}

// ErrNotFound is returned when an entity does not exist.
var ErrNotFound = errors.New("not found")

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		if r == '\r' {
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}
