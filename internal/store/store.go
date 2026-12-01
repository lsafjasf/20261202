package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"expenseclassifier/internal/domain"
)

// ErrNotFound is returned when a row or batch id does not exist.
var ErrNotFound = errors.New("not found")

// ErrLocked is returned when an operation touches a confirmed row.
var ErrLocked = errors.New("row is locked by confirmation")

// State is the full JSON document persisted to disk.
type State struct {
	Rows      []*domain.Row          `json:"rows"`
	Batches   []*domain.ConfirmBatch `json:"batches"`
	Rules     domain.RuleSet         `json:"rules"`
	Imports   []ImportMeta           `json:"imports"`
	LowThresh float64                `json:"lowConfidenceThreshold"`
	NextSeq   int                    `json:"nextSeq"`
}

// ImportMeta records an import batch for audit.
type ImportMeta struct {
	ID        string   `json:"id"`
	Filename  string   `json:"filename"`
	RowIDs    []string `json:"rowIds"`
	InputHash string   `json:"inputHash"`
	At        string   `json:"at"`
}

// Store guards State with an RWMutex and persists every mutation atomically.
type Store struct {
	mu   sync.RWMutex
	path string
	data *State
}

// Open loads state from path, seeding defaults when the file is absent.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		var st State
		if err := json.Unmarshal(raw, &st); err != nil {
			return nil, err
		}
		s.data = &st
	case errors.Is(err, os.ErrNotExist):
		s.data = defaultState()
		if err := s.persist(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	s.ensureDefaults()
	return s, nil
}

func (s *Store) ensureDefaults() {
	if s.data.LowThresh == 0 {
		s.data.LowThresh = 0.7
	}
	if s.data.Rows == nil {
		s.data.Rows = []*domain.Row{}
	}
	if s.data.Batches == nil {
		s.data.Batches = []*domain.ConfirmBatch{}
	}
	if s.data.Rules.Version == "" {
		s.data.Rules = DefaultRules()
	}
}

// Snapshot returns a deep copy so callers can never mutate state directly.
func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, _ := json.Marshal(s.data)
	var out State
	_ = json.Unmarshal(raw, &out)
	return out
}

// Mutate runs fn under the write lock and persists the result atomically.
func (s *Store) Mutate(fn func(st *State) error) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.data); err != nil {
		return State{}, err
	}
	if err := s.persist(); err != nil {
		return State{}, err
	}
	raw, _ := json.Marshal(s.data)
	var out State
	_ = json.Unmarshal(raw, &out)
	return out, nil
}

// persist writes to a temp file and renames, so a crash never leaves partial JSON.
func (s *Store) persist() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// NewID returns a short random identifier with a readable prefix.
func NewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// Now returns a UTC timestamp with second precision.
func Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
