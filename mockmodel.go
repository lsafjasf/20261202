package main

import (
	"fmt"
	"strings"
)

// mockModel 是本地 mock 模型，通过关键词命中对一对多译法做上下文消歧。
type mockModel struct{}

// Disambiguate 根据段落上下文从术语的多个译法中选出最合适的一个。
// 返回选中的译法和可读的判定依据。
func (mockModel) Disambiguate(segment string, term Term) (Target, string) {
	if len(term.Targets) == 0 {
		return Target{}, "术语无可用译法"
	}
	if len(term.Targets) == 1 {
		return term.Targets[0], "唯一译法，无需消歧"
	}
	seg := strings.ToLower(segment)
	best := term.Targets[0]
	bestScore := -1
	var hits []string
	for _, t := range term.Targets {
		score := 0
		var matched []string
		for _, kw := range t.Context {
			kw = strings.TrimSpace(kw)
			if kw != "" && strings.Contains(seg, strings.ToLower(kw)) {
				score++
				matched = append(matched, kw)
			}
		}
		if score > bestScore {
			best, bestScore, hits = t, score, matched
		}
	}
	if bestScore == 0 {
		return best, fmt.Sprintf("上下文未命中任何关键词，回退到默认译法「%s」", best.Text)
	}
	return best, fmt.Sprintf("上下文命中关键词 [%s]，选择译法「%s」",
		strings.Join(hits, ", "), best.Text)
}
