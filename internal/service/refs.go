package service

import (
	"fmt"
	"sort"

	"newsletter/internal/model"
)

// sortRefs 让引用始终按“栏目位置 -> 篇序”排列，重排栏目后引用顺序随之更新。
func sortRefs(refs []model.Ref, sectionOrder map[string]int) {
	sort.SliceStable(refs, func(i, j int) bool {
		si, sj := sectionOrder[refs[i].SectionID], sectionOrder[refs[j].SectionID]
		if si != sj {
			return si < sj
		}
		return refs[i].Position < refs[j].Position
	})
}

// AddArticle 把已发布文章加入指定栏目，形成一次新的引用。
func (s *Service) AddArticle(sectionID, articleID string) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	if findSection(b, sectionID) == nil {
		return nil, fmt.Errorf("%w: section %s", ErrNotFound, sectionID)
	}
	if _, ok := s.articles[articleID]; !ok {
		return nil, fmt.Errorf("%w: article %s", ErrNotFound, articleID)
	}
	for _, ref := range b.Refs {
		if ref.SectionID == sectionID && ref.ArticleID == articleID {
			return nil, ErrConflict
		}
	}
	b.Refs = append(b.Refs, model.Ref{
		ID:        s.newID("r"),
		ArticleID: articleID,
		SectionID: sectionID,
	})
	s.appendSelection(articleID)
	s.normalize()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// MoveRef 把引用移动到另一个栏目（同一文章可在多个栏目各持一份引用）。
func (s *Service) MoveRef(refID, toSectionID string) (*model.Briefing, error) {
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
	if findSection(b, toSectionID) == nil {
		return nil, fmt.Errorf("%w: section %s", ErrNotFound, toSectionID)
	}
	for _, other := range b.Refs {
		if other.ID != refID && other.SectionID == toSectionID && other.ArticleID == ref.ArticleID {
			return nil, ErrConflict
		}
	}
	ref.SectionID = toSectionID
	s.normalize()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// ReorderRefs 按给定引用 ID 顺序重排某个栏目内的文章。
func (s *Service) ReorderRefs(sectionID string, orderedRefIDs []string) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	if findSection(b, sectionID) == nil {
		return nil, fmt.Errorf("%w: section %s", ErrNotFound, sectionID)
	}
	indexByID := map[string]int{}
	inSection := 0
	for _, ref := range b.Refs {
		if ref.SectionID == sectionID {
			indexByID[ref.ID] = inSection
			inSection++
		}
	}
	if len(orderedRefIDs) != inSection {
		return nil, fmt.Errorf("%w: expected %d ref ids", ErrBadRequest, inSection)
	}
	for pos, id := range orderedRefIDs {
		idx, ok := indexByID[id]
		if !ok {
			return nil, fmt.Errorf("%w: ref %s not in section", ErrBadRequest, id)
		}
		_ = idx
		for i := range b.Refs {
			if b.Refs[i].ID == id {
				b.Refs[i].Position = pos + 1
			}
		}
	}
	s.normalize()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// RemoveRef 删除一次文章引用（不影响该文章在其他栏目的引用）。
func (s *Service) RemoveRef(refID string) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	if findRef(b, refID) == nil {
		return nil, fmt.Errorf("%w: ref %s", ErrNotFound, refID)
	}
	kept := b.Refs[:0]
	for _, ref := range b.Refs {
		if ref.ID != refID {
			kept = append(kept, ref)
		}
	}
	b.Refs = kept
	s.normalize()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

func (s *Service) appendSelection(articleID string) {
	for _, id := range s.briefing.SelectedArticleIDs {
		if id == articleID {
			return
		}
	}
	s.briefing.SelectedArticleIDs = append(s.briefing.SelectedArticleIDs, articleID)
}
