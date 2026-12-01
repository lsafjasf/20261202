package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"tasktpl/internal/model"
)

var ErrNotFound = errors.New("record not found")

// Store 以单个 JSON 文件保存全部状态，进程内用读写锁保护。
type Store struct {
	mu   sync.RWMutex
	path string
	data model.State
}

func New(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.data = model.State{Tasks: []model.Task{}, Templates: []model.Template{}}
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("parse state file: %w", err)
	}
	if s.data.Tasks == nil {
		s.data.Tasks = []model.Task{}
	}
	if s.data.Templates == nil {
		s.data.Templates = []model.Template{}
	}
	return s, nil
}

func (s *Store) flushLocked() error {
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

func (s *Store) NextID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Seq++
	return fmt.Sprintf("%s-%d", prefix, s.data.Seq)
}

func (s *Store) ListTasks() []model.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Task, len(s.data.Tasks))
	copy(out, s.data.Tasks)
	return out
}

func (s *Store) GetTask(id string) (model.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.data.Tasks {
		if t.ID == id {
			return t, nil
		}
	}
	return model.Task{}, ErrNotFound
}

func (s *Store) ListTemplates() []model.Template {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Template, len(s.data.Templates))
	copy(out, s.data.Templates)
	return out
}

func (s *Store) GetTemplate(id string) (model.Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.data.Templates {
		if t.ID == id {
			return t, nil
		}
	}
	return model.Template{}, ErrNotFound
}

// SaveTemplate 新增或按 ID 覆盖模板，并立即落盘。
func (s *Store) SaveTemplate(t model.Template) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, existing := range s.data.Templates {
		if existing.ID == t.ID {
			s.data.Templates[i] = t
			return s.flushLocked()
		}
	}
	s.data.Templates = append(s.data.Templates, t)
	return s.flushLocked()
}

// ReplaceTemplates 批量替换模板集合（用于合并/拆分的事务性更新）。
func (s *Store) ReplaceTemplates(templates []model.Template) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Templates = templates
	return s.flushLocked()
}

func (s *Store) Seed(tasks []model.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.Tasks) > 0 {
		return nil
	}
	s.data.Tasks = tasks
	s.data.Seq = len(tasks)
	return s.flushLocked()
}
