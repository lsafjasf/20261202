package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"feedbackrewrite/internal/domain"
)

var (
	ErrNotFound = errors.New("feedback not found")
	ErrExists   = errors.New("feedback already exists")
)

type fileData struct {
	SchemaVersion int               `json:"schema_version"`
	Feedbacks     []domain.Feedback `json:"feedbacks"`
}

// FileStore 把全部反馈保存在单个 JSON 文件中，写入采用临时文件 + 原子 rename。
type FileStore struct {
	mu        sync.RWMutex
	path      string
	feedbacks map[string]domain.Feedback
}

func OpenFile(path string) (*FileStore, error) {
	s := &FileStore{path: path, feedbacks: make(map[string]domain.Feedback)}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read feedback store: %w", err)
	}
	var data fileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("decode feedback store: %w", err)
	}
	for _, feedback := range data.Feedbacks {
		if feedback.ID == "" {
			return nil, errors.New("feedback file contains a record without id")
		}
		if _, exists := s.feedbacks[feedback.ID]; exists {
			return nil, fmt.Errorf("duplicate feedback id %q", feedback.ID)
		}
		s.feedbacks[feedback.ID] = feedback
	}
	return s, nil
}

func (s *FileStore) Create(feedback domain.Feedback) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.feedbacks[feedback.ID]; exists {
		return ErrExists
	}
	s.feedbacks[feedback.ID] = clone(feedback)
	if err := s.saveLocked(); err != nil {
		delete(s.feedbacks, feedback.ID)
		return err
	}
	return nil
}

func (s *FileStore) Get(id string) (domain.Feedback, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	feedback, ok := s.feedbacks[id]
	if !ok {
		return domain.Feedback{}, ErrNotFound
	}
	return clone(feedback), nil
}

func (s *FileStore) List() []domain.Feedback {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]domain.Feedback, 0, len(s.feedbacks))
	for _, feedback := range s.feedbacks {
		items = append(items, clone(feedback))
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	return items
}

// Update 在锁内对副本执行变更并原子落盘；失败时回滚内存状态。
func (s *FileStore) Update(id string, mutate func(*domain.Feedback) error) (domain.Feedback, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	original, ok := s.feedbacks[id]
	if !ok {
		return domain.Feedback{}, ErrNotFound
	}
	working := clone(original)
	if err := mutate(&working); err != nil {
		return domain.Feedback{}, err
	}
	s.feedbacks[id] = working
	if err := s.saveLocked(); err != nil {
		s.feedbacks[id] = original
		return domain.Feedback{}, err
	}
	return clone(working), nil
}

func (s *FileStore) saveLocked() error {
	feedbacks := make([]domain.Feedback, 0, len(s.feedbacks))
	for _, feedback := range s.feedbacks {
		feedbacks = append(feedbacks, feedback)
	}
	sort.Slice(feedbacks, func(i, j int) bool {
		return feedbacks[i].CreatedAt.Before(feedbacks[j].CreatedAt)
	})
	raw, err := json.MarshalIndent(fileData{SchemaVersion: 1, Feedbacks: feedbacks}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode feedbacks: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".feedbacks-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary feedback file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write feedbacks: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync feedbacks: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close feedbacks: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("set feedback permissions: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace feedback file: %w", err)
	}
	return nil
}

func clone(in domain.Feedback) domain.Feedback {
	raw, _ := json.Marshal(in)
	var out domain.Feedback
	_ = json.Unmarshal(raw, &out)
	return out
}
