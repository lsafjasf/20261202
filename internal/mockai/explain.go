// Package mockai 用本地确定性规则模拟模型调用，不依赖外部服务。
package mockai

import (
	"fmt"
	"strings"

	"groupcompare/internal/model"
)

var metricLabels = map[string]string{
	"scale":      "日均规模",
	"retention":  "留存率",
	"conversion": "转化率",
}

// Explain 基于差异结构生成一段简短中文解释，相同输入始终得到相同输出。
func Explain(left, right model.MetricSummary, diffs []model.Diff, focus string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "【本地 mock 模型】对比 %s 与 %s 在 %s 至 %s（%d 天）的表现：",
		left.GroupName, right.GroupName, left.StartDate, left.EndDate, left.Days)

	ordered := orderDiffs(diffs, focus)
	for i, d := range ordered {
		label := metricLabels[d.Metric]
		who, verb := direction(left.GroupName, right.GroupName, d)
		fmt.Fprintf(&b, "%s%s方面，%s%s %s（差值 %s，相对差异 %.1f%%）。",
			sentenceSep(i), label, who, verb, formatValue(d.Metric, d.Absolute),
			formatValue(d.Metric, d.Absolute), d.Relative*100)
	}

	if focus != "" {
		if _, ok := findDiff(diffs, focus); ok {
			fmt.Fprintf(&b, " 当前聚焦指标为%s，建议优先关注该差距。", metricLabels[focus])
		}
	}
	return b.String()
}

func orderDiffs(diffs []model.Diff, focus string) []model.Diff {
	out := append([]model.Diff{}, diffs...)
	if focus == "" {
		return out
	}
	for i, d := range out {
		if d.Metric == focus {
			focused := out[i]
			rest := append(out[:i], out[i+1:]...)
			return append([]model.Diff{focused}, rest...)
		}
	}
	return out
}

func findDiff(diffs []model.Diff, metric string) (model.Diff, bool) {
	for _, d := range diffs {
		if d.Metric == metric {
			return d, true
		}
	}
	return model.Diff{}, false
}

func direction(leftName, rightName string, d model.Diff) (string, string) {
	switch d.Direction {
	case "left_higher":
		return leftName, "高出"
	case "right_higher":
		return rightName, "高出"
	default:
		return leftName, "与对方持平"
	}
}

func formatValue(metric string, v float64) string {
	abs := v
	if abs < 0 {
		abs = -abs
	}
	switch metric {
	case "scale":
		return fmt.Sprintf("%.0f 人", abs)
	default:
		return fmt.Sprintf("%.2f%%", abs*100)
	}
}

func sentenceSep(i int) string {
	if i == 0 {
		return ""
	}
	return " "
}
