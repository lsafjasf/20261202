package service

import (
	"fmt"
	"sort"
	"sync"

	"newsletter/internal/llm"
	"newsletter/internal/model"
	"newsletter/internal/store"
)

// Service 在内存状态上执行业务规则，并在每次变更后落盘。
type Service struct {
	mu       sync.RWMutex
	store    *store.Store
	model    *llm.Mock
	articles map[string]model.Article
	briefing *model.Briefing
	seq      int
}

func New(st *store.Store, mock *llm.Mock) (*Service, error) {
	s := &Service{store: st, model: mock, articles: map[string]model.Article{}}
	file, err := st.Load()
	if err != nil {
		if err != store.ErrNotFound {
			return nil, err
		}
		file = &model.StoreFile{Articles: store.SeedArticles()}
		if err := st.Save(file); err != nil {
			return nil, err
		}
	}
	for _, a := range file.Articles {
		s.articles[a.ID] = a
	}
	s.briefing = file.Briefing
	s.seq = timeSeed()
	return s, nil
}

// timeSeed 让每次启动后的新 ID 都不与历史 ID 冲突。
func timeSeed() int { return int(now().UnixNano() % 1_000_000_000) }

func (s *Service) newID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s%d", prefix, s.seq)
}

func (s *Service) snapshot() *model.StoreFile {
	return &model.StoreFile{Articles: s.articleList(), Briefing: s.briefing}
}

func (s *Service) persist() error {
	return s.store.Save(s.snapshot())
}

func (s *Service) articleList() []model.Article {
	out := make([]model.Article, 0, len(s.articles))
	for _, a := range s.articles {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) requireBriefing() (*model.Briefing, error) {
	if s.briefing == nil {
		return nil, ErrNoBriefing
	}
	return s.briefing, nil
}

func findSection(b *model.Briefing, id string) *model.Section {
	for i := range b.Sections {
		if b.Sections[i].ID == id {
			return &b.Sections[i]
		}
	}
	return nil
}

func findRef(b *model.Briefing, id string) *model.Ref {
	for i := range b.Refs {
		if b.Refs[i].ID == id {
			return &b.Refs[i]
		}
	}
	return nil
}
