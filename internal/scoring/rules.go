// Package scoring holds the versioned scoring rules used by the local mock
// model. When the rule version changes, conclusions produced under older
// versions are stamped with their rule version and must be presented as
// "not directly comparable" against the current rule.
package scoring

// Rule is one immutable scoring-rule version.
type Rule struct {
	Version            string  `json:"version"`
	Name               string  `json:"name"`
	EffectiveFrom      string  `json:"effectiveFrom"` // YYYY-MM-DD
	ToleranceMin       int     `json:"toleranceMin"`
	DeviationWeight    float64 `json:"deviationWeight"`
	InterruptionWeight float64 `json:"interruptionWeight"`
	InterruptionCap    int     `json:"interruptionCap"`
	Formula            string  `json:"formula"`
	Description        string  `json:"description"`
}

// rules is the local mock rule history. v2 became effective at the start of
// ISO week 2026-W48; seeded weeks before that were scored with v1.
var rules = []Rule{
	{
		Version:            "v1",
		Name:               "严格偏差版",
		EffectiveFrom:      "2026-10-01",
		ToleranceMin:       0,
		DeviationWeight:    2.0,
		InterruptionWeight: 8.0,
		InterruptionCap:    100,
		Formula:            "score = clamp(100 - |实际-计划| × 2 - 中断次数 × 8, 0, 100)",
		Description:        "对时长偏差和中断都扣重分，没有容忍区间，分数整体偏低且对单次波动敏感。",
	},
	{
		Version:            "v2",
		Name:               "容忍缓冲版",
		EffectiveFrom:      "2026-11-23",
		ToleranceMin:       5,
		DeviationWeight:    1.0,
		InterruptionWeight: 5.0,
		InterruptionCap:    35,
		Formula:            "score = clamp(100 - max(0, |偏差|-5) × 1 - min(中断次数 × 5, 35), 0, 100)",
		Description:        "保留 5 分钟偏差容忍，中断扣分设上限，更贴近真实专注节奏。",
	},
}

// All returns every rule version (oldest first).
func All() []Rule {
	out := make([]Rule, len(rules))
	copy(out, rules)
	return out
}

// Current returns the active scoring rule.
func Current() Rule {
	return rules[len(rules)-1]
}

// ByVersion returns the rule for a version string.
func ByVersion(version string) (Rule, bool) {
	for _, r := range rules {
		if r.Version == version {
			return r, true
		}
	}
	return Rule{}, false
}

// Score computes the 0..100 score for aggregated focus metrics.
func Score(rule Rule, plannedMin, actualMin, interruptionCount int) int {
	if plannedMin <= 0 {
		plannedMin = 1
	}
	deviation := actualMin - plannedMin
	if deviation < 0 {
		deviation = -deviation
	}
	excess := deviation - rule.ToleranceMin
	if excess < 0 {
		excess = 0
	}
	interruptPenalty := float64(interruptionCount) * rule.InterruptionWeight
	if interruptPenalty > float64(rule.InterruptionCap) {
		interruptPenalty = float64(rule.InterruptionCap)
	}
	score := 100 - float64(excess)*rule.DeviationWeight - interruptPenalty
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return int(score + 0.5)
}

// Comparable reports whether a conclusion stamped with ruleVersion can be
// compared directly with conclusions produced under the current rule.
func Comparable(ruleVersion string) bool {
	return ruleVersion == Current().Version
}

// IncomparableReason explains why an old conclusion is not comparable.
func IncomparableReason(ruleVersion string) string {
	current := Current()
	if ruleVersion == current.Version {
		return ""
	}
	old, ok := ByVersion(ruleVersion)
	if !ok {
		return "结论使用未知评分规则 " + ruleVersion + "，与当前 " + current.Version + " 口径不同，不可直接比较。"
	}
	return "评分规则已由 " + old.Version + "（" + old.Name + "）升级为 " +
		current.Version + "（" + current.Name + "），分数口径不同，旧结论标记为不可直接比较；原始时长与中断次数仍可对比。"
}
