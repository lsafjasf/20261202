package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var ErrNotFound = errors.New("record not found")

// Store 负责 Database 的内存访问与 JSON 文件持久化。
type Store struct {
	mu   sync.RWMutex
	path string
	data Database
}

func Open(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.data = Database{Tasks: []Task{}, Groups: []DuplicateGroup{}, MergeRecords: []MergeRecord{}}
			return s, s.persist()
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if s.data.Tasks == nil {
		s.data.Tasks = []Task{}
	}
	return s, nil
}

// Snapshot 返回数据库的深拷贝，调用方可安全读取。
func (s *Store) Snapshot() Database {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.data)
}

// Mutate 在写锁内执行修改函数，成功后原子落盘。
func (s *Store) Mutate(fn func(*Database) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	working := clone(s.data)
	if err := fn(&working); err != nil {
		return err
	}
	working.UpdatedAt = nowUTC()
	if err := writeAtomic(s.path, working); err != nil {
		return err
	}
	s.data = working
	return nil
}

func (s *Store) persist() error {
	s.data.UpdatedAt = nowUTC()
	return writeAtomic(s.path, s.data)
}

func writeAtomic(path string, data Database) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func clone(in Database) Database {
	raw, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	var out Database
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
