package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type evaluationFile struct {
	Version     int          `json:"version"`
	Evaluations []Evaluation `json:"evaluations"`
}

type Store struct {
	mu        sync.Mutex
	path      string
	evals     []Evaluation
	byRequest map[string]int
}

func NewStore(path string) (*Store, error) {
	store := &Store{
		path:      path,
		byRequest: make(map[string]int),
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := store.persist([]Evaluation{}); err != nil {
			return nil, err
		}
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read evaluations: %w", err)
	}
	var file evaluationFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode evaluations: %w", err)
	}
	store.evals = file.Evaluations
	for i, eval := range store.evals {
		if eval.RequestID != "" {
			store.byRequest[evaluationRequestKey(eval)] = i
		}
	}
	return store, nil
}

func (s *Store) Submit(eval Evaluation) (Evaluation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if eval.RequestID != "" {
		if index, exists := s.byRequest[evaluationRequestKey(eval)]; exists {
			return s.evals[index], false, nil
		}
	}
	version := 0
	latestID := ""
	for _, existing := range s.evals {
		if existing.SeriesKey != eval.SeriesKey {
			continue
		}
		if existing.Version > version {
			version = existing.Version
			latestID = existing.ID
		}
	}
	eval.ID = newID("ev")
	eval.Version = version + 1
	eval.SupersedesID = latestID
	eval.CreatedAt = time.Now().UTC()

	next := make([]Evaluation, len(s.evals), len(s.evals)+1)
	copy(next, s.evals)
	next = append(next, eval)
	if err := s.persist(next); err != nil {
		return Evaluation{}, false, err
	}
	s.evals = next
	if eval.RequestID != "" {
		s.byRequest[evaluationRequestKey(eval)] = len(next) - 1
	}
	return eval, true, nil
}

func (s *Store) SeriesCounts(evaluatorID string) map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()

	counts := make(map[string]int)
	for _, eval := range s.evals {
		if eval.EvaluatorID == evaluatorID {
			counts[eval.SeriesKey]++
		}
	}
	return counts
}

func (s *Store) Latest() []Evaluation {
	s.mu.Lock()
	defer s.mu.Unlock()

	latest := make(map[string]Evaluation)
	for _, eval := range s.evals {
		current, exists := latest[eval.SeriesKey]
		if !exists || eval.Version > current.Version {
			latest[eval.SeriesKey] = eval
		}
	}
	rows := make([]Evaluation, 0, len(latest))
	for _, eval := range latest {
		rows = append(rows, eval)
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].CreatedAt.Before(rows[j].CreatedAt)
	})
	return rows
}

func (s *Store) RetainedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.evals)
}

func (s *Store) IsCanonical(eval Evaluation) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	latestID := ""
	latestVersion := 0
	for _, existing := range s.evals {
		if existing.SeriesKey == eval.SeriesKey && existing.Version > latestVersion {
			latestVersion = existing.Version
			latestID = existing.ID
		}
	}
	return latestID == eval.ID
}

func (s *Store) All() []Evaluation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Evaluation(nil), s.evals...)
}

func (s *Store) persist(evals []Evaluation) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create evaluation directory: %w", err)
	}
	file := evaluationFile{Version: 1, Evaluations: evals}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode evaluations: %w", err)
	}
	data = append(data, '\n')

	temp, err := os.CreateTemp(dir, ".evaluations-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary evaluations: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("set evaluation permissions: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write evaluations: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync evaluations: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close evaluations: %w", err)
	}
	if err := os.Rename(tempName, s.path); err != nil {
		return fmt.Errorf("replace evaluations: %w", err)
	}
	return nil
}

func newID(prefix string) string {
	var bytes [12]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(bytes[:])
}

func evaluationRequestKey(eval Evaluation) string {
	return eval.EvaluatorID + "\x00" + eval.RequestID
}
