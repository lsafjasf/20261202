package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var errNotFound = errors.New("not found")

type Store struct {
	mu   sync.RWMutex
	path string
	data StoreData
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, err
		}
		return s, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	s.data = seedData()
	summary := buildSummary("2026-12-02", s.data.Submissions, s.data.Summaries, time.Now().UTC())
	s.data.Summaries = append(s.data.Summaries, summary)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

func newID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return prefix + "_" + time.Now().Format("150405.000000")
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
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

func (s *Store) AddSubmission(sub Submission) (Submission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sub.ID == "" {
		sub.ID = newID("sub")
	}
	now := time.Now().UTC()
	if sub.ReportedAt.IsZero() {
		sub.ReportedAt = now
	}
	sub.CreatedAt = now
	if sub.Source == "" {
		sub.Source = "manual"
	}
	s.data.Submissions = append(s.data.Submissions, sub)
	if err := s.saveLocked(); err != nil {
		return Submission{}, err
	}
	return sub, nil
}

func (s *Store) Submissions(date string) []Submission {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Submission, 0)
	for _, sub := range s.data.Submissions {
		if date == "" || sub.Date == date || sub.Date == previousDate(date) {
			out = append(out, sub)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReportedAt.Before(out[j].ReportedAt) })
	return out
}

func (s *Store) Generate(date string) (DisplaySummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	summary := buildSummary(date, s.data.Submissions, s.data.Summaries, time.Now().UTC())
	kept := s.data.Summaries[:0]
	for _, item := range s.data.Summaries {
		if item.Date != date {
			kept = append(kept, item)
		}
	}
	s.data.Summaries = append(kept, summary)
	if err := s.saveLocked(); err != nil {
		return DisplaySummary{}, err
	}
	return displaySummary(summary), nil
}

func (s *Store) LatestSummary(date string) (*DisplaySummary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest *Summary
	for i := range s.data.Summaries {
		item := &s.data.Summaries[i]
		if date != "" && item.Date != date {
			continue
		}
		if latest == nil || item.UpdatedAt.After(latest.UpdatedAt) {
			latest = item
		}
	}
	if latest == nil {
		return nil, false
	}
	out := displaySummary(*latest)
	return &out, true
}

func (s *Store) UpdateSummary(summary Summary) (Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	summary.UpdatedAt = time.Now().UTC()
	for i := range s.data.Summaries {
		if s.data.Summaries[i].ID == summary.ID {
			s.data.Summaries[i] = summary
			if err := s.saveLocked(); err != nil {
				return Summary{}, err
			}
			return summary, nil
		}
	}
	return Summary{}, errNotFound
}

func (s *Store) SaveDraft(summary Summary, draftID, title string) (Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if title == "" {
		title = summary.Title
	}
	if draftID != "" {
		for i := range s.data.Drafts {
			if s.data.Drafts[i].ID == draftID {
				s.data.Drafts[i].Summary = summary
				s.data.Drafts[i].Title = title
				s.data.Drafts[i].UpdatedAt = now
				if err := s.saveLocked(); err != nil {
					return Draft{}, err
				}
				return s.data.Drafts[i], nil
			}
		}
	}
	draft := Draft{
		ID:        newID("draft"),
		SummaryID: summary.ID,
		Title:     title,
		Summary:   summary,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.data.Drafts = append(s.data.Drafts, draft)
	if err := s.saveLocked(); err != nil {
		return Draft{}, err
	}
	return draft, nil
}

func (s *Store) Drafts() []Draft {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Draft, 0, len(s.data.Drafts))
	out = append(out, s.data.Drafts...)
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Store) Draft(id string) (Draft, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, draft := range s.data.Drafts {
		if draft.ID == id {
			return draft, nil
		}
	}
	return Draft{}, errNotFound
}

func (s *Store) DeleteDraft(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Drafts {
		if s.data.Drafts[i].ID == id {
			s.data.Drafts = append(s.data.Drafts[:i], s.data.Drafts[i+1:]...)
			return s.saveLocked()
		}
	}
	return errNotFound
}

func (s *Store) Bootstrap(date string) Bootstrap {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if date == "" {
		date = "2026-12-02"
	}
	subs := make([]Submission, 0)
	people := map[string]bool{}
	timezones := map[string]bool{}
	blockerStatus := map[string]string{}
	blockerSeen := map[string]time.Time{}
	for _, sub := range s.data.Submissions {
		if sub.Date == date || sub.Date == previousDate(date) {
			subs = append(subs, sub)
			people[sub.Person] = true
			timezones[sub.Timezone] = true
			if sub.Date != date {
				continue
			}
			for _, blocker := range sub.Blockers {
				key := normalizeText(blocker.Title)
				if prior, ok := blockerSeen[key]; !ok || sub.ReportedAt.After(prior) {
					blockerSeen[key] = sub.ReportedAt
					blockerStatus[key] = normalizeStatus(blocker.Status)
				}
			}
		}
	}
	open := 0
	for _, status := range blockerStatus {
		if status != "resolved" {
			open++
		}
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i].ReportedAt.After(subs[j].ReportedAt) })
	var latest *Summary
	for i := range s.data.Summaries {
		if s.data.Summaries[i].Date != date {
			continue
		}
		if latest == nil || s.data.Summaries[i].UpdatedAt.After(latest.UpdatedAt) {
			latest = &s.data.Summaries[i]
		}
	}
	drafts := make([]Draft, 0, len(s.data.Drafts))
	drafts = append(drafts, s.data.Drafts...)
	sort.Slice(drafts, func(i, j int) bool { return drafts[i].UpdatedAt.After(drafts[j].UpdatedAt) })
	result := Bootstrap{
		Date:        date,
		Submissions: subs,
		Drafts:      drafts,
		Stats: BootstrapStats{
			Submissions:  len(subs),
			People:       len(people),
			Timezones:    len(timezones),
			OpenBlockers: open,
		},
	}
	if latest != nil {
		display := displaySummary(*latest)
		result.Summary = &display
	}
	return result
}

func displaySummary(summary Summary) DisplaySummary {
	people := map[string]bool{}
	timezones := map[string]bool{}
	for _, source := range summary.Sources {
		people[source.Person] = true
		timezones[source.Timezone] = true
	}
	return DisplaySummary{
		Summary:         summary,
		SubmissionCount: len(summary.Sources),
		PeopleCount:     len(people),
		TimezoneCount:   len(timezones),
		MergedCount:     summary.MergedCount,
	}
}

func previousDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}
