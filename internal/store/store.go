package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"trainingsupervision/internal/model"
)

var ErrNotFound = errors.New("not found")

// Store keeps state in memory and persists every mutation to a JSON file.
type Store struct {
	mu   sync.RWMutex
	path string
	data model.State
}

// New loads state from path. An empty/missing file yields an initialized state.
func New(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.data = model.State{
				Courses:      []model.Course{},
				Students:     []model.Student{},
				Tasks:        []model.FollowUpTask{},
				OwnerChanges: []model.OwnerChange{},
				Audit:        []model.AuditEvent{},
				Users:        []string{},
			}
			return s, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		s.data = model.State{}
	} else if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, err
	}
	s.ensureSlices()
	return s, nil
}

func (s *Store) ensureSlices() {
	if s.data.Courses == nil {
		s.data.Courses = []model.Course{}
	}
	if s.data.Students == nil {
		s.data.Students = []model.Student{}
	}
	if s.data.Tasks == nil {
		s.data.Tasks = []model.FollowUpTask{}
	}
	if s.data.OwnerChanges == nil {
		s.data.OwnerChanges = []model.OwnerChange{}
	}
	if s.data.Audit == nil {
		s.data.Audit = []model.AuditEvent{}
	}
	if s.data.Users == nil {
		s.data.Users = []string{}
	}
}

// Snapshot returns a deep copy of the current state.
func (s *Store) Snapshot() model.State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.data)
}

// Mutate runs fn under an exclusive lock, then persists the result.
func (s *Store) Mutate(fn func(*model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureSlices()
	working := clone(s.data)
	if err := fn(&working); err != nil {
		return err
	}
	working.UpdatedAt = model.Now()
	if err := s.write(working); err != nil {
		return err
	}
	s.data = working
	return nil
}

// write persists atomically: temp file + rename.
func (s *Store) write(st model.State) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func clone(in model.State) model.State {
	raw, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	var out model.State
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
