package check

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"hypocheck/internal/model"
)

// Run 执行完整检查：重算传播 → 缺失 → 冲突 → 偏离历史 → 失效提示。
func (e *Engine) Run(state *model.State) *model.Report {
	hyps := make([]model.Hypothesis, len(state.Hypotheses))
	copy(hyps, state.Hypotheses)

	recomputed, skipped := e.recompute(hyps)
	if recomputed == nil {
		recomputed = []string{}
	}
	if skipped == nil {
		skipped = []string{}
	}

	issues := make([]model.Issue, 0)
	issues = append(issues, e.missingChecks(hyps, state.CurrentNote)...)
	issues = append(issues, e.conflictChecks(hyps)...)
	issues = append(issues, e.deviationChecks(hyps)...)
	issues = append(issues, e.staleChecks(hyps, skipped)...)

	errors := 0
	for _, issue := range issues {
		if issue.Severity == model.SeverityError {
			errors++
		}
	}

	markChecked(hyps)
	state.Hypotheses = hyps

	return &model.Report{
		ID:          reportID(),
		CreatedAt:   state.UpdatedAt,
		Issues:      issues,
		IssueCount:  len(issues),
		ErrorCount:  errors,
		Hypotheses:  hyps,
		Recomputed:  recomputed,
		SkippedLock: skipped,
	}
}

func (e *Engine) missingChecks(hyps []model.Hypothesis, note string) []model.Issue {
	issues := []model.Issue{}
	present := map[string]bool{}
	for _, h := range hyps {
		present[h.Key] = true
		if h.Value == nil {
			issues = append(issues, model.Issue{
				ID:         "missing:value:" + h.Key,
				Kind:       model.KindMissing,
				Severity:   model.SeverityError,
				Keys:       []string{h.Key},
				Message:    fmt.Sprintf("「%s」缺少假设值，无法纳入预测勾稽。", h.Label),
				Suggestion: fmt.Sprintf("参考近四年历史 %s，补充 %s 的本期假设值。", historyText(e.metrics[h.Key]), h.Unit),
			})
		}
	}

	for _, metric := range e.metrics {
		if present[metric.Key] {
			continue
		}
		label := metric.Label
		if strings.Contains(note, label) {
			issues = append(issues, model.Issue{
				ID:         "missing:note:" + metric.Key,
				Kind:       model.KindMissing,
				Severity:   model.SeverityWarning,
				Keys:       []string{metric.Key},
				Message:    fmt.Sprintf("假设说明提到了「%s」，但预测表中没有对应假设。", label),
				Suggestion: fmt.Sprintf("在预测表新增 %s（%s）一行，历史值：%s。", label, metric.Unit, historyText(metric)),
			})
		}
	}
	sortIssues(issues)
	return issues
}

func (e *Engine) conflictChecks(hyps []model.Hypothesis) []model.Issue {
	values := map[string]float64{}
	for _, h := range hyps {
		if h.Value != nil {
			values[h.Key] = *h.Value
		}
	}
	issues := []model.Issue{}
	for _, rule := range model.ConflictRules() {
		violated, detail := rule.Violated(values)
		if !violated {
			continue
		}
		msg := rule.Message
		if detail != "" {
			msg = rule.Message + "（" + detail + "）"
		}
		issues = append(issues, model.Issue{
			ID:         "conflict:" + rule.ID,
			Kind:       model.KindConflict,
			Severity:   model.SeverityError,
			Keys:       append([]string{}, rule.Keys...),
			Message:    msg,
			Suggestion: rule.Suggestion,
		})
	}
	return issues
}

func (e *Engine) deviationChecks(hyps []model.Hypothesis) []model.Issue {
	issues := []model.Issue{}
	for _, h := range hyps {
		metric, ok := e.metrics[h.Key]
		if !ok || h.Value == nil || len(metric.History) == 0 {
			continue
		}
		sum := 0.0
		for _, v := range metric.History {
			sum += v
		}
		avg := sum / float64(len(metric.History))
		if avg == 0 {
			continue
		}
		rel := math.Abs(*h.Value-avg) / avg
		if rel <= model.DeviationThreshold {
			continue
		}
		issues = append(issues, model.Issue{
			ID:       "deviation:" + h.Key,
			Kind:     model.KindDeviation,
			Severity: model.SeverityWarning,
			Keys:     []string{h.Key},
			Message: fmt.Sprintf("「%s」假设值 %s %s 相对历史均值 %s %s 偏离 %.0f%%。",
				h.Label, num(*h.Value), h.Unit, num(avg), h.Unit, rel*100),
			Suggestion: fmt.Sprintf("请核对数据口径；历史值为 %s，如确有结构性变化请在假设说明中注明依据。", historyText(metric)),
		})
	}
	return issues
}

func (e *Engine) staleChecks(hyps []model.Hypothesis, skipped []string) []model.Issue {
	issues := []model.Issue{}
	for _, h := range hyps {
		if !h.PendingRecompute {
			continue
		}
		upstreamLabels := make([]string, 0, len(h.StaleFrom))
		for _, up := range h.StaleFrom {
			if m, ok := e.metrics[up]; ok {
				upstreamLabels = append(upstreamLabels, "「"+m.Label+"」")
			}
		}
		if h.Locked {
			issues = append(issues, model.Issue{
				ID:       "stale:locked:" + h.Key,
				Kind:     model.KindStale,
				Severity: model.SeverityWarning,
				Keys:     []string{h.Key},
				Message: fmt.Sprintf("上游 %s 已变化，但「%s」为人工锁定假设，重算未覆盖其取值。",
					strings.Join(upstreamLabels, "、"), h.Label),
				Suggestion: "请人工复核后更新取值，或先解锁再重新检查以自动重算。",
			})
			continue
		}
		issues = append(issues, model.Issue{
			ID:       "stale:manual:" + h.Key,
			Kind:     model.KindStale,
			Severity: model.SeverityWarning,
			Keys:     []string{h.Key},
			Message: fmt.Sprintf("上游 %s 已变化，「%s」无自动重算公式，当前取值需要人工复核。",
				strings.Join(upstreamLabels, "、"), h.Label),
			Suggestion: "请人工更新该假设值后重新检查。",
		})
	}
	return issues
}

func historyText(m model.Metric) string {
	parts := make([]string, len(m.History))
	for i, v := range m.History {
		parts[i] = num(v)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func num(x float64) string {
	return strconv.FormatFloat(x, 'f', -1, 64)
}

func sortIssues(issues []model.Issue) {
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].ID < issues[j].ID })
}
