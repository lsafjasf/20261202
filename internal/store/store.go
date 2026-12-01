package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var ErrNotFound = errors.New("record not found")

// Store 基于 JSON 文件的存储，所有读写由互斥锁保护，保存采用临时文件 + 原子替换。
type Store struct {
	mu  sync.RWMutex
	dir string

	candidates []Candidate
	jobs       []Job
	matches    MatchFile
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

// Load 读取三个 JSON 文件；文件不存在时从内置种子数据初始化。
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if err := s.loadJSON("candidates.json", &s.candidates); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.candidates = SeedCandidates()
			if err := s.writeJSON("candidates.json", s.candidates); err != nil {
				return err
			}
		} else {
			return err
		}
	}
	if err := s.loadJSON("jobs.json", &s.jobs); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.jobs = SeedJobs()
			if err := s.writeJSON("jobs.json", s.jobs); err != nil {
				return err
			}
		} else {
			return err
		}
	}
	if err := s.loadJSON("matches.json", &s.matches); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.matches = MatchFile{Records: []MatchRecord{}}
			if err := s.writeJSON("matches.json", s.matches); err != nil {
				return err
			}
		} else {
			return err
		}
	}
	return nil
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

func (s *Store) loadJSON(name string, v any) error {
	data, err := os.ReadFile(s.path(name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// writeJSON 必须在持有锁时调用，保证写文件与内存状态一致。
func (s *Store) writeJSON(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(name + ".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(name))
}

func (s *Store) saveCandidates() error { return s.writeJSON("candidates.json", s.candidates) }
func (s *Store) saveJobs() error       { return s.writeJSON("jobs.json", s.jobs) }
func (s *Store) saveMatches() error    { return s.writeJSON("matches.json", s.matches) }
