package analyzer

import (
	"strings"

	"metriccaliber/internal/model"
)

// BuildDiffs 对比旧版口径与新草案，生成字段级前后对照。
func BuildDiffs(old model.MetricVersion, draft model.MetricDraft) []model.FieldDiff {
	candidates := []model.FieldDiff{
		{Kind: model.KindFormula, Field: "formula", Label: "计算公式", OldValue: old.Formula, NewValue: draft.Formula},
		{Kind: model.KindScope, Field: "scope", Label: "统计范围", OldValue: old.Scope, NewValue: draft.Scope},
		{Kind: model.KindTimeWindow, Field: "timeWindow", Label: "时间窗", OldValue: old.TimeWindow, NewValue: draft.TimeWindow},
		{Kind: model.KindOther, Field: "description", Label: "口径描述", OldValue: old.Description, NewValue: draft.Description},
		{Kind: model.KindOther, Field: "owner", Label: "负责人", OldValue: old.Owner, NewValue: draft.Owner},
	}
	diffs := make([]model.FieldDiff, 0, len(candidates))
	for _, d := range candidates {
		d.Changed = strings.TrimSpace(d.OldValue) != strings.TrimSpace(d.NewValue)
		diffs = append(diffs, d)
	}
	return diffs
}

// FormulaTokens 将公式拆为可比较的词元（标识符与关键字），用于 mock 模型解释公式变化。
func FormulaTokens(formula string) []string {
	separators := func(r rune) bool {
		return r == ' ' || r == '(' || r == ')' || r == ',' || r == '/' || r == '+' ||
			r == '-' || r == '=' || r == '\t'
	}
	raw := strings.FieldsFunc(formula, separators)
	seen := map[string]bool{}
	tokens := make([]string, 0, len(raw))
	for _, t := range raw {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		tokens = append(tokens, t)
	}
	return tokens
}

// TokenDiff 返回公式中新增与移除的词元。
func TokenDiff(oldFormula, newFormula string) (added []string, removed []string) {
	oldSet := map[string]bool{}
	for _, t := range FormulaTokens(oldFormula) {
		oldSet[t] = true
	}
	newSet := map[string]bool{}
	for _, t := range FormulaTokens(newFormula) {
		newSet[t] = true
	}
	for t := range newSet {
		if !oldSet[t] {
			added = append(added, t)
		}
	}
	for t := range oldSet {
		if !newSet[t] {
			removed = append(removed, t)
		}
	}
	return added, removed
}
