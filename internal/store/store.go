package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"scheduler/internal/scheduler"
)

type State struct {
	Tasks    []*scheduler.Task  `json:"tasks"`
	Settings scheduler.Settings `json:"settings"`
	Version  int                `json:"version"`
}

// Store 把全部状态保存到单个 JSON 文件，写入采用临时文件 + rename 原子替换。
type Store struct {
	mu    sync.Mutex
	path  string
	state State
}

func New(path string, defaultSettings scheduler.Settings) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		s.state = State{Tasks: []*scheduler.Task{}, Settings: defaultSettings}
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err := json.Unmarshal(data, &s.state); err != nil {
		return nil, err
	}
	if s.state.Tasks == nil {
		s.state.Tasks = []*scheduler.Task{}
	}
	return s, nil
}

func (s *Store) Mutate(fn func(*State) error) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.state); err != nil {
		return s.snapshot(), err
	}
	s.state.Version++
	if err := s.persistLocked(); err != nil {
		return s.snapshot(), err
	}
	return s.snapshot(), nil
}

func (s *Store) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

func (s *Store) snapshot() State {
	tasks := make([]*scheduler.Task, len(s.state.Tasks))
	copy(tasks, s.state.Tasks)
	return State{Tasks: tasks, Settings: s.state.Settings, Version: s.state.Version}
}

func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
