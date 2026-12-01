package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store 负责 JSON 文件的读写，带互斥锁保证并发安全。
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) readFile(name string, v any) error {
	b, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (s *Store) writeFile(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, name+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, name))
}

// LoadSpecs 读取指标口径定义。
func (s *Store) LoadSpecs() (*MetricsFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var f MetricsFile
	if err := s.readFile("metrics.json", &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// LoadData 读取周度数据快照。
func (s *Store) LoadData() (*DataFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var f DataFile
	if err := s.readFile("weekly.json", &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// LoadSummary 读取已保存的摘要；不存在时返回 nil, nil。
func (s *Store) LoadSummary() (*Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum Summary
	err := s.readFile("summary.json", &sum)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sum, nil
}

// SaveSummary 持久化摘要。
func (s *Store) SaveSummary(sum *Summary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeFile("summary.json", sum)
}

// SaveSpecs 写回指标口径（用于模拟口径变更）。
func (s *Store) SaveSpecs(f *MetricsFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeFile("metrics.json", f)
}

// SaveData 写回周度数据（用于模拟数据快照变更）。
func (s *Store) SaveData(f *DataFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeFile("weekly.json", f)
}
