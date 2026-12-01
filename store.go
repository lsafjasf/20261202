package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store 基于 JSON 文件的简单持久化存储
type Store struct {
	mu   sync.RWMutex
	dir  string
	data storeData
}

type storeData struct {
	Goals        []Goal        `json:"goals"`
	Achievements []Achievement `json:"achievements"`
	Feedbacks    []Feedback    `json:"feedbacks"`
	Drafts       []Draft       `json:"drafts"`
}

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, "data.json") }

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		s.data = storeData{}
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &s.data)
}

// saveLocked 调用方需已持有写锁
func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

func (s *Store) Goals() []Goal {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Goal(nil), s.data.Goals...)
}

func (s *Store) Achievements() []Achievement {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Achievement(nil), s.data.Achievements...)
}

func (s *Store) Feedbacks() []Feedback {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Feedback(nil), s.data.Feedbacks...)
}

func (s *Store) Drafts() []Draft {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Draft, len(s.data.Drafts))
	copy(out, s.data.Drafts)
	return out
}

func (s *Store) GetDraft(id string) (Draft, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.data.Drafts {
		if d.ID == id {
			return d, true
		}
	}
	return Draft{}, false
}

// AddDraft 追加新草稿
func (s *Store) AddDraft(d Draft) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Drafts = append(s.data.Drafts, d)
	return s.saveLocked()
}

// UpdateDraft 按 ID 整体替换草稿（用于追加新版本）
func (s *Store) UpdateDraft(d Draft) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Drafts {
		if s.data.Drafts[i].ID == d.ID {
			s.data.Drafts[i] = d
			return s.saveLocked()
		}
	}
	return fmt.Errorf("draft %s not found", d.ID)
}

// Seed 在数据为空时写入种子数据
func (s *Store) Seed(goals []Goal, ach []Achievement, fb []Feedback) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.Goals) > 0 {
		return nil
	}
	s.data.Goals = goals
	s.data.Achievements = ach
	s.data.Feedbacks = fb
	return s.saveLocked()
}
