package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"titlecompare/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// Store 以单个 JSON 文件持久化全部数据，所有写操作通过同一把锁串行化。
type Store struct {
	mu   sync.Mutex
	path string
	db   *domain.DB
}

func New(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		s.db = &domain.DB{
			ScoringRuleVersion: 1,
			FactRuleVersion:    1,
			Projects:           map[string]*domain.Project{},
		}
		return s, s.persistLocked()
	}
	db := &domain.DB{}
	if err := json.Unmarshal(data, db); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if db.Projects == nil {
		db.Projects = map[string]*domain.Project{}
	}
	s.db = db
	return s, nil
}

func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Mutate 在锁内执行修改并原子落盘；fn 返回错误时放弃写入。
func (s *Store) Mutate(fn func(db *domain.DB) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.db); err != nil {
		return err
	}
	return s.persistLocked()
}

// View 在锁内读取数据，fn 不得保留 db 引用或修改数据。
func (s *Store) View(fn func(db *domain.DB)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.db)
}

// Snapshot 返回深拷贝，供 HTTP 层安全地序列化给前端。
func (s *Store) Snapshot() domain.DB {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, _ := json.Marshal(s.db)
	var out domain.DB
	_ = json.Unmarshal(data, &out)
	return out
}

// ProjectSnapshot 返回单个项目的深拷贝，不存在时返回 ErrNotFound。
func (s *Store) ProjectSnapshot(id string) (domain.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.db.Projects[id]
	if !ok {
		return domain.Project{}, ErrNotFound
	}
	data, _ := json.Marshal(p)
	var out domain.Project
	err := json.Unmarshal(data, &out)
	return out, err
}
