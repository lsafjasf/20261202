package proofread

import (
	"strings"
	"testing"
)

const testArticle = "我们我们重点优化了用户的登录体验。使用者需要在帐号中心确认信息,然后重新登陆。系统会在每天自动备份数据。。该功能于2026年12月2日上线，计划已在2026-12-02确认。完成率百分之三十，目标是30%。"

func TestLocalMockModelDetectsAllCategories(t *testing.T) {
	findings := NewLocalMockModel().Analyze(testArticle)
	if len(findings) == 0 {
		t.Fatal("expected findings")
	}
	seen := map[string]bool{}
	for _, finding := range findings {
		seen[finding.Category] = true
		if finding.RuleID == "" || finding.RuleVersion == "" {
			t.Fatalf("finding missing rule metadata: %+v", finding)
		}
	}
	for _, category := range []string{CategorySpelling, CategoryPunctuation, CategoryRepeat, CategoryConsistency} {
		if !seen[category] {
			t.Errorf("category %s was not detected; findings=%+v", category, findings)
		}
	}
}

func TestMergeKeepsAllRuleVersions(t *testing.T) {
	findings := NewLocalMockModel().Analyze(testArticle)
	issues := MergeFindings(testArticle, findings)
	if len(issues) == 0 {
		t.Fatal("expected merged issues")
	}

	var merged *Issue
	for i := range issues {
		if strings.Contains(issues[i].Sentence, "使用者需要在帐号中心确认信息") {
			merged = &issues[i]
			break
		}
	}
	if merged == nil {
		t.Fatalf("merged sentence not found in %+v", issues)
	}
	if len(merged.Rules) < 4 {
		t.Fatalf("expected spelling, punctuation and consistency rules in same issue, got %+v", merged.Rules)
	}
	if merged.Rules[0].RuleID != "consistency.term" {
		t.Fatalf("expected highest priority rule first, got %s", merged.Rules[0].RuleID)
	}
	if merged.Severity != SeverityCritical {
		t.Fatalf("expected critical severity from spelling rule, got %s", merged.Severity)
	}
	if len(merged.Categories) < 3 {
		t.Fatalf("expected merged categories from all rules, got %+v", merged.Categories)
	}
	if !hasRule(merged.Rules, "spell.common_typo") || !hasRule(merged.Rules, "punct.ascii") || !hasRule(merged.Rules, "consistency.term") {
		t.Fatalf("merged issue lost rule versions: %+v", merged.Rules)
	}
	if len(merged.History) == 0 || merged.History[0].Action != "merged" {
		t.Fatalf("expected merge history, got %+v", merged.History)
	}
}

func TestSentenceSegmentationAndLocations(t *testing.T) {
	rs := []rune(testArticle)
	sentences := SplitSentences(rs)
	if len(sentences) < 4 {
		t.Fatalf("expected multiple sentences, got %+v", sentences)
	}
	line, column := LineColumn(rs, sentences[1].Start)
	if line != 1 || column <= 1 {
		t.Fatalf("unexpected location %d:%d", line, column)
	}
}

func TestInsertionAndDeletionSuggestions(t *testing.T) {
	text := "这是一段没有句末标点的完整句子\n这里有空格 。"
	findings := NewLocalMockModel().Analyze(text)
	var insertion, deletion *Finding
	for i := range findings {
		switch findings[i].RuleID {
		case "punct.missing_terminal":
			insertion = &findings[i]
		case "punct.space":
			deletion = &findings[i]
		}
	}
	if insertion == nil || insertion.Start != insertion.End || insertion.Suggestion != "。" {
		t.Fatalf("unexpected insertion finding: %+v", insertion)
	}
	if deletion == nil || deletion.Suggestion != "" {
		t.Fatalf("space deletion should keep an empty suggestion: %+v", deletion)
	}
	issues := MergeFindings(text, findings)
	for _, issue := range issues {
		if issue.Start == issue.End && !strings.Contains(issue.Sentence, "没有句末标点") {
			t.Fatalf("zero-length finding assigned to wrong sentence: %+v", issue)
		}
	}
}

func TestLatinRepeatedWordSpan(t *testing.T) {
	findings := NewLocalMockModel().Analyze("Please check the the draft.")
	var repeated *Finding
	for i := range findings {
		if findings[i].RuleID == "repeat.adjacent" {
			repeated = &findings[i]
		}
	}
	if repeated == nil {
		t.Fatal("expected repeated Latin word finding")
	}
	if repeated.Original != "the the" || repeated.Suggestion != "the" {
		t.Fatalf("unexpected repeated span: %+v", repeated)
	}
}

func hasRule(rules []Finding, id string) bool {
	for _, rule := range rules {
		if rule.RuleID == id {
			return true
		}
	}
	return false
}
