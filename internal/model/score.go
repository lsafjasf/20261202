package model

import (
	"hash/fnv"
	"math"
	"strings"
	"time"

	"titlecompare/internal/domain"
)

// Score 依据标题文本、事实约束快照和评分规则版本生成确定性评分。
// 规则版本变化会改变理想长度与权重，使新旧评分快照出现可对比的冲突。
func Score(text string, facts domain.FactSet, ruleVersion int) domain.ScoreSnapshot {
	length := len([]rune(strings.TrimSpace(text)))
	attraction := round1(55 + hashUnit(text, "attract", ruleVersion)*40)
	completeness := round1(completenessScore(text, facts))

	idealMin, idealMax := 15, 30
	if ruleVersion >= 2 {
		idealMin, idealMax = 12, 24
	}
	lengthFit := round1(lengthScore(length, idealMin, idealMax))

	total := round1(attraction*0.4 + completeness*0.4 + lengthFit*0.2)
	return domain.ScoreSnapshot{
		RuleVersion:  ruleVersion,
		FactVersion:  facts.Version,
		Attraction:   attraction,
		Completeness: completeness,
		LengthFit:    lengthFit,
		Total:        total,
		Length:       length,
		ScoredAt:     time.Now().UTC(),
	}
}

func completenessScore(text string, facts domain.FactSet) float64 {
	required := append(append([]string{}, facts.Entities...), facts.Numbers...)
	if len(required) == 0 {
		return 60 + hashUnit(text, "complete", facts.RuleVersion)*25
	}
	hit := 0
	for _, item := range required {
		if strings.Contains(text, item) {
			hit++
		}
	}
	base := float64(hit) / float64(len(required)) * 85
	if len(facts.Keywords) > 0 {
		keywordHit := 0
		for _, kw := range facts.Keywords {
			if strings.Contains(text, kw) {
				keywordHit++
			}
		}
		base += float64(keywordHit) / float64(len(facts.Keywords)) * 10
	}
	return math.Min(100, base)
}

func lengthScore(length, idealMin, idealMax int) float64 {
	switch {
	case length >= idealMin && length <= idealMax:
		return 100
	case length < idealMin:
		return math.Max(0, 100-float64(idealMin-length)*8)
	default:
		return math.Max(0, 100-float64(length-idealMax)*4)
	}
}

func hashUnit(text, salt string, ruleVersion int) float64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	_, _ = h.Write([]byte(salt))
	_, _ = h.Write([]byte{byte(ruleVersion), byte(ruleVersion >> 8)})
	return float64(h.Sum32()%1000) / 1000
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// MissingRetainedFacts 校验改写是否丢失原标题已经承载的硬事实（实体与数字）。
// 只约束 originalText 中出现过的事实，避免要求改写补入原标题本就没有的事实。
func MissingRetainedFacts(originalText, newText string, facts domain.FactSet) []string {
	var missing []string
	for _, item := range append(append([]string{}, facts.Entities...), facts.Numbers...) {
		if strings.Contains(originalText, item) && !strings.Contains(newText, item) {
			missing = append(missing, item)
		}
	}
	return missing
}
