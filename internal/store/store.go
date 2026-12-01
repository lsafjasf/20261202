// Package store persists the workspace state as indented JSON files under
// a data directory. state.json is the transactional document; audit.jsonl
// is an append-only mirror of every audit event.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"csvquality/internal/model"
)

const (
	stateFile = "state.json"
	auditFile = "audit.jsonl"
)

// Store is a mutex-guarded JSON file store.
type Store struct {
	dir          string
	mu           sync.RWMutex
	state        *model.State
	auditFlushed int
}

// Open opens (or initializes) the store in dir.
func Open(dir string) (*Store, error) {
	if dir == "" {
		dir = "./data"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s 失败: %w", dir, err)
	}
	s := &Store{dir: dir, state: model.NewState()}
	data, err := os.ReadFile(filepath.Join(dir, stateFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(data, s.state); err != nil {
			return nil, fmt.Errorf("解析 %s 失败: %w", stateFile, err)
		}
		if s.state.Datasets == nil {
			s.state.Datasets = map[string]*model.Dataset{}
		}
		if s.state.Audit == nil {
			s.state.Audit = []model.AuditEvent{}
		}
		if s.state.ModelCalls == nil {
			s.state.ModelCalls = []model.ModelCall{}
		}
		s.auditFlushed = len(s.state.Audit)
	case os.IsNotExist(err):
		// fresh store
	default:
		return nil, fmt.Errorf("读取 %s 失败: %w", stateFile, err)
	}
	return s, nil
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// DatasetCount returns the number of persisted datasets.
func (s *Store) DatasetCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.state.Datasets)
}

// Read runs fn with a read lock. The state pointer must not be retained.
func (s *Store) Read(fn func(*model.State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.state)
}

// Update runs fn under the write lock and atomically persists state.json
// plus flushes new audit events to audit.jsonl.
func (s *Store) Update(fn func(*model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.state); err != nil {
		return err
	}
	if err := s.persistStateLocked(); err != nil {
		return err
	}
	return s.flushAuditLocked()
}

// Replace replaces the whole state (used by seeding and reset) and
// rewrites the audit log from the new state.
func (s *Store) Replace(st *model.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = st
	if err := s.persistStateLocked(); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, auditFile), []byte{}, 0o644); err != nil {
		return fmt.Errorf("重置审计日志失败: %w", err)
	}
	s.auditFlushed = 0
	return s.flushAuditLocked()
}

// ResetFiles removes persisted files so the next seed rebuilds a demo.
func (s *Store) ResetFiles() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range []string{stateFile, auditFile} {
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	s.state = model.NewState()
	s.auditFlushed = 0
	return nil
}

func (s *Store) persistStateLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, stateFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", stateFile, err)
	}
	return os.Rename(tmp, filepath.Join(s.dir, stateFile))
}

func (s *Store) flushAuditLocked() error {
	if s.auditFlushed >= len(s.state.Audit) {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(s.dir, auditFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("打开 %s 失败: %w", auditFile, err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for i := s.auditFlushed; i < len(s.state.Audit); i++ {
		if err := enc.Encode(s.state.Audit[i]); err != nil {
			return fmt.Errorf("追加审计事件失败: %w", err)
		}
	}
	s.auditFlushed = len(s.state.Audit)
	return nil
}
