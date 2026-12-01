package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Store persists threads and summaries as JSON files on disk.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) threadsPath() string { return filepath.Join(s.dir, "threads.json") }

func (s *Store) summaryPath(threadID string) string {
	safe := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, threadID)
	return filepath.Join(s.dir, "summary-"+safe+".json")
}

// LoadThreads reads all threads. If the file does not exist it seeds it from
// seedThreads so the tool is usable out of the box.
func (s *Store) LoadThreads() ([]Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.threadsPath())
	if errors.Is(err, fs.ErrNotExist) {
		threads := seedThreads()
		if werr := s.writeJSONLocked(s.threadsPath(), threads); werr != nil {
			return nil, werr
		}
		return threads, nil
	}
	if err != nil {
		return nil, err
	}
	var threads []Thread
	if err := json.Unmarshal(data, &threads); err != nil {
		return nil, fmt.Errorf("parse threads.json: %w", err)
	}
	return threads, nil
}

func (s *Store) GetThread(id string) (*Thread, error) {
	threads, err := s.LoadThreads()
	if err != nil {
		return nil, err
	}
	for i := range threads {
		if threads[i].ID == id {
			return &threads[i], nil
		}
	}
	return nil, fs.ErrNotExist
}

// AppendMessage adds a newly arrived reply to a thread and persists it.
func (s *Store) AppendMessage(msg Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.threadsPath())
	if err != nil {
		return err
	}
	var threads []Thread
	if err := json.Unmarshal(data, &threads); err != nil {
		return err
	}
	found := false
	for i := range threads {
		if threads[i].ID == msg.ThreadID {
			msg.Arrival = len(threads[i].Messages)
			threads[i].Messages = append(threads[i].Messages, msg)
			found = true
			break
		}
	}
	if !found {
		return fs.ErrNotExist
	}
	return s.writeJSONLocked(s.threadsPath(), threads)
}

func (s *Store) LoadSummary(threadID string) (*Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.summaryPath(threadID))
	if err != nil {
		return nil, err
	}
	var sum Summary
	if err := json.Unmarshal(data, &sum); err != nil {
		return nil, err
	}
	return &sum, nil
}

func (s *Store) SaveSummary(sum *Summary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSONLocked(s.summaryPath(sum.ThreadID), sum)
}

func (s *Store) writeJSONLocked(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
