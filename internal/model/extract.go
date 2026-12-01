package model

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"titlecompare/internal/domain"
)

var (
	quotedRe = regexp.MustCompile(`[《「"'][^》」"']{2,20}[》」"']`)
	numberRe = regexp.MustCompile(`\d+(?:\.\d+)?%?`)
	splitRe  = regexp.MustCompile(`[\s,，。；;、：:！!？?（）()]+`)
)

// Extract 是确定性的本地 mock 事实抽取：不依赖外部模型，结果只与摘要和规则版本有关。
// 规则版本变化时抽取结果会变化，从而产生可对比的事实版本冲突。
func Extract(summary string, ruleVersion int) domain.FactSet {
	facts := domain.FactSet{
		RuleVersion: ruleVersion,
		ExtractedAt: time.Now().UTC(),
	}

	for _, q := range quotedRe.FindAllString(summary, -1) {
		facts.Entities = append(facts.Entities, trimQuotes(q))
	}
	facts.Entities = dedupe(facts.Entities)
	facts.Numbers = dedupe(numberRe.FindAllString(summary, -1))

	segments := splitRe.Split(summary, -1)
	seen := map[string]bool{}
	var keywords []string
	for _, seg := range segments {
		seg = strings.TrimSpace(seg)
		runes := []rune(seg)
		if len(runes) < 2 || len(runes) > 12 || seen[seg] {
			continue
		}
		seen[seg] = true
		keywords = append(keywords, seg)
	}
	sort.Strings(keywords)

	// v1 保留前 5 个关键词；v2 扩大到 6 个并按长度再排序，模拟抽取规则升级。
	limit := 5
	if ruleVersion >= 2 {
		limit = 6
		sort.SliceStable(keywords, func(i, j int) bool {
			return len([]rune(keywords[i])) > len([]rune(keywords[j]))
		})
	}
	if len(keywords) > limit {
		keywords = keywords[:limit]
	}
	facts.Keywords = keywords
	return facts
}

func trimQuotes(s string) string {
	r := []rune(s)
	if len(r) <= 2 {
		return s
	}
	return string(r[1 : len(r)-1])
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
