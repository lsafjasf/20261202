// Package store persists the workbench state as a single JSON document
// (atomic temp-file + rename) and appends mock model calls to JSONL.
package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"anomalyexplainer/internal/model"
)

// Store is safe for concurrent use by HTTP handlers.
type Store struct {
	dir       string
	statePath string
	callsPath string
	mu        sync.RWMutex
	state     *model.State
	callsMu   sync.Mutex
}

// Open ensures the data directory exists and loads state.json when present.
// A missing state file is not an error; the caller seeds initial data and
// calls Replace.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		dir:       dir,
		statePath: filepath.Join(dir, "state.json"),
		callsPath: filepath.Join(dir, "model-calls.jsonl"),
	}
	raw, err := os.ReadFile(s.statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("read state: %w", err)
	}
	st := &model.State{}
	if err := json.Unmarshal(raw, st); err != nil {
		return nil, fmt.Errorf("parse state.json: %w", err)
	}
	s.state = st
	return s, nil
}

// HasState reports whether a persisted document was loaded.
func (s *Store) HasState() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state != nil
}

// Read runs fn with the current state under a read lock. The state must not
// be mutated inside fn.
func (s *Store) Read(fn func(*model.State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state != nil {
		fn(s.state)
	}
}

// Update runs fn under the write lock and atomically persists the result.
// Returning an error from fn aborts the update without writing.
func (s *Store) Update(fn func(*model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return fmt.Errorf("store has no state; seed first")
	}
	if err := fn(s.state); err != nil {
		return err
	}
	return s.persistLocked()
}

// Replace swaps in a brand-new state and persists it (used by reset/seed).
func (s *Store) Replace(st *model.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = st
	return s.persistLocked()
}

// ResetCalls truncates the model-call JSONL log.
func (s *Store) ResetCalls() error {
	s.callsMu.Lock()
	defer s.callsMu.Unlock()
	return os.WriteFile(s.callsPath, nil, 0o644)
}

func (s *Store) persistLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(s.dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("temp state: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after successful rename
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp state: %w", err)
	}
	if err := os.Rename(tmpName, s.statePath); err != nil {
		return fmt.Errorf("rename state: %w", err)
	}
	return nil
}

// AppendCall appends one mock model invocation as a JSONL line.
func (s *Store) AppendCall(call model.ModelCall) error {
	raw, err := json.Marshal(call)
	if err != nil {
		return err
	}
	s.callsMu.Lock()
	defer s.callsMu.Unlock()
	f, err := os.OpenFile(s.callsPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open model calls: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("append model call: %w", err)
	}
	return nil
}

// ModelCalls returns the most recent limit calls in chronological order.
func (s *Store) ModelCalls(limit int) []model.ModelCall {
	s.callsMu.Lock()
	defer s.callsMu.Unlock()
	f, err := os.Open(s.callsPath)
	if err != nil {
		return []model.ModelCall{}
	}
	defer f.Close()
	var all []model.ModelCall
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var call model.ModelCall
		if err := json.Unmarshal(line, &call); err == nil {
			all = append(all, call)
		}
	}
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all
}

// Now returns the current time formatted as RFC3339 (local zone).
func Now() string { return time.Now().Format(time.RFC3339) }

// AddAudit appends an audit entry with the next sequence number. It must be
// called inside an Update callback.
func AddAudit(st *model.State, action, targetType, targetID, actor, summary string, detail map[string]any) model.AuditEntry {
	st.Seq++
	entry := model.AuditEntry{
		Seq:        st.Seq,
		At:         Now(),
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Actor:      actor,
		Summary:    summary,
		Detail:     detail,
	}
	st.Audit = append(st.Audit, entry)
	return entry
}

// FindAnomaly returns a pointer to the anomaly with the given id within st.
func FindAnomaly(st *model.State, id string) *model.Anomaly {
	for i := range st.Anomalies {
		if st.Anomalies[i].ID == id {
			return &st.Anomalies[i]
		}
	}
	return nil
}

// FindEvent returns a pointer to the event with the given id.
func FindEvent(st *model.State, id string) *model.Event {
	for i := range st.Events {
		if st.Events[i].ID == id {
			return &st.Events[i]
		}
	}
	return nil
}

// FindMetric returns a pointer to the metric with the given id.
func FindMetric(st *model.State, id string) *model.Metric {
	for i := range st.Metrics {
		if st.Metrics[i].ID == id {
			return &st.Metrics[i]
		}
	}
	return nil
}
