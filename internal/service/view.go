package service

import "matchapp/internal/match"
import "matchapp/internal/store"

const conflictGap = 25.0

// MatchViews 返回全部匹配线程视图，并标注同一候选人跨岗位的评分冲突。
// 冲突仅并列展示依据，不自动修改任何人工结论。
func (s *Service) MatchViews() []store.MatchView {
	records := s.store.ListMatches()
	byCandidate := map[string][]store.MatchRecord{}
	for _, rec := range records {
		byCandidate[rec.CandidateID] = append(byCandidate[rec.CandidateID], rec)
	}

	views := make([]store.MatchView, 0, len(records))
	for _, rec := range records {
		view := s.view(rec)
		latest := match.Latest(rec.Snapshots)
		if latest == nil {
			views = append(views, view)
			continue
		}
		for _, other := range byCandidate[rec.CandidateID] {
			if other.JobID == rec.JobID {
				continue
			}
			otherLatest := match.Latest(other.Snapshots)
			if otherLatest == nil {
				continue
			}
			diff := latest.AdjustedScore - otherLatest.AdjustedScore
			if diff < 0 {
				diff = -diff
			}
			if diff < conflictGap {
				continue
			}
			otherJob, ok := s.store.GetJob(other.JobID)
			title := other.JobID
			if ok {
				title = otherJob.Title
			}
			view.Conflicts = append(view.Conflicts, store.ConflictJob{
				JobID:    other.JobID,
				JobTitle: title,
				Score:    otherLatest.AdjustedScore,
				Level:    otherLatest.Level,
			})
		}
		views = append(views, view)
	}
	return views
}

// GetView 返回单个线程视图。
func (s *Service) GetView(candidateID, jobID string) (store.MatchView, error) {
	rec, ok := s.store.GetMatch(candidateID, jobID)
	if !ok {
		return store.MatchView{}, ErrNotFound
	}
	return s.view(rec), nil
}

func (s *Service) view(rec store.MatchRecord) store.MatchView {
	latest := match.Latest(rec.Snapshots)
	view := store.MatchView{
		MatchRecord:  rec,
		Latest:       latest,
		Comparisons:  match.BuildComparisons(rec.Snapshots),
		ManualLocked: rec.Manual != nil && rec.Manual.Decision == "not_fit",
	}
	if cand, ok := s.store.GetCandidate(rec.CandidateID); ok {
		view.CandidateName = cand.Name
	}
	if job, ok := s.store.GetJob(rec.JobID); ok {
		view.JobTitle = job.Title
	}
	if view.Comparisons == nil {
		view.Comparisons = []store.ScoreComparison{}
	}
	return view
}

// CandidateOverview 聚合某候选人在各岗位上的最新评分与冲突提示。
type CandidateOverview struct {
	Candidate store.Candidate   `json:"candidate"`
	Views     []store.MatchView `json:"views"`
}

// OverviewForCandidate 返回候选人维度概览。
func (s *Service) OverviewForCandidate(candidateID string) (CandidateOverview, error) {
	cand, ok := s.store.GetCandidate(candidateID)
	if !ok {
		return CandidateOverview{}, ErrNotFound
	}
	var views []store.MatchView
	for _, view := range s.MatchViews() {
		if view.CandidateID == candidateID {
			views = append(views, view)
		}
	}
	return CandidateOverview{Candidate: cand, Views: views}, nil
}
