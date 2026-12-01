package service

import (
	"fmt"

	"newsletter/internal/model"
)

// RefUpdate 是引用层面的人工编辑请求，nil 字段表示不修改。
type RefUpdate struct {
	Title         *string `json:"title"`
	Summary       *string `json:"summary"`
	TitleLocked   *bool   `json:"titleLocked"`
	SummaryLocked *bool   `json:"summaryLocked"`
}

// BriefingUpdate 是简报总标题/导语的人工编辑请求。
type BriefingUpdate struct {
	Title       *string `json:"title"`
	Intro       *string `json:"intro"`
	TitleLocked *bool   `json:"titleLocked"`
	IntroLocked *bool   `json:"introLocked"`
}

// UpdateRef 写入人工内容并更新锁定状态。
// 仅切换锁定、不提供文本时不会触发模型重写。
func (s *Service) UpdateRef(refID string, req RefUpdate) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	ref := findRef(b, refID)
	if ref == nil {
		return nil, fmt.Errorf("%w: ref %s", ErrNotFound, refID)
	}
	if req.TitleLocked != nil {
		ref.TitleLocked = *req.TitleLocked
	}
	if req.SummaryLocked != nil {
		ref.SummaryLocked = *req.SummaryLocked
	}
	if req.Title != nil {
		ref.GeneratedTitle = *req.Title
	}
	if req.Summary != nil {
		ref.GeneratedSummary = *req.Summary
	}
	// 结构未变，仅刷新其他未锁定内容（例如导语里的篇数不受影响，这里保持幂等）。
	s.refreshGenerated()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// UpdateBriefing 写入人工总标题/导语并更新锁定状态。
func (s *Service) UpdateBriefing(req BriefingUpdate) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	if req.TitleLocked != nil {
		b.TitleLocked = *req.TitleLocked
	}
	if req.IntroLocked != nil {
		b.IntroLocked = *req.IntroLocked
	}
	if req.Title != nil {
		b.Title = *req.Title
	}
	if req.Intro != nil {
		b.Intro = *req.Intro
	}
	s.refreshGenerated()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// ListArticles 返回全部已发布文章（只读素材）。
func (s *Service) ListArticles() []model.Article {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.articleList()
}

// GetBriefing 返回当前简报的深拷贝；尚未生成时返回 nil。
func (s *Service) GetBriefing() *model.Briefing {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.briefing == nil {
		return nil
	}
	return cloneBriefing(s.briefing)
}
