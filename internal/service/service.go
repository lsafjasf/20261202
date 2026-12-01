// Package service 编排存储与 mock 匹配引擎，承载人工结论保护与冲突检测规则。
package service

import (
	"errors"
	"time"

	"matchapp/internal/match"
	"matchapp/internal/store"
	"matchapp/internal/util"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
	ErrNoLatest     = errors.New("match thread has no snapshot yet")
	ErrBadDecision  = errors.New("decision must be fit or not_fit")
)

type Service struct {
	store *store.Store
	now   func() time.Time
}

func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now}
}

func (s *Service) stamp() string {
	return s.now().Format(time.RFC3339)
}

// lockMessage 在线程已有人工否定结论时生成不可覆盖提示。
func lockMessage(manual *store.ManualConclusion) (bool, string) {
	if manual != nil && manual.Decision == "not_fit" {
		return true, "线程已存在人工否定结论（" + manual.At + "），重新计算仅新增快照，不会覆盖人工结论"
	}
	return false, ""
}

// CreateMatch 对候选人与岗位生成首次匹配快照；已存在线程时直接返回当前视图。
func (s *Service) CreateMatch(candidateID, jobID string) (store.MatchView, error) {
	cand, ok := s.store.GetCandidate(candidateID)
	if !ok {
		return store.MatchView{}, ErrNotFound
	}
	job, ok := s.store.GetJob(jobID)
	if !ok {
		return store.MatchView{}, ErrNotFound
	}
	if rec, ok := s.store.GetMatch(candidateID, jobID); ok {
		return s.view(rec), nil
	}

	locked, msg := lockMessage(nil)
	snap := match.Analyze(cand, job, nil, nil, match.ReasonInitial, locked, msg,
		s.stamp(), util.NewID())
	now := s.stamp()
	rec := store.MatchRecord{
		ID:          util.NewID(),
		CandidateID: candidateID,
		JobID:       jobID,
		ManualMarks: map[string]bool{},
		Snapshots:   []store.MatchSnapshot{snap},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.store.UpsertMatch(rec); err != nil {
		return store.MatchView{}, err
	}
	return s.view(rec), nil
}

// Recalculate 使用调整后的权重新增一个评分快照，旧快照保留并列展示。
func (s *Service) Recalculate(candidateID, jobID string, weights map[string]int) (store.MatchView, error) {
	if len(weights) == 0 {
		return store.MatchView{}, ErrInvalidInput
	}
	cand, job, rec, err := s.load(candidateID, jobID)
	if err != nil {
		return store.MatchView{}, err
	}
	locked, msg := lockMessage(rec.Manual)
	snap := match.Analyze(cand, job, weights, rec.ManualMarks, match.ReasonWeightChange,
		locked, msg, s.stamp(), util.NewID())
	rec.Snapshots = append(rec.Snapshots, snap)
	rec.UpdatedAt = s.stamp()
	if err := s.store.UpsertMatch(rec); err != nil {
		return store.MatchView{}, err
	}
	return s.view(rec), nil
}

// UpdateMarks 保存人工标记不匹配的技能，并基于当前权重生成调整后快照。
func (s *Service) UpdateMarks(candidateID, jobID string, marks []string) (store.MatchView, error) {
	cand, job, rec, err := s.load(candidateID, jobID)
	if err != nil {
		return store.MatchView{}, err
	}
	markSet := map[string]bool{}
	valid := map[string]bool{}
	for _, req := range job.Requirements {
		valid[req.Name] = true
	}
	for _, name := range marks {
		if !valid[name] {
			return store.MatchView{}, ErrInvalidInput
		}
		markSet[name] = true
	}

	latest := match.Latest(rec.Snapshots)
	if latest == nil {
		return store.MatchView{}, ErrNoLatest
	}
	locked, msg := lockMessage(rec.Manual)
	snap := match.Analyze(cand, job, latest.Weights, markSet, match.ReasonWeightChange,
		locked, msg, s.stamp(), util.NewID())
	rec.ManualMarks = markSet
	rec.Snapshots = append(rec.Snapshots, snap)
	rec.UpdatedAt = s.stamp()
	if err := s.store.UpsertMatch(rec); err != nil {
		return store.MatchView{}, err
	}
	return s.view(rec), nil
}

// SaveManual 保存或更新线程级人工结论。该字段独立于快照，重算只追加快照、永不修改它。
func (s *Service) SaveManual(candidateID, jobID, decision, note, by string) (store.MatchView, error) {
	if decision != "fit" && decision != "not_fit" {
		return store.MatchView{}, ErrBadDecision
	}
	_, _, rec, err := s.load(candidateID, jobID)
	if err != nil {
		return store.MatchView{}, err
	}
	rec.Manual = &store.ManualConclusion{
		Decision: decision,
		Note:     note,
		By:       by,
		At:       s.stamp(),
	}
	rec.UpdatedAt = s.stamp()
	if err := s.store.UpsertMatch(rec); err != nil {
		return store.MatchView{}, err
	}
	return s.view(rec), nil
}

// BumpJobVersion 保存岗位新版本：归档旧要求，触发该岗位全部线程追加版本变更快照。
func (s *Service) BumpJobVersion(jobID, note string, reqs []store.SkillRequirement) (store.Job, error) {
	if len(reqs) == 0 {
		return store.Job{}, ErrInvalidInput
	}
	job, ok := s.store.GetJob(jobID)
	if !ok {
		return store.Job{}, ErrNotFound
	}
	old := store.JobSnapshot{
		Version:      job.Version,
		Note:         "版本升级前归档",
		Requirements: job.Requirements,
		UpdatedAt:    s.stamp(),
	}
	job.History = append(job.History, old)
	job.Version++
	job.Requirements = reqs
	if err := s.store.UpdateJob(job); err != nil {
		return store.Job{}, err
	}

	for _, rec := range s.store.ListMatches() {
		if rec.JobID != jobID {
			continue
		}
		cand, ok := s.store.GetCandidate(rec.CandidateID)
		if !ok {
			continue
		}
		latest := match.Latest(rec.Snapshots)
		weights := map[string]int{}
		if latest != nil {
			weights = latest.Weights
		}
		locked, msg := lockMessage(rec.Manual)
		snap := match.Analyze(cand, job, weights, rec.ManualMarks,
			match.ReasonJobVersionChange, locked, msg, s.stamp(), util.NewID())
		rec.Snapshots = append(rec.Snapshots, snap)
		rec.UpdatedAt = s.stamp()
		if err := s.store.UpsertMatch(rec); err != nil {
			return store.Job{}, err
		}
	}
	return job, nil
}

func (s *Service) load(candidateID, jobID string) (store.Candidate, store.Job, store.MatchRecord, error) {
	cand, ok := s.store.GetCandidate(candidateID)
	if !ok {
		return cand, store.Job{}, store.MatchRecord{}, ErrNotFound
	}
	job, ok := s.store.GetJob(jobID)
	if !ok {
		return cand, job, store.MatchRecord{}, ErrNotFound
	}
	rec, ok := s.store.GetMatch(candidateID, jobID)
	if !ok {
		return cand, job, rec, ErrNotFound
	}
	return cand, job, rec, nil
}
