package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type store struct {
	mu   sync.RWMutex
	path string
	data traceFile
}

func loadStore(path string, seed []byte) (*store, error) {
	if path == "" {
		path = "data/tasks.json"
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
		raw = seed
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			return nil, fmt.Errorf("write seed data: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("read data file: %w", err)
	}

	var data traceFile
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("decode data file: %w", err)
	}
	if data.Version == 0 {
		data.Version = 1
	}
	return &store{path: path, data: data}, nil
}

func (s *store) overview() overview {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return buildOverview(s.data)
}

func (s *store) taskView(id string) (*taskView, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.data.Tasks {
		if item.ID == id {
			return buildTaskView(item), true
		}
	}
	return nil, false
}

func (s *store) addTask(item task) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Tasks = append([]task{item}, s.data.Tasks...)
	s.data.Version++
	s.data.UpdatedAt = time.Now()
	return s.persistLocked()
}

func (s *store) persistLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode data file: %w", err)
	}
	raw = append(raw, '\n')

	tempPath := s.path + ".tmp"
	if err := os.WriteFile(tempPath, raw, 0o644); err != nil {
		return fmt.Errorf("write temporary data file: %w", err)
	}
	if err := os.Rename(tempPath, s.path); err != nil {
		return fmt.Errorf("replace data file: %w", err)
	}
	return nil
}
