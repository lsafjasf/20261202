package app

import (
	"errors"
	"fmt"
	"strings"

	"titlecompare/internal/domain"
	"titlecompare/internal/model"
	"titlecompare/internal/store"
)

// SaveComparison 记录两条候选的并列比较结果与选择理由。
func (svc *Service) SaveComparison(projectID string, req ComparisonRequest) (domain.Project, error) {
	req.Reason = strings.TrimSpace(req.Reason)
	if req.CandidateAID == "" || req.CandidateBID == "" || req.WinnerID == "" {
		return domain.Project{}, fmt.Errorf("%w: 必须选择两条候选并指定胜出方", ErrValidation)
	}
	if req.CandidateAID == req.CandidateBID {
		return domain.Project{}, fmt.Errorf("%w: 并列比较必须选择两条不同候选", ErrValidation)
	}
	if req.WinnerID != req.CandidateAID && req.WinnerID != req.CandidateBID {
		return domain.Project{}, fmt.Errorf("%w: 胜出方必须是参与比较的候选之一", ErrValidation)
	}
	if len([]rune(req.Reason)) < 4 {
		return domain.Project{}, fmt.Errorf("%w: 选择理由至少需要 4 个字符", ErrValidation)
	}

	err := svc.store.Mutate(func(db *domain.DB) error {
		p, ok := db.Projects[projectID]
		if !ok {
			return fmt.Errorf("%w: 项目不存在", store.ErrNotFound)
		}
		a := findCandidate(p, req.CandidateAID)
		b := findCandidate(p, req.CandidateBID)
		if a == nil || b == nil {
			return fmt.Errorf("%w: 候选不存在", store.ErrNotFound)
		}
		p.Comparisons = append(p.Comparisons, domain.Comparison{
			ID:         newID("cmp"),
			CandidateA: a.ID,
			VersionA:   a.ActiveV,
			CandidateB: b.ID,
			VersionB:   b.ActiveV,
			WinnerID:   req.WinnerID,
			Reason:     req.Reason,
			CreatedAt:  nowUTC(),
		})
		p.UpdatedAt = nowUTC()
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return svc.store.ProjectSnapshot(projectID)
}

type ComparisonRequest struct {
	CandidateAID string `json:"candidateAId"`
	CandidateBID string `json:"candidateBId"`
	WinnerID     string `json:"winnerId"`
	Reason       string `json:"reason"`
}

// SaveFinalChoice 保存最终标题；依据为必填，并固化候选版本、事实版本与评分规则版本。
func (svc *Service) SaveFinalChoice(projectID string, req FinalChoiceRequest) (domain.Project, error) {
	req.Basis = strings.TrimSpace(req.Basis)
	if req.CandidateID == "" {
		return domain.Project{}, fmt.Errorf("%w: 必须选择一条候选", ErrValidation)
	}
	if len([]rune(req.Basis)) < 4 {
		return domain.Project{}, fmt.Errorf("%w: 最终选择依据至少需要 4 个字符", ErrValidation)
	}

	err := svc.store.Mutate(func(db *domain.DB) error {
		p, ok := db.Projects[projectID]
		if !ok {
			return fmt.Errorf("%w: 项目不存在", store.ErrNotFound)
		}
		c := findCandidate(p, req.CandidateID)
		if c == nil {
			return fmt.Errorf("%w: 候选不存在", store.ErrNotFound)
		}
		v := activeVersion(c)
		choice := domain.FinalChoice{
			ID:           newID("fin"),
			CandidateID:  c.ID,
			TitleVersion: v.Version,
			TitleText:    v.Text,
			FactVersion:  v.FactVersion,
			ScoreRule:    v.ScoreSnapshot.RuleVersion,
			Basis:        req.Basis,
			ComparisonID: strings.TrimSpace(req.ComparisonID),
			CreatedAt:    nowUTC(),
		}
		p.FinalChoices = append(p.FinalChoices, choice)
		p.ActiveChoice = choice.ID
		p.UpdatedAt = nowUTC()
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return svc.store.ProjectSnapshot(projectID)
}

type FinalChoiceRequest struct {
	CandidateID  string `json:"candidateId"`
	Basis        string `json:"basis"`
	ComparisonID string `json:"comparisonId"`
}

// BumpScoringRule 升级评分规则并按新规则重算所有候选活动版本，旧评分快照完整保留。
func (svc *Service) BumpScoringRule(projectID string) (domain.Project, error) {
	err := svc.store.Mutate(func(db *domain.DB) error {
		p, ok := db.Projects[projectID]
		if !ok {
			return fmt.Errorf("%w: 项目不存在", store.ErrNotFound)
		}
		db.ScoringRuleVersion++
		for i := range p.Candidates {
			c := &p.Candidates[i]
			v := activeVersion(c)
			if v.ScoreSnapshot.RuleVersion == db.ScoringRuleVersion {
				continue
			}
			next := len(c.Versions) + 1
			c.Versions = append(c.Versions, domain.TitleVersion{
				Version:       next,
				Text:          v.Text,
				Note:          fmt.Sprintf("评分规则升级 v%d，按新规则重新评分", db.ScoringRuleVersion),
				FactVersion:   v.FactVersion,
				FactSnapshot:  v.FactSnapshot,
				ScoreSnapshot: model.Score(v.Text, v.FactSnapshot, db.ScoringRuleVersion),
				CreatedAt:     nowUTC(),
			})
			c.ActiveV = next
		}
		p.UpdatedAt = nowUTC()
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return svc.store.ProjectSnapshot(projectID)
}

// BumpFactRule 重新抽取事实约束：生成新事实版本，旧版本保留；候选版本标记其事实依据。
func (svc *Service) BumpFactRule(projectID string) (domain.Project, error) {
	err := svc.store.Mutate(func(db *domain.DB) error {
		p, ok := db.Projects[projectID]
		if !ok {
			return fmt.Errorf("%w: 项目不存在", store.ErrNotFound)
		}
		db.FactRuleVersion++
		facts := model.Extract(p.Summary, db.FactRuleVersion)
		facts.Version = len(p.Facts) + 1
		p.Facts = append(p.Facts, facts)
		p.ActiveFactV = facts.Version
		p.UpdatedAt = nowUTC()
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return svc.store.ProjectSnapshot(projectID)
}

// RuleVersions 返回全局规则版本，供前端展示冲突背景。
func (svc *Service) RuleVersions() (scoring, fact int) {
	snap := svc.store.Snapshot()
	return snap.ScoringRuleVersion, snap.FactRuleVersion
}

func IsNotFound(err error) bool { return errors.Is(err, store.ErrNotFound) }
