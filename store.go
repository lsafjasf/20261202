package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store keeps all threads in memory and persists them to a JSON file.
type Store struct {
	mu      sync.Mutex
	path    string
	Threads map[string]*Thread `json:"threads"` // by thread ID
	byKey   map[string]string  // normalized subject -> thread ID
	nextID  int
}

type storeFile struct {
	Threads map[string]*Thread `json:"threads"`
	NextID  int                `json:"nextId"`
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path, Threads: map[string]*Thread{}, byKey: map[string]string{}, nextID: 1}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var f storeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	s.Threads = f.Threads
	s.nextID = f.NextID
	if s.nextID < 1 {
		s.nextID = 1
	}
	for id, t := range s.Threads {
		s.byKey[t.Key] = id
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	f := storeFile{Threads: s.Threads, NextID: s.nextID}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// normalizeSubject strips Re:/Fwd: prefixes and whitespace so the same
// conversation reported by different accounts maps to one merge key.
func normalizeSubject(subject string) string {
	s := strings.ToLower(strings.TrimSpace(subject))
	for {
		switch {
		case strings.HasPrefix(s, "re:"):
			s = strings.TrimSpace(s[3:])
		case strings.HasPrefix(s, "fwd:"):
			s = strings.TrimSpace(s[4:])
		case strings.HasPrefix(s, "回复:"):
			s = strings.TrimSpace(s[len("回复:"):])
		case strings.HasPrefix(s, "转发:"):
			s = strings.TrimSpace(s[len("转发:"):])
		default:
			return s
		}
	}
}

// Ingest adds a new email. It dedupes by Message-ID, merges cross-account
// duplicates of the same thread, and incrementally re-scores only the
// affected thread. Manual overrides are never touched. Returns the thread
// and whether anything changed.
func (s *Store) Ingest(m Message) (*Thread, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := normalizeSubject(m.Subject)
	now := time.Now()

	// Exact dedupe: same Message-ID already stored (possibly via another account).
	for _, t := range s.Threads {
		if t.hasMessageID(m.MessageID) {
			changed := false
			if m.Account != "" && !t.hasAccount(m.Account) {
				t.Accounts = append(t.Accounts, m.Account)
				sort.Strings(t.Accounts)
				changed = true
			}
			if changed {
				if err := s.saveLocked(); err != nil {
					return nil, false, err
				}
			}
			return t, changed, nil
		}
	}

	t, ok := s.Threads[s.byKey[key]]
	if !ok {
		// New thread.
		t = &Thread{
			ID:       fmt.Sprintf("t%04d", s.nextID),
			Key:      key,
			Subject:  strings.TrimSpace(m.Subject),
			Messages: []Message{},
		}
		s.nextID++
		s.Threads[t.ID] = t
		s.byKey[key] = t.ID
	}

	if m.ID == "" {
		m.ID = fmt.Sprintf("%s-m%02d", t.ID, len(t.Messages)+1)
	}
	t.Messages = append(t.Messages, m)
	sort.SliceStable(t.Messages, func(i, j int) bool { return t.Messages[i].Date.Before(t.Messages[j].Date) })
	if m.Account != "" && !t.hasAccount(m.Account) {
		t.Accounts = append(t.Accounts, m.Account)
		sort.Strings(t.Accounts)
	}
	t.UpdatedAt = now

	// Incremental re-rank: re-score only this thread. Override wins, so the
	// effective priority stays put when the user pinned it manually.
	res := scoreThread(t, now)
	oldEffective := t.EffectivePriority()
	t.AutoPriority = res.priority
	t.Reasons = res.reasons
	newEffective := t.EffectivePriority()
	if oldEffective != "" && newEffective != oldEffective {
		change := PriorityChange{
			At:            now,
			From:          oldEffective,
			To:            newEffective,
			SourceMessage: m.ID,
			SourceAccount: m.Account,
		}
		if t.Override != nil {
			change.OverrideReason = t.Override.Reason
		}
		t.History = append(t.History, change)
	}

	if err := s.saveLocked(); err != nil {
		return nil, false, err
	}
	return t, true, nil
}

// SetOverride applies a manual priority adjustment with a reason.
func (s *Store) SetOverride(threadID string, p Priority, reason string) (*Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.Threads[threadID]
	if !ok {
		return nil, fmt.Errorf("thread %s not found", threadID)
	}
	old := t.EffectivePriority()
	t.Override = &Override{Priority: p, Reason: reason, At: time.Now()}
	if old != p {
		t.History = append(t.History, PriorityChange{
			At:             time.Now(),
			From:           old,
			To:             p,
			SourceMessage:  "manual",
			OverrideReason: reason,
		})
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return t, nil
}

// ClearOverride removes the manual pin; the thread falls back to AutoPriority.
func (s *Store) ClearOverride(threadID string) (*Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.Threads[threadID]
	if !ok {
		return nil, fmt.Errorf("thread %s not found", threadID)
	}
	old := t.EffectivePriority()
	t.Override = nil
	if t.EffectivePriority() != old {
		t.History = append(t.History, PriorityChange{
			At:            time.Now(),
			From:          old,
			To:            t.EffectivePriority(),
			SourceMessage: "manual-clear",
		})
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return t, nil
}

// List returns threads sorted by effective priority (high first), then by
// most recent activity. The optional query filters subject/from/body.
func (s *Store) List(query string) []*Thread {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Thread
	q := strings.ToLower(strings.TrimSpace(query))
	for _, t := range s.Threads {
		if q != "" && !threadMatches(t, q) {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := priorityRank(out[i].EffectivePriority()), priorityRank(out[j].EffectivePriority())
		if ri != rj {
			return ri > rj
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

func threadMatches(t *Thread, q string) bool {
	if strings.Contains(strings.ToLower(t.Subject), q) {
		return true
	}
	for _, m := range t.Messages {
		if strings.Contains(strings.ToLower(m.From), q) ||
			strings.Contains(strings.ToLower(m.Body), q) {
			return true
		}
	}
	return false
}
