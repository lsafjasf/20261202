package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"handbook/internal/domain"
)

var (
	ErrNotFound = errors.New("check not found")
	ErrExists   = errors.New("check already exists")
)

type fileData struct {
	SchemaVersion int            `json:"schema_version"`
	Checks        []domain.Check `json:"checks"`
}

type FileStore struct {
	mu     sync.RWMutex
	path   string
	checks map[string]domain.Check
}

func OpenFile(path string) (*FileStore, error) {
	s := &FileStore{path: path, checks: make(map[string]domain.Check)}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read checks: %w", err)
	}

	var data fileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("decode checks: %w", err)
	}
	for _, check := range data.Checks {
		if check.ID == "" {
			return nil, errors.New("checks file contains a record without id")
		}
		if _, exists := s.checks[check.ID]; exists {
			return nil, fmt.Errorf("duplicate check id %q", check.ID)
		}
		s.checks[check.ID] = check
	}
	return s, nil
}

func (s *FileStore) Create(check domain.Check) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.checks[check.ID]; exists {
		return ErrExists
	}
	s.checks[check.ID] = clone(check)
	if err := s.saveLocked(); err != nil {
		delete(s.checks, check.ID)
		return err
	}
	return nil
}

func (s *FileStore) Get(id string) (domain.Check, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	check, ok := s.checks[id]
	if !ok {
		return domain.Check{}, ErrNotFound
	}
	return clone(check), nil
}

func (s *FileStore) List() []domain.CheckSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	summaries := make([]domain.CheckSummary, 0, len(s.checks))
	for _, check := range s.checks {
		latest, ok := currentRevision(check)
		if !ok {
			continue
		}
		summaries = append(summaries, domain.CheckSummary{
			ID:              check.ID,
			EmploymentType:  latest.Context.EmploymentType,
			WorkLocation:    latest.Context.WorkLocation,
			Situation:       latest.Context.Situation,
			PolicyVersion:   latest.PolicyVersion,
			CurrentRevision: check.CurrentRevision,
			UpdatedAt:       check.UpdatedAt,
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].UpdatedAt.After(summaries[j].UpdatedAt)
	})
	return summaries
}

func (s *FileStore) Update(id string, mutate func(*domain.Check) error) (domain.Check, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	original, ok := s.checks[id]
	if !ok {
		return domain.Check{}, ErrNotFound
	}
	working := clone(original)
	if err := mutate(&working); err != nil {
		return domain.Check{}, err
	}
	s.checks[id] = working
	if err := s.saveLocked(); err != nil {
		s.checks[id] = original
		return domain.Check{}, err
	}
	return clone(working), nil
}

func (s *FileStore) saveLocked() error {
	checks := make([]domain.Check, 0, len(s.checks))
	for _, check := range s.checks {
		checks = append(checks, check)
	}
	sort.Slice(checks, func(i, j int) bool {
		return checks[i].CreatedAt.Before(checks[j].CreatedAt)
	})
	raw, err := json.MarshalIndent(fileData{SchemaVersion: 1, Checks: checks}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode checks: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".checks-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary checks file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write checks: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync checks: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close checks: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("set checks permissions: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace checks file: %w", err)
	}
	return nil
}

func clone(check domain.Check) domain.Check {
	raw, _ := json.Marshal(check)
	var result domain.Check
	_ = json.Unmarshal(raw, &result)
	return result
}

func currentRevision(check domain.Check) (domain.Revision, bool) {
	for _, revision := range check.Revisions {
		if revision.Number == check.CurrentRevision {
			return revision, true
		}
	}
	return domain.Revision{}, false
}
