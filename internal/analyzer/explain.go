package analyzer

import (
	"sort"
	"strings"

	"metriccaliber/internal/model"
)

// MockExplain 模拟本地模型对口径变化的解释，完全基于确定性规则生成，
// 不调用任何外部服务。返回的每条解释对应一个发生变化的字段。
func MockExplain(metricName string, old model.MetricVersion, draft model.MetricDraft, diffs []model.FieldDiff) []string {
	explanations := make([]string, 0, len(diffs))
	for _, d := range diffs {
		if !d.Changed || d.Excluded {
			continue
		}
		switch d.Kind {
		case model.KindFormula:
			explanations = append(explanations, explainFormula(d.OldValue, d.NewValue))
		case model.KindScope:
			explanations = append(explanations, explainScope(d.OldValue, d.NewValue))
		case model.KindTimeWindow:
			explanations = append(explanations, explainTimeWindow(d.OldValue, d.NewValue))
		case model.KindOther:
			explanations = append(explanations,
				"【"+d.Label+"】由「"+d.OldValue+"」调整为「"+d.NewValue+"」，不改变数值计算逻辑。")
		}
	}
	if len(explanations) == 0 {
		explanations = append(explanations, "未检测到「"+metricName+"」的实质性口径变化，可能为仅排版或文案调整。")
	}
	return explanations
}

func explainFormula(oldFormula, newFormula string) string {
	added, removed := TokenDiff(oldFormula, newFormula)
	sort.Strings(added)
	sort.Strings(removed)
	var b strings.Builder
	b.WriteString("【计算公式】计算逻辑发生变化：")
	if len(removed) > 0 {
		b.WriteString("移除了 ")
		b.WriteString(quoteList(removed))
	}
	if len(added) > 0 {
		if len(removed) > 0 {
			b.WriteString("，")
		}
		b.WriteString("新增了 ")
		b.WriteString(quoteList(added))
	}
	b.WriteString("。历史结果需按新公式重算，重算前后数值不可直接对比。")
	return b.String()
}

func explainScope(oldScope, newScope string) string {
	hint := ""
	switch {
	case strings.Contains(newScope, "剔除") && !strings.Contains(oldScope, "剔除"):
		hint = "新口径收窄了统计对象，预期指标数值会下降。"
	case strings.Contains(newScope, "含") && strings.Contains(oldScope, "剔除"):
		hint = "新口径扩大了统计对象，预期指标数值会上升。"
	default:
		hint = "统计对象集合发生变化，变化方向需结合实际数据验证。"
	}
	return "【统计范围】由「" + oldScope + "」调整为「" + newScope + "」。" + hint
}

func explainTimeWindow(oldWindow, newWindow string) string {
	return "【时间窗】聚合周期由「" + oldWindow + "」调整为「" + newWindow +
		"」。周期边界与同比/环比基准全部改变，受影响图表的横轴刻度与告警阈值需同步调整，历史窗口数据均需回补。"
}

func quoteList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "「" + item + "」"
	}
	return strings.Join(quoted, "、")
}
