package main

import (
	"regexp"
	"strings"
)

// Mock model: heuristic extraction of unanswered questions from meeting notes.
// A real LLM can be swapped in behind this function later.

var (
	ownerAtPattern   = regexp.MustCompile(`@([\p{Han}A-Za-z0-9_]{2,16})`)
	ownerTagPattern  = regexp.MustCompile(`负责人\s*[:：]\s*([\p{Han}A-Za-z0-9_]{2,16})`)
	ownerByPattern   = regexp.MustCompile(`由\s*([\p{Han}A-Za-z0-9_]{2,16})\s*负责`)
	answeredPattern  = regexp.MustCompile(`(答\s*[:：]|已解决|已确认|结论\s*[:：])`)
	questionKeywords = []string{"谁", "什么", "怎么", "如何", "是否", "能否", "能不能", "何时", "为什么", "为何", "哪", "几"}
)

// ExtractQuestions finds unanswered questions, owners and evidence excerpts.
func ExtractQuestions(content string) []ExtractedQuestion {
	var out []ExtractedQuestion
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimLeft(raw, "-*•0123456789.、)） "))
		if line == "" || answeredPattern.MatchString(line) {
			continue
		}
		if !looksLikeQuestion(line) {
			continue
		}
		out = append(out, ExtractedQuestion{
			Text:    cleanQuestionText(line),
			Owner:   extractOwner(line),
			Excerpt: line,
		})
	}
	return out
}

func looksLikeQuestion(line string) bool {
	if strings.HasSuffix(line, "?") || strings.HasSuffix(line, "？") {
		return true
	}
	for _, kw := range questionKeywords {
		if strings.Contains(line, kw) {
			return true
		}
	}
	return false
}

func cleanQuestionText(line string) string {
	// Strip owner annotations from the canonical question text.
	t := ownerTagPattern.ReplaceAllString(line, "")
	t = ownerByPattern.ReplaceAllString(t, "")
	t = ownerAtPattern.ReplaceAllString(t, "")
	t = strings.TrimSpace(t)
	t = strings.Trim(t, "，,；; ")
	return t
}

func extractOwner(line string) string {
	if m := ownerTagPattern.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	if m := ownerByPattern.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	if m := ownerAtPattern.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}
