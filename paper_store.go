package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// CreatePaper 基于当前有效题目生成试卷快照，记录各章节版本基线。
func (s *Store) CreatePaper(courseID, title string, questionIDs []string) (*Paper, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("paper title is required")
	}
	if len(questionIDs) == 0 {
		return nil, errors.New("paper must contain at least one question")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.getCourseLocked(courseID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(questionIDs))
	versions := map[string]int{}
	for _, qid := range questionIDs {
		if seen[qid] {
			continue
		}
		q, ok := s.questions[qid]
		if !ok || q.CourseID != courseID {
			return nil, fmt.Errorf("%w: question %s", errNotFound, qid)
		}
		seen[qid] = true
		ids = append(ids, qid)
		versions[q.ChapterID] = q.ChapterVersion
	}

	now := time.Now().UTC()
	p := &Paper{
		ID:              newID("paper"),
		CourseID:        c.ID,
		Title:           title,
		QuestionIDs:     ids,
		ChapterVersions: versions,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	s.papers[p.ID] = p
	s.markPapersStaleLocked(now)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Store) ListPapers(courseID string) []*Paper {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*Paper
	for _, p := range s.papers {
		if courseID == "" || p.CourseID == courseID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Store) GetPaper(id string) (*Paper, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.papers[id]
	if !ok {
		return nil, fmt.Errorf("%w: paper %s", errNotFound, id)
	}
	return p, nil
}

func (s *Store) DeletePaper(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.papers[id]; !ok {
		return fmt.Errorf("%w: paper %s", errNotFound, id)
	}
	delete(s.papers, id)
	return s.saveLocked()
}

// PaperDetail 试卷预览：题目快照与失效原因一并返回。
type PaperDetail struct {
	Paper     *Paper      `json:"paper"`
	Questions []*Question `json:"questions"`
	Missing   []string    `json:"missing"`
}

func (s *Store) GetPaperDetail(id string) (*PaperDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.papers[id]
	if !ok {
		return nil, fmt.Errorf("%w: paper %s", errNotFound, id)
	}
	d := &PaperDetail{Paper: p, Questions: []*Question{}, Missing: []string{}}
	for _, qid := range p.QuestionIDs {
		if q, ok := s.questions[qid]; ok {
			d.Questions = append(d.Questions, q)
		} else {
			d.Missing = append(d.Missing, qid)
		}
	}
	return d, nil
}
