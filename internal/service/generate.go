package service

import (
	"sort"

	"newsletter/internal/model"
)

// Generate 按所选文章的主题生成栏目顺序、导语、每篇标题与摘要。
// 重新生成会产出全新的简报，历史人工锁定不再保留。
func (s *Service) Generate(articleIDs []string) (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(articleIDs) == 0 {
		return nil, ErrNoArticles
	}

	type bucket struct {
		topic    string
		articles []model.Article
	}
	byTopic := map[string]*bucket{}
	for _, id := range articleIDs {
		article, ok := s.articles[id]
		if !ok {
			return nil, ErrUnknownArticle
		}
		b, ok := byTopic[article.Topic]
		if !ok {
			b = &bucket{topic: article.Topic}
			byTopic[article.Topic] = b
		}
		b.articles = append(b.articles, article)
	}

	buckets := make([]*bucket, 0, len(byTopic))
	for _, b := range byTopic {
		buckets = append(buckets, b)
	}
	sort.Slice(buckets, func(i, j int) bool {
		if len(buckets[i].articles) != len(buckets[j].articles) {
			return len(buckets[i].articles) > len(buckets[j].articles)
		}
		return buckets[i].topic < buckets[j].topic
	})

	date := now().Format("2006-01-02")
	b := &model.Briefing{
		ID:                 s.newID("b"),
		Date:               date,
		SelectedArticleIDs: append([]string(nil), articleIDs...),
	}
	for _, bucket := range buckets {
		section := model.Section{
			ID:       s.newID("s"),
			Topic:    bucket.topic,
			Name:     s.model.SectionName(bucket.topic),
			Position: len(b.Sections) + 1,
		}
		b.Sections = append(b.Sections, section)
		for _, article := range bucket.articles {
			b.Refs = append(b.Refs, model.Ref{
				ID:        s.newID("r"),
				ArticleID: article.ID,
				SectionID: section.ID,
			})
		}
	}

	s.briefing = b
	s.refreshGenerated()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

// refreshGenerated 按当前引用关系重写所有“未锁定”的生成内容。
// 锁定的标题/摘要/总标题/导语原样保留，这是人工内容不被覆盖的唯一入口。
func (s *Service) refreshGenerated() {
	b := s.briefing
	sectionPos := map[string]int{}
	for _, sec := range b.Sections {
		sectionPos[sec.ID] = sec.Position
	}

	counts := map[string]int{}
	for _, ref := range b.Refs {
		counts[ref.SectionID]++
	}
	counters := map[string]int{}
	for i := range b.Refs {
		ref := &b.Refs[i]
		ref.Position = counters[ref.SectionID] + 1
		counters[ref.SectionID] = ref.Position
		article := s.articles[ref.ArticleID]
		sp := sectionPos[ref.SectionID]
		if !ref.TitleLocked {
			ref.GeneratedTitle = s.model.RefTitle(article, sp, ref.Position)
		}
		if !ref.SummaryLocked {
			ref.GeneratedSummary = s.model.RefSummary(article, sp, ref.Position)
		}
	}

	names := make([]string, 0, len(b.Sections))
	topics := make([]string, 0, len(b.Sections))
	for _, sec := range b.Sections {
		names = append(names, sec.Name)
		topics = append(topics, sec.Topic)
	}
	if !b.TitleLocked {
		b.Title = s.model.BriefingTitle(b.Date, topics)
	}
	if !b.IntroLocked {
		b.Intro = s.model.BriefingIntro(b.Date, names, len(b.Refs))
	}
}

// Regenerate 手动触发一次重生成，同样只覆盖未锁定内容。
func (s *Service) Regenerate() (*model.Briefing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.requireBriefing()
	if err != nil {
		return nil, err
	}
	s.refreshGenerated()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return cloneBriefing(b), nil
}

func cloneBriefing(b *model.Briefing) *model.Briefing {
	cp := *b
	cp.Sections = append([]model.Section(nil), b.Sections...)
	cp.Refs = append([]model.Ref(nil), b.Refs...)
	cp.SelectedArticleIDs = append([]string(nil), b.SelectedArticleIDs...)
	return &cp
}
