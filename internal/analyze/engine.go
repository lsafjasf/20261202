package analyze

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gapanalysis/internal/model"
)

// Trigger labels used by the API and UI.
const (
	TriggerArticleImport = "article.import"
	TriggerTopicImport   = "topic.import"
	TriggerArticleScope  = "article.scope"
	TriggerTopicNA       = "topic.na"
	TriggerTopicActivate = "topic.activate"
	TriggerSettings      = "settings"
	TriggerMerge         = "topic.merge"
	TriggerMergeUndo     = "topic.merge.undo"
	TriggerSplit         = "topic.split"
	TriggerSplitUndo     = "topic.split.undo"
	TriggerManual        = "manual"
	TriggerDemoLoad      = "demo.load"
)

// NormalizeTitle collapses whitespace and lower-cases for dedup comparison.
func NormalizeTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}

// NormalizeName normalizes a topic name for duplicate detection.
func NormalizeName(s string) string {
	return NormalizeTitle(s)
}

// MatchKeywords returns the keywords that occur in the title (case-insensitive
// substring match). The topic name is always included as a fallback keyword.
func MatchKeywords(title string, keywords []string, topicName string) []string {
	hay := strings.ToLower(title)
	seen := map[string]bool{}
	hits := []string{}
	candidates := make([]string, 0, len(keywords)+1)
	candidates = append(candidates, topicName)
	candidates = append(candidates, keywords...)
	for _, kw := range candidates {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		key := strings.ToLower(kw)
		if seen[key] {
			continue
		}
		seen[key] = true
		if strings.Contains(hay, key) {
			hits = append(hits, kw)
		}
	}
	return hits
}

// EffectiveKeywords returns the de-duplicated keyword list used for matching,
// guaranteeing the topic name is present.
func EffectiveKeywords(t model.Topic) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(k string) {
		k = strings.TrimSpace(k)
		if k == "" {
			return
		}
		key := strings.ToLower(k)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, k)
	}
	add(t.Name)
	for _, k := range t.Keywords {
		add(k)
	}
	return out
}

// Classify applies the threshold rule.
func Classify(count, threshold int) string {
	if threshold <= 0 {
		threshold = 3
	}
	switch {
	case count <= 0:
		return model.ClassMissing
	case count >= threshold:
		return model.ClassSufficient
	default:
		return model.ClassSparse
	}
}

// BuildReport recomputes the full gap report from the current state and asks
// the mock model for advice. The returned report is an immutable snapshot that
// the store persists as its own JSON file.
func BuildReport(st *model.State, trigger, detail string, adv Advisor) *model.Report {
	threshold := st.Settings.SufficientThreshold
	if threshold <= 0 {
		threshold = 3
	}
	now := time.Now()
	rep := &model.Report{
		CreatedAt:     now,
		Trigger:       trigger,
		TriggerDetail: detail,
		Revision:      st.Revision,
		Settings:      st.Settings,
		Topics:        []model.TopicReport{},
		ModelCalls:    []model.ModelCallRecord{},
	}

	articleByID := map[string]model.Article{}
	for _, a := range st.Articles {
		articleByID[a.ID] = a
	}

	includedArticles, excludedArticles := 0, 0
	for _, a := range st.Articles {
		if a.Excluded {
			excludedArticles++
		} else {
			includedArticles++
		}
	}
	rep.Summary.TotalArticles = len(st.Articles)
	rep.Summary.IncludedArticles = includedArticles
	rep.Summary.ExcludedArticles = excludedArticles

	sparseNames, missingNames := []string{}, []string{}

	for _, t := range st.Topics {
		if t.Status == model.StatusMerged || t.Status == model.StatusSplit || t.Status == model.StatusReverted {
			continue
		}
		tr := model.TopicReport{
			TopicID:         t.ID,
			Name:            t.Name,
			Department:      t.Department,
			Kind:            t.Kind,
			LifecycleStatus: t.Status,
			Keywords:        EffectiveKeywords(t),
			Threshold:       threshold,
			Matches:         []model.MatchEvidence{},
			ExcludedMatches: []model.MatchEvidence{},
			Sources:         t.Sources,
			ParentID:        t.ParentID,
		}

		if t.Status == model.StatusNA {
			tr.Classification = model.ClassNA
			tr.NAReason = t.NAReason
			rep.Summary.NotApplicable++
			tr.Advice = pointer(adv.Advise(AdviceRequest{
				Kind: "topic", TopicName: t.Name, Department: t.Department,
				Classification: model.ClassNA, Keywords: tr.Keywords,
			}))
			rep.Topics = append(rep.Topics, tr)
			continue
		}

		rep.Summary.TotalActive++
		for _, a := range st.Articles {
			hits := MatchKeywords(a.Title, t.Keywords, t.Name)
			if len(hits) == 0 {
				continue
			}
			ev := model.MatchEvidence{
				ArticleID:     a.ID,
				Title:         a.Title,
				Source:        a.Source,
				BatchID:       a.BatchID,
				HitKeywords:   hits,
				Basis:         fmt.Sprintf("标题命中关键词 %s，纳入该主题覆盖证据", quoteJoin(hits)),
				Excluded:      a.Excluded,
				ExcludeReason: a.ExcludeReason,
			}
			if a.Excluded {
				tr.ExcludedMatches = append(tr.ExcludedMatches, ev)
				continue
			}
			tr.Matches = append(tr.Matches, ev)
		}

		tr.Count = len(tr.Matches)
		tr.CandidateCount = tr.Count + len(tr.ExcludedMatches)
		tr.Classification = Classify(tr.Count, threshold)
		switch tr.Classification {
		case model.ClassSufficient:
			rep.Summary.Sufficient++
		case model.ClassSparse:
			rep.Summary.Sparse++
			sparseNames = append(sparseNames, t.Name)
		case model.ClassMissing:
			rep.Summary.Missing++
			missingNames = append(missingNames, t.Name)
		}

		sample := make([]string, 0, 4)
		for i, m := range tr.Matches {
			if i >= 4 {
				break
			}
			sample = append(sample, m.Title)
		}
		tr.Advice = pointer(adv.Advise(AdviceRequest{
			Kind: "topic", TopicName: t.Name, Department: t.Department,
			Classification: tr.Classification, Count: tr.Count, Threshold: threshold,
			Keywords: tr.Keywords, SampleTitles: sample, ExcludedCount: len(tr.ExcludedMatches),
		}))
		rep.Topics = append(rep.Topics, tr)
	}

	sortTopicReports(rep.Topics)

	rep.OverallAdvice = pointer(adv.Advise(AdviceRequest{
		Kind:         "overall",
		Sufficient:   rep.Summary.Sufficient,
		SparseTopics: sparseNames,
		GapTopics:    missingNames,
	}))
	rep.ModelCalls = adv.DrainCalls()
	return rep
}

// AssignArticlesToChildren produces the traceable split assignment decisions.
// Only included (in-scope) articles are assigned; excluded articles are left to
// the exclusion evidence trail.
func AssignArticlesToChildren(articles []model.Article, children []model.Topic) []model.Assignment {
	assignments := []model.Assignment{}
	childKW := make([][]string, len(children))
	for i, c := range children {
		childKW[i] = EffectiveKeywords(c)
	}
	for _, a := range articles {
		if a.Excluded {
			continue
		}
		type hit struct {
			idx   int
			kws   []string
			score int
		}
		hits := []hit{}
		for i, kws := range childKW {
			matched := MatchKeywords(a.Title, kws, children[i].Name)
			if len(matched) > 0 {
				hits = append(hits, hit{idx: i, kws: matched, score: len(matched)})
			}
		}
		switch {
		case len(hits) == 0:
			assignments = append(assignments, model.Assignment{
				ArticleID: a.ID, Title: a.Title, Decision: "unassigned",
				Reason: "未命中任何子主题关键词，暂不自动归属，保留为待人工分配",
			})
		case len(hits) == 1:
			h := hits[0]
			c := children[h.idx]
			assignments = append(assignments, model.Assignment{
				ArticleID: a.ID, Title: a.Title, Decision: "assigned",
				ChildTopicID: c.ID, ChildName: c.Name, HitKeywords: h.kws,
				Reason: fmt.Sprintf("仅命中子主题「%s」关键词 %s，自动纳入该子主题", c.Name, quoteJoin(h.kws)),
			})
		default:
			sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
			best := hits[0]
			tied := []int{}
			for _, h := range hits {
				if h.score == best.score {
					tied = append(tied, h.idx)
				}
			}
			if len(tied) > 1 {
				names := []string{}
				for _, idx := range tied {
					names = append(names, children[idx].Name)
				}
				assignments = append(assignments, model.Assignment{
					ArticleID: a.ID, Title: a.Title, Decision: "ambiguous",
					HitKeywords: best.kws,
					Reason:      fmt.Sprintf("同时命中多个子主题（%s）且命中数相同，标记为歧义需人工裁决", strings.Join(names, "、")),
				})
			} else {
				c := children[best.idx]
				assignments = append(assignments, model.Assignment{
					ArticleID: a.ID, Title: a.Title, Decision: "assigned",
					ChildTopicID: c.ID, ChildName: c.Name, HitKeywords: best.kws,
					Reason: fmt.Sprintf("命中多个子主题，按命中关键词数最多归入「%s」（%s）", c.Name, quoteJoin(best.kws)),
				})
			}
		}
	}
	return assignments
}

func sortTopicReports(topics []model.TopicReport) {
	weight := map[string]int{
		model.ClassMissing:    0,
		model.ClassSparse:     1,
		model.ClassSufficient: 2,
		model.ClassNA:         3,
	}
	sort.SliceStable(topics, func(i, j int) bool {
		if weight[topics[i].Classification] != weight[topics[j].Classification] {
			return weight[topics[i].Classification] < weight[topics[j].Classification]
		}
		if topics[i].Department != topics[j].Department {
			return topics[i].Department < topics[j].Department
		}
		return topics[i].Name < topics[j].Name
	})
}

func quoteJoin(in []string) string {
	quoted := make([]string, 0, len(in))
	for _, s := range in {
		quoted = append(quoted, "「"+s+"」")
	}
	return strings.Join(quoted, "、")
}

func pointer[T any](v T) *T { return &v }
