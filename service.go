package main

import (
	"errors"
	"fmt"
	"time"
)

type Service struct {
	store *Store
	gen   *Generator
}

func NewService(store *Store, gen *Generator) *Service {
	return &Service{store: store, gen: gen}
}

type GenerateRequest struct {
	CourseID  string         `json:"courseId"`
	ChapterID string         `json:"chapterId"`
	Types     []QuestionType `json:"types"`
	Count     int            `json:"count"`
}

type GenerateResult struct {
	Created   []*Question `json:"created"`
	Skipped   int         `json:"skipped"`
	Duplicate int         `json:"duplicate"`
	Invalid   int         `json:"invalid"`
}

func (r *GenerateRequest) normalize() error {
	if r.CourseID == "" || r.ChapterID == "" {
		return errors.New("courseId 与 chapterId 均为必填")
	}
	if len(r.Types) == 0 {
		return errors.New("至少选择一种题型")
	}
	seen := map[QuestionType]bool{}
	for _, t := range r.Types {
		if !validQuestionType(t) {
			return fmt.Errorf("不支持的题型: %q", t)
		}
		if seen[t] {
			return fmt.Errorf("题型重复: %q", t)
		}
		seen[t] = true
	}
	if r.Count <= 0 {
		r.Count = 5
	}
	if r.Count > 20 {
		r.Count = 20
	}
	return nil
}

// Generate 在指定章节生成题目，自动完成课程内去重与答案唯一性校验。
func (s *Service) Generate(req GenerateRequest) (*GenerateResult, error) {
	if err := req.normalize(); err != nil {
		return nil, err
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	_, ch, err := s.store.findChapterLocked(req.CourseID, req.ChapterID)
	if err != nil {
		return nil, err
	}
	candidates := s.gen.BuildCandidates(ch, req.Types, req.Count*2)
	res := &GenerateResult{Created: []*Question{}}
	now := time.Now().UTC()
	for _, cand := range candidates {
		if len(res.Created) >= req.Count {
			break
		}
		if err := validateQuestionPayload(cand.Type, cand.Stem, cand.Options, cand.Answer); err != nil {
			res.Invalid++
			continue
		}
		hash := questionHash(req.CourseID, req.ChapterID, cand.Type, cand.Stem, cand.Options)
		if s.store.hashIdx[req.CourseID][hash] {
			res.Duplicate++
			continue
		}
		q := &Question{
			ID:             newID("q"),
			CourseID:       req.CourseID,
			ChapterID:      req.ChapterID,
			ChapterVersion: ch.Version,
			Type:           cand.Type,
			Stem:           cand.Stem,
			Options:        cand.Options,
			Answer:         uniqueSortedCopy(cand.Answer),
			Explanation:    cand.Explanation,
			Evidence:       cand.Evidence,
			Hash:           hash,
			Valid:          true,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		s.store.questions[q.ID] = q
		if s.store.hashIdx[req.CourseID] == nil {
			s.store.hashIdx[req.CourseID] = map[string]bool{}
		}
		s.store.hashIdx[req.CourseID][hash] = true
		res.Created = append(res.Created, q)
	}
	res.Skipped = res.Duplicate + res.Invalid
	if err := s.store.saveLocked(); err != nil {
		return nil, err
	}
	return res, nil
}

// Regenerate 仅重算指定章节当前版本的题目：先移除该章节有效题目，
// 失效题目保留留痕，其他章节题目完全不动。
func (s *Service) Regenerate(req GenerateRequest) (*GenerateResult, error) {
	if err := req.normalize(); err != nil {
		return nil, err
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	_, ch, err := s.store.findChapterLocked(req.CourseID, req.ChapterID)
	if err != nil {
		return nil, err
	}
	for id, q := range s.store.questions {
		if q.ChapterID == req.ChapterID && q.Valid {
			delete(s.store.questions, id)
			if set := s.store.hashIdx[req.CourseID]; set != nil {
				delete(set, q.Hash)
			}
		}
	}
	// 题目被移除即可能影响试卷，先统一标记 stale。
	s.store.markPapersStaleLocked(time.Now().UTC())

	candidates := s.gen.BuildCandidates(ch, req.Types, req.Count*2)
	res := &GenerateResult{Created: []*Question{}}
	now := time.Now().UTC()
	for _, cand := range candidates {
		if len(res.Created) >= req.Count {
			break
		}
		if err := validateQuestionPayload(cand.Type, cand.Stem, cand.Options, cand.Answer); err != nil {
			res.Invalid++
			continue
		}
		hash := questionHash(req.CourseID, req.ChapterID, cand.Type, cand.Stem, cand.Options)
		if s.store.hashIdx[req.CourseID][hash] {
			res.Duplicate++
			continue
		}
		q := &Question{
			ID:             newID("q"),
			CourseID:       req.CourseID,
			ChapterID:      req.ChapterID,
			ChapterVersion: ch.Version,
			Type:           cand.Type,
			Stem:           cand.Stem,
			Options:        cand.Options,
			Answer:         uniqueSortedCopy(cand.Answer),
			Explanation:    cand.Explanation,
			Evidence:       cand.Evidence,
			Hash:           hash,
			Valid:          true,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		s.store.questions[q.ID] = q
		if s.store.hashIdx[req.CourseID] == nil {
			s.store.hashIdx[req.CourseID] = map[string]bool{}
		}
		s.store.hashIdx[req.CourseID][hash] = true
		res.Created = append(res.Created, q)
	}
	res.Skipped = res.Duplicate + res.Invalid
	if err := s.store.saveLocked(); err != nil {
		return nil, err
	}
	return res, nil
}
