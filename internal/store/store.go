package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"account-capability-control/internal/domain"
)

type Store struct {
	mu    sync.Mutex
	path  string
	state domain.State
}

func Open(path string) (*Store, error) {
	s := &Store{path: path, state: domain.State{SchemaVersion: domain.SchemaVersion}}
	body, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read state: %w", err)
		}
		return s, nil
	}
	if len(body) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(body, &s.state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	if s.state.SchemaVersion == 0 {
		s.state.SchemaVersion = domain.SchemaVersion
	}
	return s, nil
}

func (s *Store) Read() domain.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneState(s.state)
}

func (s *Store) Update(fn func(*domain.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	backup := cloneState(s.state)
	if err := fn(&s.state); err != nil {
		s.state = backup
		return err
	}
	if err := s.saveLocked(); err != nil {
		s.state = backup
		return err
	}
	return nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	body, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	body = append(body, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(body); err != nil {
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
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func cloneState(in domain.State) domain.State {
	body, err := json.Marshal(in)
	if err != nil {
		return in
	}
	var out domain.State
	if err := json.Unmarshal(body, &out); err != nil {
		return in
	}
	return out
}
