package service

import (
	"errors"
	"time"

	"briefgen/internal/mockmodel"
	"briefgen/internal/model"
	"briefgen/internal/store"
)

var (
	ErrNotFound   = store.ErrNotFound
	ErrConflict   = errors.New("conflicting operation")
	ErrValidation = errors.New("validation failed")
)

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

func nowUTC() time.Time {
	return time.Now().UTC()
}

func activeMaterials(db *store.DB) []model.Material {
	out := make([]model.Material, 0, len(db.Materials))
	for _, mat := range db.Materials {
		if mat.Status == model.MaterialActive {
			out = append(out, mat)
		}
	}
	return out
}

func suggestionKey(sug model.Suggestion) string {
	return sug.Kind + "|" + sug.Content
}

func buildSuggestions(keyword, audience string, materials []model.Material, generation int) []model.Suggestion {
	res := mockmodel.Generate(mockmodel.Request{
		Keyword:   keyword,
		Audience:  audience,
		Materials: materials,
	})

	refs := make([]model.SourceRef, 0, len(res.Matched))
	for _, mat := range res.Matched {
		refs = append(refs, mockmodel.SourceRef(mat))
	}

	out := make([]model.Suggestion, 0, len(res.Titles)+len(res.Questions)+len(res.Matched))
	seq := 0
	for _, title := range res.Titles {
		seq++
		out = append(out, model.Suggestion{
			ID:         "",
			Kind:       model.SuggestionTitle,
			Content:    title,
			Sources:    cloneRefs(refs),
			Generation: generation,
		})
	}
	for _, question := range res.Questions {
		seq++
		out = append(out, model.Suggestion{
			Kind:       model.SuggestionQuestion,
			Content:    question,
			Sources:    cloneRefs(refs),
			Generation: generation,
		})
	}
	for _, mat := range res.Matched {
		ref := mockmodel.SourceRef(mat)
		out = append(out, model.Suggestion{
			Kind:       model.SuggestionMaterial,
			Content:    mat.Title,
			Relevance:  scoreFor(mat, keyword),
			Sources:    []model.SourceRef{ref},
			Generation: generation,
		})
	}
	return out
}

func scoreFor(mat model.Material, keyword string) int {
	return mockmodel.Score(mat, keyword)
}

func cloneRefs(refs []model.SourceRef) []model.SourceRef {
	out := make([]model.SourceRef, len(refs))
	for i, ref := range refs {
		ref.Tags = append([]string(nil), ref.Tags...)
		out[i] = ref
	}
	return out
}

func (s *Service) recomputeLocked(db *store.DB, b *model.Briefing, reason string) {
	snapshot := make([]model.Suggestion, len(b.Suggestions))
	for i, sug := range b.Suggestions {
		sug.Sources = cloneRefs(sug.Sources)
		snapshot[i] = sug
	}
	b.History = append(b.History, model.Generation{
		Number:      b.Generation,
		CreatedAt:   nowUTC(),
		Reason:      reason,
		Suggestions: snapshot,
	})

	b.Generation++
	fresh := buildSuggestions(b.Keyword, b.Audience, activeMaterials(db), b.Generation)
	oldByKey := make(map[string]model.Suggestion, len(b.Suggestions))
	for _, old := range b.Suggestions {
		oldByKey[suggestionKey(old)] = old
	}
	for i := range fresh {
		if old, ok := oldByKey[suggestionKey(fresh[i])]; ok {
			fresh[i].ID = old.ID
		}
	}
	seq := 0
	for i := range fresh {
		if fresh[i].ID == "" {
			seq++
			fresh[i].ID = b.ID + "_s" + itoa(b.Generation) + "_" + itoa(seq)
		}
	}
	b.Suggestions = fresh
	b.UpdatedAt = nowUTC()
	b.Events = append(b.Events, model.BriefingEvent{
		At:     b.UpdatedAt,
		Reason: reason,
		Detail: "建议已按当前可用内部资料重算（已排除归档与撤回来源）",
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
