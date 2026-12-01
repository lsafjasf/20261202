package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store 是基于 JSON 文件的简单持久化存储。
type Store struct {
	mu         sync.RWMutex
	dir        string
	Projects   map[string]*Project       `json:"projects"`
	Glossaries map[string]*Glossary      `json:"glossaries"`
	History    map[string][]HistoryEntry `json:"history"` // key: projectID
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:        dir,
		Projects:   map[string]*Project{},
		Glossaries: map[string]*Glossary{},
		History:    map[string][]HistoryEntry{},
	}
	path := filepath.Join(dir, "store.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	return s, nil
}

// save 必须在持有写锁（或已知无并发）时调用。
func (s *Store) save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "store.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "store.json"))
}

func (s *Store) addHistory(e HistoryEntry) {
	if e.ID == "" {
		e.ID = newID()
	}
	s.History[e.ProjectID] = append(s.History[e.ProjectID], e)
}
