package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Status of a tracked question.
const (
	StatusOpen   = "open"
	StatusClosed = "closed"
)

// Event types recorded in a question's history chain.
const (
	EventRaised   = "raised"   // question raised in a meeting
	EventAnswered = "answered" // an answer was recorded
	EventClosed   = "closed"   // marked closed
	EventReopened = "reopened" // manually reopened
	EventRestored = "restored" // closed item restored (keeps history)
)

// Event is one entry in a question's history chain.
type Event struct {
	Type      string    `json:"type"`
	MeetingID string    `json:"meetingId,omitempty"`
	Meeting   string    `json:"meeting,omitempty"`
	Excerpt   string    `json:"excerpt,omitempty"`
	Answer    string    `json:"answer,omitempty"`
	Note      string    `json:"note,omitempty"`
	At        time.Time `json:"at"`
}

// Question is a tracked open question merged across meetings.
type Question struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	Key       string    `json:"key"` // normalized text used for cross-meeting merge
	Owner     string    `json:"owner"`
	Status    string    `json:"status"`
	Excerpt   string    `json:"excerpt"` // latest original-text evidence
	History   []Event   `json:"history"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Meeting is an imported meeting record.
type Meeting struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
}

type storeData struct {
	Seq       int                  `json:"seq"`
	Meetings  map[string]*Meeting  `json:"meetings"`
	Questions map[string]*Question `json:"questions"`
}

// Store persists all state in a single JSON file.
type Store struct {
	mu   sync.Mutex
	path string
	data storeData
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	s.data.Meetings = map[string]*Meeting{}
	s.data.Questions = map[string]*Question{}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	}
	if s.data.Meetings == nil {
		s.data.Meetings = map[string]*Meeting{}
	}
	if s.data.Questions == nil {
		s.data.Questions = map[string]*Question{}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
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

func (s *Store) nextIDLocked(prefix string) string {
	s.data.Seq++
	return fmt.Sprintf("%s-%d", prefix, s.data.Seq)
}

// normalizeKey produces the merge key for cross-meeting dedup:
// case-insensitive, whitespace and trailing punctuation removed.
func normalizeKey(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	t = strings.TrimRight(t, "??？?!！!。.~～ ")
	t = strings.Join(strings.Fields(t), " ")
	return t
}

// ListQuestions returns questions ordered by creation time.
func (s *Store) ListQuestions() []*Question {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Question, 0, len(s.data.Questions))
	for _, q := range s.data.Questions {
		cp := *q
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Store) getLocked(id string) (*Question, error) {
	q, ok := s.data.Questions[id]
	if !ok {
		return nil, fmt.Errorf("question %s not found", id)
	}
	return q, nil
}
