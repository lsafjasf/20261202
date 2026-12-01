package analyze_test

import (
	"testing"

	"gapanalysis/internal/analyze"
	"gapanalysis/internal/model"
	"gapanalysis/internal/seed"
)

func TestClassifyThresholds(t *testing.T) {
	cases := []struct {
		count, threshold int
		want             string
	}{
		{0, 3, model.ClassMissing},
		{1, 3, model.ClassSparse},
		{2, 3, model.ClassSparse},
		{3, 3, model.ClassSufficient},
		{9, 2, model.ClassSufficient},
		{0, 0, model.ClassMissing},
	}
	for _, c := range cases {
		if got := analyze.Classify(c.count, c.threshold); got != c.want {
			t.Errorf("Classify(%d,%d)=%s want %s", c.count, c.threshold, got, c.want)
		}
	}
}

func TestMatchKeywordsCaseInsensitive(t *testing.T) {
	hits := analyze.MatchKeywords("大模型 LLM 落地实践", []string{"llm", "大模型", "AI"}, "AI 能力")
	found := map[string]bool{}
	for _, h := range hits {
		found[h] = true
	}
	if !found["llm"] || !found["大模型"] {
		t.Fatalf("expected llm/大模型 hits, got %v", hits)
	}
}

func TestBuildReportOnSeed(t *testing.T) {
	st := seed.Build()
	adv := analyze.NewMockAdvisor()
	rep := analyze.BuildReport(st, analyze.TriggerDemoLoad, "test", adv)

	if rep.Summary.TotalActive != 13 {
		t.Errorf("TotalActive=%d want 13", rep.Summary.TotalActive)
	}
	if rep.Summary.Missing != 2 || rep.Summary.Sparse != 5 || rep.Summary.Sufficient != 6 {
		t.Errorf("summary counts wrong: %+v", rep.Summary)
	}
	if rep.Summary.ExcludedArticles != 1 {
		t.Errorf("ExcludedArticles=%d want 1", rep.Summary.ExcludedArticles)
	}

	byID := map[string]model.TopicReport{}
	for _, tr := range rep.Topics {
		byID[tr.TopicID] = tr
	}
	cs := byID["t-cs"]
	if cs.Classification != model.ClassMissing || cs.Count != 0 {
		t.Errorf("t-cs should be missing/0, got %s/%d", cs.Classification, cs.Count)
	}
	growth := byID["t-growth"]
	if growth.Classification != model.ClassSufficient || growth.Count != 5 {
		t.Errorf("t-growth should be sufficient/5, got %s/%d", growth.Classification, growth.Count)
	}
	if len(growth.ExcludedMatches) != 1 || growth.ExcludedMatches[0].ArticleID != "art-0030" {
		t.Errorf("expected art-0030 as excluded candidate, got %+v", growth.ExcludedMatches)
	}
	if growth.Advice == nil || growth.Advice.Model != analyze.MockModelName || growth.Advice.Suggestion == "" {
		t.Fatal("topic advice missing from mock model")
	}
	if rep.OverallAdvice == nil || len(rep.OverallAdvice.Actions) != 3 {
		t.Fatal("overall advice with 3 actions expected")
	}
	if len(rep.ModelCalls) != 14 {
		t.Errorf("ModelCalls=%d want 14 (13 topics + overall)", len(rep.ModelCalls))
	}
}

func TestAssignArticlesToChildrenBrandSplit(t *testing.T) {
	st := seed.Build()
	children := []model.Topic{
		{ID: "c1", Name: "品牌升级与传播", Department: "市场部", Keywords: []string{"品牌", "升级", "传播"}, Status: model.StatusActive},
		{ID: "c2", Name: "公关与口碑事件", Department: "市场部", Keywords: []string{"公关", "口碑", "爆款"}, Status: model.StatusActive},
	}
	assignments := analyze.AssignArticlesToChildren(st.Articles, children)
	byArticle := map[string]model.Assignment{}
	for _, a := range assignments {
		byArticle[a.ArticleID] = a
	}
	a19 := byArticle["art-0019"]
	if a19.Decision != "assigned" || a19.ChildTopicID != "c1" {
		t.Errorf("art-0019 assignment wrong: %+v", a19)
	}
	a20 := byArticle["art-0020"]
	if a20.Decision != "assigned" || a20.ChildTopicID != "c2" {
		t.Errorf("art-0020 assignment wrong: %+v", a20)
	}
	if a19.Reason == "" || a20.Reason == "" {
		t.Error("assignment reasons must be recorded")
	}
}
