package main

import (
	"errors"
	"time"
)

// ExtractedQuestion is one unanswered question found by the mock model.
type ExtractedQuestion struct {
	Text    string `json:"text"`
	Owner   string `json:"owner"`
	Excerpt string `json:"excerpt"`
}

// ImportResult reports what an import did per extracted question.
type ImportResult struct {
	MeetingID string   `json:"meetingId"`
	Created   []string `json:"created"`
	Merged    []string `json:"merged"`
	Restored  []string `json:"restored"`
}

// ImportMeeting stores the meeting and merges extracted questions.
// Same normalized text => same question chain, across meetings.
// A closed question that reappears is restored to its original chain.
func (s *Store) ImportMeeting(title, content string, items []ExtractedQuestion) (*ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	m := &Meeting{ID: s.nextIDLocked("m"), Title: title, Content: content, CreatedAt: now}
	s.data.Meetings[m.ID] = m

	res := &ImportResult{MeetingID: m.ID}
	byKey := map[string]*Question{}
	for _, q := range s.data.Questions {
		byKey[normalizeKey(q.Text)] = q
	}

	for _, item := range items {
		key := normalizeKey(item.Text)
		if key == "" {
			continue
		}
		ev := Event{Type: EventRaised, MeetingID: m.ID, Meeting: title, Excerpt: item.Excerpt, At: now}
		if existing, ok := byKey[key]; ok {
			existing.History = append(existing.History, ev)
			existing.Excerpt = item.Excerpt
			if existing.Owner == "" {
				existing.Owner = item.Owner
			}
			if existing.Status == StatusClosed {
				existing.Status = StatusOpen
				existing.History = append(existing.History, Event{
					Type: EventRestored, MeetingID: m.ID, Meeting: title,
					Note: "closed question raised again, restored to original chain", At: now,
				})
				res.Restored = append(res.Restored, existing.ID)
			} else {
				res.Merged = append(res.Merged, existing.ID)
			}
			existing.UpdatedAt = now
			continue
		}
		q := &Question{
			ID:        s.nextIDLocked("q"),
			Text:      item.Text,
			Key:       key,
			Owner:     item.Owner,
			Status:    StatusOpen,
			Excerpt:   item.Excerpt,
			History:   []Event{ev},
			CreatedAt: now,
			UpdatedAt: now,
		}
		s.data.Questions[q.ID] = q
		byKey[key] = q
		res.Created = append(res.Created, q.ID)
	}

	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return res, nil
}

// Answer records an answer event on an open question.
func (s *Store) Answer(id, answer string) error {
	if answer == "" {
		return errors.New("answer is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := s.getLocked(id)
	if err != nil {
		return err
	}
	now := time.Now()
	q.History = append(q.History, Event{Type: EventAnswered, Answer: answer, At: now})
	q.UpdatedAt = now
	return s.saveLocked()
}

// Close marks a question closed.
func (s *Store) Close(id string) error {
	return s.transition(id, StatusOpen, StatusClosed, EventClosed)
}

// Reopen reopens a closed question.
func (s *Store) Reopen(id string) error {
	return s.transition(id, StatusClosed, StatusOpen, EventReopened)
}

// Restore brings a closed question back to its original chain.
func (s *Store) Restore(id string) error {
	return s.transition(id, StatusClosed, StatusOpen, EventRestored)
}

func (s *Store) transition(id, from, to, eventType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := s.getLocked(id)
	if err != nil {
		return err
	}
	if q.Status != from {
		return errors.New("invalid status transition: current status is " + q.Status)
	}
	now := time.Now()
	q.Status = to
	q.History = append(q.History, Event{Type: eventType, At: now})
	q.UpdatedAt = now
	return s.saveLocked()
}
