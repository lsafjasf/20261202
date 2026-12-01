// Package store persists the app state as a single JSON file. Writes are
// atomic (temp file + rename) and guarded by a RWMutex.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"focusreview/internal/domain"
)

// Store is the JSON-file backed repository.
type Store struct {
	mu   sync.RWMutex
	path string
	data domain.StoreData
}

// ErrNotFound is returned when a requested entity does not exist.
var ErrNotFound = errors.New("记录不存在")

// Open loads the JSON file at path. If the file does not exist it starts with
// an empty document (call Seed to populate demo data).
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: domain.StoreData{Sessions: []domain.FocusSession{}, Reviews: []domain.WeeklyReview{}}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("读取数据文件失败: %w", err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("解析数据文件 %s 失败: %w", path, err)
		}
	}
	if s.data.Sessions == nil {
		s.data.Sessions = []domain.FocusSession{}
	}
	if s.data.Reviews == nil {
		s.data.Reviews = []domain.WeeklyReview{}
	}
	return s, nil
}

// Path returns the backing file path.
func (s *Store) Path() string { return s.path }

// Save atomically writes the current document to disk. Callers must hold the
// lock (the mutating methods do so internally).
func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化数据失败: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("替换数据文件失败: %w", err)
	}
	return nil
}

// ReplaceAll replaces the whole document and persists it (used by seed/reset).
func (s *Store) ReplaceAll(data domain.StoreData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if data.Sessions == nil {
		data.Sessions = []domain.FocusSession{}
	}
	if data.Reviews == nil {
		data.Reviews = []domain.WeeklyReview{}
	}
	s.data = data
	return s.saveLocked()
}

// Snapshot returns a deep-ish copy of the whole document for read-only use.
func (s *Store) Snapshot() domain.StoreData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneData(s.data)
}

// NextSeq returns the next session sequence number and increments the counter.
func (s *Store) NextSeq() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Seq++
	return s.data.Seq
}

// AddSession appends a session and persists.
func (s *Store) AddSession(sess domain.FocusSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Sessions = append(s.data.Sessions, sess)
	return s.saveLocked()
}

// DeleteSession removes a session by id and persists.
func (s *Store) DeleteSession(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, sess := range s.data.Sessions {
		if sess.ID == id {
			s.data.Sessions = append(s.data.Sessions[:i], s.data.Sessions[i+1:]...)
			return s.saveLocked()
		}
	}
	return ErrNotFound
}

// Sessions returns all sessions, optionally filtered by weekID ("" = all).
func (s *Store) Sessions(weekID string) []domain.FocusSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.FocusSession, 0, len(s.data.Sessions))
	for _, sess := range s.data.Sessions {
		if weekID == "" || sess.WeekID == weekID {
			out = append(out, cloneSession(sess))
		}
	}
	return out
}

// GetSession returns one session by id.
func (s *Store) GetSession(id string) (domain.FocusSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sess := range s.data.Sessions {
		if sess.ID == id {
			return cloneSession(sess), nil
		}
	}
	return domain.FocusSession{}, ErrNotFound
}

// Reviews returns all weekly reviews (oldest first by week id).
func (s *Store) Reviews() []domain.WeeklyReview {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.WeeklyReview, 0, len(s.data.Reviews))
	for _, r := range s.data.Reviews {
		out = append(out, cloneReview(r))
	}
	return out
}

// GetReview returns the review for a week.
func (s *Store) GetReview(weekID string) (domain.WeeklyReview, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.data.Reviews {
		if r.WeekID == weekID {
			return cloneReview(r), true
		}
	}
	return domain.WeeklyReview{}, false
}

// UpsertReview inserts or replaces the review for a week and persists.
func (s *Store) UpsertReview(review domain.WeeklyReview) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.data.Reviews {
		if r.WeekID == review.WeekID {
			s.data.Reviews[i] = review
			return s.saveLocked()
		}
	}
	s.data.Reviews = append(s.data.Reviews, review)
	return s.saveLocked()
}

func cloneData(in domain.StoreData) domain.StoreData {
	return domain.StoreData{
		Seq:      in.Seq,
		Sessions: cloneSessions(in.Sessions),
		Reviews:  cloneReviews(in.Reviews),
	}
}

func cloneSessions(in []domain.FocusSession) []domain.FocusSession {
	out := make([]domain.FocusSession, len(in))
	for i, s := range in {
		out[i] = cloneSession(s)
	}
	return out
}

func cloneSession(s domain.FocusSession) domain.FocusSession {
	cp := s
	if s.Interruptions != nil {
		cp.Interruptions = append([]domain.Interruption(nil), s.Interruptions...)
	}
	if s.Analysis != nil {
		a := *s.Analysis
		if s.Analysis.CommonReasons != nil {
			a.CommonReasons = append([]domain.ReasonStat(nil), s.Analysis.CommonReasons...)
			for i := range a.CommonReasons {
				if a.CommonReasons[i].RawReasons != nil {
					a.CommonReasons[i].RawReasons = append([]string(nil), a.CommonReasons[i].RawReasons...)
				}
			}
		}
		if s.Analysis.Suggestions != nil {
			a.Suggestions = append([]string(nil), s.Analysis.Suggestions...)
		}
		cp.Analysis = &a
	}
	return cp
}

func cloneReviews(in []domain.WeeklyReview) []domain.WeeklyReview {
	out := make([]domain.WeeklyReview, len(in))
	for i, r := range in {
		out[i] = cloneReview(r)
	}
	return out
}

func cloneReview(r domain.WeeklyReview) domain.WeeklyReview {
	cp := r
	if r.Adjustments != nil {
		cp.Adjustments = append([]string(nil), r.Adjustments...)
	}
	if r.SessionIDs != nil {
		cp.SessionIDs = append([]string(nil), r.SessionIDs...)
	}
	if r.TaskVersions != nil {
		cp.TaskVersions = append([]domain.TaskVersionRef(nil), r.TaskVersions...)
	}
	if r.Metrics.ReasonStats != nil {
		cp.Metrics.ReasonStats = append([]domain.ReasonStat(nil), r.Metrics.ReasonStats...)
		for i := range cp.Metrics.ReasonStats {
			if cp.Metrics.ReasonStats[i].RawReasons != nil {
				cp.Metrics.ReasonStats[i].RawReasons = append([]string(nil), cp.Metrics.ReasonStats[i].RawReasons...)
			}
		}
	}
	return cp
}
