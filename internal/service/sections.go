package service

import (
	"fmt"

	"newsletter/internal/model"
)

// RenameSection 调整栏目名称（人工编辑，不参与模型重生成）。
func (s *Service) RenameSection(sectionID, name string) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	sec := findSection(b, sectionID)
	if sec == nil {
		return nil, fmt.Errorf("%w: section %s", ErrNotFound, sectionID)
	}
	if name == "" {
		return nil, fmt.Errorf("%w: section name is empty", ErrBadRequest)
	}
	sec.Name = name
	// 导语包含栏目名，未锁定时随栏目名刷新；锁定则保留人工版本。
	s.refreshGenerated()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// ReorderSections 按给定的栏目 ID 顺序重排。
func (s *Service) ReorderSections(orderedIDs []string) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	if len(orderedIDs) != len(b.Sections) {
		return nil, fmt.Errorf("%w: expected %d section ids", ErrBadRequest, len(b.Sections))
	}
	byID := map[string]model.Section{}
	for _, sec := range b.Sections {
		byID[sec.ID] = sec
	}
	next := make([]model.Section, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		sec, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("%w: unknown section %s", ErrBadRequest, id)
		}
		next = append(next, sec)
	}
	b.Sections = next
	s.normalize()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// RemoveSection 删除栏目；其下文章引用一并删除。
func (s *Service) RemoveSection(sectionID string) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	if findSection(b, sectionID) == nil {
		return nil, fmt.Errorf("%w: section %s", ErrNotFound, sectionID)
	}
	kept := b.Sections[:0]
	for _, sec := range b.Sections {
		if sec.ID != sectionID {
			kept = append(kept, sec)
		}
	}
	b.Sections = kept
	keptRefs := b.Refs[:0]
	for _, ref := range b.Refs {
		if ref.SectionID != sectionID {
			keptRefs = append(keptRefs, ref)
		}
	}
	b.Refs = keptRefs
	s.normalize()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// normalize 重算栏目/引用序号并刷新未锁定的生成内容。
func (s *Service) normalize() {
	for i := range s.briefing.Sections {
		s.briefing.Sections[i].Position = i + 1
	}
	// 引用按栏目顺序、再按原篇序排列，保证 Position 稳定。
	order := map[string]int{}
	for i, sec := range s.briefing.Sections {
		order[sec.ID] = i
	}
	sortRefs(s.briefing.Refs, order)
	s.refreshGenerated()
}
