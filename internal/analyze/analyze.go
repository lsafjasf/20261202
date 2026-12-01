package analyze

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"focusreview/internal/domain"
	"focusreview/internal/scoring"
)

// SessionInput is the user-provided focus block before normalization.
type SessionInput struct {
	PlannedMin    int                   `json:"plannedMin"`
	ActualMin     int                   `json:"actualMin"`
	Interruptions []domain.Interruption `json:"interruptions"`
}

// NormalizeInterruptions fills Key/Label and defaults Count. It returns a new
// slice; the caller keeps the original RawReason values untouched.
func NormalizeInterruptions(in []domain.Interruption) []domain.Interruption {
	out := make([]domain.Interruption, 0, len(in))
	for _, item := range in {
		raw := strings.TrimSpace(item.RawReason)
		if raw == "" {
			continue
		}
		count := item.Count
		if count <= 0 {
			count = 1
		}
		if count > 99 {
			count = 99
		}
		key, label := NormalizeReason(raw)
		out = append(out, domain.Interruption{
			RawReason: raw,
			ReasonKey: key,
			Label:     label,
			Count:     count,
			Note:      strings.TrimSpace(item.Note),
		})
	}
	return out
}

// AggregateReasons sums normalized interruptions across sessions. RawReasons
// keeps every distinct original wording (the duplicate evidence).
func AggregateReasons(sessions []domain.FocusSession) []domain.ReasonStat {
	type acc struct {
		stat      domain.ReasonStat
		rawSet    map[string]struct{}
		sessionID map[string]struct{}
	}
	byKey := make(map[string]*acc)
	var order []string
	for _, sess := range sessions {
		for _, item := range sess.Interruptions {
			key := item.ReasonKey
			if key == "" {
				key, item.Label = NormalizeReason(item.RawReason)
			}
			if item.Label == "" {
				item.Label = LabelOf(key)
			}
			a, ok := byKey[key]
			if !ok {
				a = &acc{
					stat:      domain.ReasonStat{ReasonKey: key, Label: item.Label},
					rawSet:    map[string]struct{}{},
					sessionID: map[string]struct{}{},
				}
				byKey[key] = a
				order = append(order, key)
			}
			a.stat.Count += item.Count
			if item.RawReason != "" {
				a.rawSet[item.RawReason] = struct{}{}
			}
			a.sessionID[sess.ID] = struct{}{}
		}
	}
	stats := make([]domain.ReasonStat, 0, len(order))
	for _, key := range order {
		a := byKey[key]
		a.stat.Sessions = len(a.sessionID)
		raws := make([]string, 0, len(a.rawSet))
		for r := range a.rawSet {
			raws = append(raws, r)
		}
		sort.Strings(raws)
		a.stat.RawReasons = raws
		stats = append(stats, a.stat)
	}
	sortReasonStats(stats)
	return stats
}

func sortReasonStats(stats []domain.ReasonStat) {
	sort.SliceStable(stats, func(i, j int) bool {
		if stats[i].Count != stats[j].Count {
			return stats[i].Count > stats[j].Count
		}
		return stats[i].ReasonKey < stats[j].ReasonKey
	})
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// Analyze runs the local mock model for one focus session.
func Analyze(in SessionInput, rule scoring.Rule) *domain.Analysis {
	items := NormalizeInterruptions(in.Interruptions)
	planned := in.PlannedMin
	actual := in.ActualMin
	if planned <= 0 {
		planned = 1
	}
	deviation := actual - planned
	deviationPct := float64(deviation) / float64(planned) * 100
	adherence := float64(actual) / float64(planned) * 100

	count := 0
	for _, it := range items {
		count += it.Count
	}

	// Build a single-session slice so AggregateReasons yields per-reason stats.
	ghost := []domain.FocusSession{{ID: "session", Interruptions: items}}
	reasons := AggregateReasons(ghost)

	score := scoring.Score(rule, planned, actual, count)

	a := &domain.Analysis{
		RuleVersion:       rule.Version,
		PlannedMin:        planned,
		ActualMin:         actual,
		DeviationMin:      deviation,
		DeviationPct:      round1(deviationPct),
		AdherencePct:      round1(adherence),
		InterruptionCount: count,
		Score:             score,
		CommonReasons:     reasons,
		Suggestions:       SuggestionsFor(planned, actual, count, reasons, rule),
	}
	a.TimeNote = TimeNote(planned, actual, deviation, adherence, rule)
	a.DraftConclusion = SessionConclusion(a)
	return a
}

// TimeNote renders the time-deviation summary sentence.
func TimeNote(planned, actual, deviation int, adherence float64, rule scoring.Rule) string {
	switch {
	case deviation > rule.ToleranceMin:
		return fmt.Sprintf("计划专注 %d 分钟，实际完成 %d 分钟，超出计划 %d 分钟，达成率 %.0f%%；状态投入度高，但要留意疲劳累积。",
			planned, actual, deviation, adherence)
	case deviation < -rule.ToleranceMin:
		return fmt.Sprintf("计划专注 %d 分钟，实际完成 %d 分钟，比计划少 %d 分钟，达成率 %.0f%%；计划时长与真实专注容量存在明显偏差。",
			planned, actual, -deviation, adherence)
	case deviation < 0:
		return fmt.Sprintf("计划专注 %d 分钟，实际完成 %d 分钟，少 %d 分钟（在 %d 分钟容忍区间内），达成率 %.0f%%，整体贴近计划。",
			planned, actual, -deviation, rule.ToleranceMin, adherence)
	case deviation > 0:
		return fmt.Sprintf("计划专注 %d 分钟，实际完成 %d 分钟，多 %d 分钟（在 %d 分钟容忍区间内），达成率 %.0f%%，节奏稳定。",
			planned, actual, deviation, rule.ToleranceMin, adherence)
	default:
		return fmt.Sprintf("计划与实际均为 %d 分钟，达成率 100%%，时间把控准确。", planned)
	}
}

// SuggestionsFor produces the "next adjustment" list from metrics and reasons.
func SuggestionsFor(planned, actual, interruptCount int, reasons []domain.ReasonStat, rule scoring.Rule) []string {
	var out []string
	deviation := actual - planned

	if deviation < -rule.ToleranceMin {
		target := actual
		if target < 25 {
			target = 25
		}
		target = ((target + 14) / 15) * 15 // round up to next 15-minute block
		out = append(out, fmt.Sprintf(
			"下次把计划时长从 %d 分钟下调到约 %d 分钟（或拆成两个 45 分钟块），先保证“能完成”再逐步加量。",
			planned, target))
	} else if deviation > rule.ToleranceMin*2 {
		out = append(out, fmt.Sprintf(
			"实际比计划多 %d 分钟，建议在计划中预留 10-15 分钟缓冲，并在超额后安排休息，避免下一段专注力下降。",
			deviation))
	}

	for i, r := range reasons {
		if i >= 3 {
			break
		}
		if r.Count >= 1 {
			out = append(out, fmt.Sprintf("针对「%s」（本次 %d 次）：%s", r.Label, r.Count, AdviceOf(r.ReasonKey)))
		}
	}

	if interruptCount == 0 {
		out = append(out, "本次没有记录到中断，保持当前环境与仪式感，并把这套开场流程固定为专注模板。")
	}
	if len(out) == 0 {
		out = append(out, "保持当前节奏：固定专注时段、明确单块目标，并继续记录中断原因以便发现规律。")
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// SessionConclusion renders the editable conclusion draft for one session.
func SessionConclusion(a *domain.Analysis) string {
	var b strings.Builder
	fmt.Fprintf(&b, "本次计划专注 %d 分钟，实际 %d 分钟（偏差 %+d 分钟，达成率 %.0f%%），",
		a.PlannedMin, a.ActualMin, a.DeviationMin, a.AdherencePct)
	if a.InterruptionCount == 0 {
		b.WriteString("未记录到中断，专注完整性很好。")
	} else {
		labels := make([]string, 0, len(a.CommonReasons))
		for _, r := range a.CommonReasons {
			labels = append(labels, fmt.Sprintf("%s %d 次", r.Label, r.Count))
		}
		fmt.Fprintf(&b, "共记录 %d 次中断，主要干扰为%s。", a.InterruptionCount, strings.Join(labels, "、"))
	}
	if len(a.Suggestions) > 0 {
		b.WriteString("下一次调整：")
		b.WriteString(strings.TrimPrefix(a.Suggestions[0], "针对"))
	}
	return b.String()
}

// WeeklyConclusion renders the week-level editable conclusion draft.
func WeeklyConclusion(m domain.WeekMetrics, prevAdherence *float64, topReason *domain.ReasonStat) string {
	var b strings.Builder
	fmt.Fprintf(&b, "本周共完成 %d 个专注记录，计划 %d 分钟、实际 %d 分钟，整体达成率 %.0f%%（时间偏差 %+d 分钟）；",
		m.SessionCount, m.PlannedMin, m.ActualMin, m.AdherencePct, m.DeviationMin)
	if m.InterruptionCount == 0 {
		b.WriteString("全周未记录中断。")
	} else if topReason != nil {
		fmt.Fprintf(&b, "累计中断 %d 次、平均每个记录 %.1f 次，最常见干扰是「%s」（%d 次，归并自 %d 种原始写法）。",
			m.InterruptionCount, m.AvgInterruptions, topReason.Label, topReason.Count, len(topReason.RawReasons))
	} else {
		fmt.Fprintf(&b, "累计中断 %d 次、平均每个记录 %.1f 次。", m.InterruptionCount, m.AvgInterruptions)
	}
	if prevAdherence != nil {
		delta := m.AdherencePct - *prevAdherence
		if delta >= 3 {
			fmt.Fprintf(&b, "对比上周达成率 %.0f%%，本周提升 %.0f 个百分点，调整措施开始见效。", *prevAdherence, delta)
		} else if delta <= -3 {
			fmt.Fprintf(&b, "对比上周达成率 %.0f%%，本周下降 %.0f 个百分点，需要重新检查计划量与干扰源。", *prevAdherence, -delta)
		} else {
			fmt.Fprintf(&b, "对比上周达成率 %.0f%%，本周基本持平（%+.0f 个百分点）。", *prevAdherence, delta)
		}
	}
	if len(m.ReasonStats) > 0 {
		b.WriteString(" 下周优先治理排名第一的干扰，并保留可量化的调整动作以便跨周比较。")
	}
	return b.String()
}

// WeeklyAdjustments suggests concrete next-week actions from week stats.
func WeeklyAdjustments(m domain.WeekMetrics) []string {
	var out []string
	if m.AdherencePct < 80 && m.PlannedMin > 0 {
		out = append(out, fmt.Sprintf("把周计划的单块时长下调 15%%-20%%（当前周计划 %d 分钟），优先保证完成率", m.PlannedMin))
	}
	for i, r := range m.ReasonStats {
		if i >= 3 {
			break
		}
		out = append(out, AdviceOf(r.ReasonKey))
	}
	if len(out) == 0 {
		out = append(out, "维持本周专注节奏，继续按任务版本记录时长与中断原因")
	}
	seen := map[string]struct{}{}
	dedup := out[:0]
	for _, s := range out {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		dedup = append(dedup, s)
	}
	if len(dedup) > 4 {
		dedup = dedup[:4]
	}
	return dedup
}
