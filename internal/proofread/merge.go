package proofread

import (
	"fmt"
	"sort"
	"strings"
)

func MergeFindings(text string, findings []Finding) []Issue {
	rs := []rune(text)
	sentences := SplitSentences(rs)

	groups := map[int][]Finding{}
	groupOrder := make([]int, 0)
	for i, finding := range findings {
		index := sentenceIndexAt(finding.Start, sentences)
		if finding.Start == finding.End {
			index = sentenceEndingAt(finding.Start, sentences)
		}
		if index < 0 {
			index = -1000000 - i
		}
		if _, exists := groups[index]; !exists {
			groupOrder = append(groupOrder, index)
		}
		groups[index] = append(groups[index], finding)
	}
	sort.Ints(groupOrder)

	seenSentences := map[string]int{}
	issues := make([]Issue, 0, len(groupOrder))
	for _, index := range groupOrder {
		items := groups[index]
		sortFindings(items)
		primary := items[0]
		severity := primary.Severity
		for _, item := range items[1:] {
			if SeverityRank[item.Severity] > SeverityRank[severity] {
				severity = item.Severity
			}
		}

		sentence := ""
		sentenceStart, sentenceEnd := primary.Start, primary.End
		if index >= 0 && index < len(sentences) {
			sentence = sentences[index].Text
			sentenceStart = sentences[index].Start
			sentenceEnd = sentences[index].End
		}
		normalized := strings.Join(strings.Fields(sentence), "")
		occurrence := seenSentences[normalized]
		seenSentences[normalized]++
		id := IssueID(sentence, occurrence)
		line, column := LineColumn(rs, primary.Start)
		now := Now()
		mergedEvent := HistoryEvent{
			ID:     eventID(id, "merged", 1),
			At:     now,
			Actor:  "系统",
			Action: "merged",
			RuleID: primary.RuleID,
			Summary: fmt.Sprintf(
				"%d 条规则命中同一句，已按优先级合并；主规则「%s」P%d，全部规则版本均已保留。",
				len(items), primary.RuleName, primary.Priority,
			),
		}
		issues = append(issues, Issue{
			ID:            id,
			SentenceIndex: index,
			Sentence:      sentence,
			SentenceStart: sentenceStart,
			SentenceEnd:   sentenceEnd,
			Start:         primary.Start,
			End:           primary.End,
			Line:          line,
			Column:        column,
			Category:      primary.Category,
			Categories:    uniqueRuleCategories(items),
			Severity:      severity,
			Priority:      primary.Priority,
			Title:         primary.RuleName,
			Message:       primary.Message,
			Original:      primary.Original,
			Suggestion:    primary.Suggestion,
			Status:        StatusOpen,
			Rules:         items,
			History:       []HistoryEvent{mergedEvent},
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	}

	SortIssues(issues)
	return issues
}

func uniqueRuleCategories(rules []Finding) []string {
	seen := map[string]bool{}
	categories := make([]string, 0, len(rules))
	for _, rule := range rules {
		if seen[rule.Category] {
			continue
		}
		seen[rule.Category] = true
		categories = append(categories, rule.Category)
	}
	return categories
}

func sortFindings(findings []Finding) {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Priority != findings[j].Priority {
			return findings[i].Priority > findings[j].Priority
		}
		if SeverityRank[findings[i].Severity] != SeverityRank[findings[j].Severity] {
			return SeverityRank[findings[i].Severity] > SeverityRank[findings[j].Severity]
		}
		if findings[i].Start != findings[j].Start {
			return findings[i].Start < findings[j].Start
		}
		return findings[i].RuleID < findings[j].RuleID
	})
}

func sentenceIndexAt(pos int, sentences []Sentence) int {
	for i := range sentences {
		if pos >= sentences[i].Start && pos < sentences[i].End {
			return i
		}
	}
	for i := range sentences {
		if pos == sentences[i].End {
			return i
		}
	}
	return -1
}

func sentenceEndingAt(pos int, sentences []Sentence) int {
	for i := len(sentences) - 1; i >= 0; i-- {
		if pos == sentences[i].End {
			return i
		}
	}
	return sentenceIndexAt(pos, sentences)
}

func LineColumn(rs []rune, pos int) (int, int) {
	if pos < 0 {
		pos = 0
	}
	if pos > len(rs) {
		pos = len(rs)
	}
	line, col := 1, 1
	for i := 0; i < pos; i++ {
		if rs[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

func eventID(issueID, action string, seq int) string {
	return fmt.Sprintf("evt_%s_%s_%d", strings.TrimPrefix(issueID, "iss_"), action, seq)
}

func RuleSignature(rules []Finding) string {
	sorted := append([]Finding(nil), rules...)
	sortFindings(sorted)
	parts := make([]string, 0, len(sorted))
	for _, rule := range sorted {
		parts = append(parts, fmt.Sprintf("%s@%s:%s>%s", rule.RuleID, rule.RuleVersion, rule.Original, rule.Suggestion))
	}
	return strings.Join(parts, "|")
}
