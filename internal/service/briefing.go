package service

import (
	"fmt"
	"strings"

	"briefgen/internal/model"
	"briefgen/internal/store"
)

type CreateBriefingInput struct {
	Keyword  string `json:"keyword"`
	Audience string `json:"audience"`
}

func (in *CreateBriefingInput) validate() error {
	in.Keyword = strings.TrimSpace(in.Keyword)
	in.Audience = strings.TrimSpace(in.Audience)
	if in.Keyword == "" || in.Audience == "" {
		return fmt.Errorf("%w: 关键词和目标读者均为必填", ErrValidation)
	}
	return nil
}

func (s *Service) CreateBriefing(in CreateBriefingInput) (model.Briefing, error) {
	if err := in.validate(); err != nil {
		return model.Briefing{}, err
	}
	var out model.Briefing
	err := s.store.WithLock(func(db *store.DB) error {
		b := model.Briefing{
			ID:         s.store.NextID("brf"),
			Keyword:    in.Keyword,
			Audience:   in.Audience,
			Generation: 1,
			CreatedAt:  nowUTC(),
		}
		b.Suggestions = buildSuggestions(b.Keyword, b.Audience, activeMaterials(db), b.Generation)
		seq := 0
		for i := range b.Suggestions {
			seq++
			b.Suggestions[i].ID = fmt.Sprintf("%s_s1_%d", b.ID, seq)
		}
		b.Events = append(b.Events, model.BriefingEvent{
			At:     b.CreatedAt,
			Reason: "created",
			Detail: "基于当前可用内部资料生成首版建议（已排除归档来源）",
		})
		b.UpdatedAt = b.CreatedAt
		db.Briefings = append(db.Briefings, b)
		out = b
		return nil
	})
	return out, err
}

func (s *Service) ListBriefings() ([]model.Briefing, error) {
	var out []model.Briefing
	s.store.Read(func(db *store.DB) {
		out = append([]model.Briefing(nil), db.Briefings...)
	})
	return out, nil
}

func (s *Service) GetBriefing(id string) (model.Briefing, error) {
	var out model.Briefing
	err := s.store.WithLock(func(db *store.DB) error {
		b := findBriefing(db, id)
		if b == nil {
			return ErrNotFound
		}
		out = *b
		return nil
	})
	return out, err
}

// RecomputeBriefing 手动触发重算，只使用 active 状态的资料。
func (s *Service) RecomputeBriefing(id string) (model.Briefing, error) {
	var out model.Briefing
	err := s.store.WithLock(func(db *store.DB) error {
		b := findBriefing(db, id)
		if b == nil {
			return ErrNotFound
		}
		s.recomputeLocked(db, b, "manual_recompute")
		out = *b
		return nil
	})
	return out, err
}

// markStaleByMaterial 标记引用了指定资料且版本已变化的建议为过期。
func markStaleByMaterial(b *model.Briefing, materialID, oldVersion, newVersion string) {
	for i := range b.Suggestions {
		sug := &b.Suggestions[i]
		if sug.Stale {
			continue
		}
		for _, ref := range sug.Sources {
			if ref.MaterialID == materialID && ref.Version != newVersion {
				sug.Stale = true
				sug.StaleReason = fmt.Sprintf("来源《%s》版本由 %s 升级为 %s，建议需重算",
					ref.Title, oldVersion, newVersion)
				break
			}
		}
	}
}

// markStaleByStatus 标记引用了被归档或撤回资料的建议为过期。
func markStaleByStatus(b *model.Briefing, materialID, status string) {
	label := "已归档"
	if status == model.MaterialWithdrawn {
		label = "已撤回"
	}
	for i := range b.Suggestions {
		sug := &b.Suggestions[i]
		for _, ref := range sug.Sources {
			if ref.MaterialID == materialID && !sug.Stale {
				sug.Stale = true
				sug.StaleReason = fmt.Sprintf("来源《%s》%s，重算后将被排除", ref.Title, label)
			}
		}
	}
}
