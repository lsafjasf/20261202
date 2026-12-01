// Package merge builds cross-week review reports. It (1) merges duplicate
// interruption reasons across weeks by normalized key while keeping every
// raw wording and original session intact, (2) aligns metrics by task id and
// task version, and (3) links saved weekly adjustments to measurable changes
// in the following week. Conclusions scored under an older rule version are
// flagged not directly comparable.
package merge

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"focusreview/internal/analyze"
	"focusreview/internal/domain"
	"focusreview/internal/scoring"
	"focusreview/internal/weekly"
)

// ReasonWeekCount is one reason's count inside one week.
type ReasonWeekCount struct {
	WeekID   string `json:"weekId"`
	Count    int    `json:"count"`
	Sessions int    `json:"sessions"`
}

// MergedReason is a cross-week merged interruption category.
type MergedReason struct {
	ReasonKey    string            `json:"reasonKey"`
	Label        string            `json:"label"`
	Aliases      []string          `json:"aliases"` // all distinct original wordings merged into this key
	TotalCount   int               `json:"totalCount"`
	SessionCount int               `json:"sessionCount"`
	Weeks        []ReasonWeekCount `json:"weeks"`
	SessionIDs   []string          `json:"sessionIds"`
}

// WeekComparison is one row of the cross-week comparison table.
type WeekComparison struct {
	WeekID             string              `json:"weekId"`
	StartDate          string              `json:"startDate"`
	EndDate            string              `json:"endDate"`
	SessionCount       int                 `json:"sessionCount"`
	PlannedMin         int                 `json:"plannedMin"`
	ActualMin          int                 `json:"actualMin"`
	AdherencePct       float64             `json:"adherencePct"`
	AdherenceDelta     *float64            `json:"adherenceDelta,omitempty"`
	InterruptionCount  int                 `json:"interruptionCount"`
	AvgInterruptions   float64             `json:"avgInterruptionsPerSession"`
	Score              int                 `json:"score"`
	RuleVersion        string              `json:"ruleVersion"`
	Comparable         bool                `json:"comparable"`
	IncomparableReason string              `json:"incomparableReason,omitempty"`
	HasReview          bool                `json:"hasReview"`
	ReviewConclusion   string              `json:"reviewConclusion,omitempty"`
	Adjustments        []string            `json:"adjustments,omitempty"`
	ReasonStats        []domain.ReasonStat `json:"reasonStats"`
}

// VersionMetric is metrics for one task version.
type VersionMetric struct {
	TaskID            string  `json:"taskId"`
	TaskName          string  `json:"taskName"`
	TaskVersion       string  `json:"taskVersion"`
	WeekID            string  `json:"weekId"`
	Sessions          int     `json:"sessions"`
	PlannedMin        int     `json:"plannedMin"`
	ActualMin         int     `json:"actualMin"`
	AdherencePct      float64 `json:"adherencePct"`
	InterruptionCount int     `json:"interruptionCount"`
	AvgInterruptions  float64 `json:"avgInterruptionsPerSession"`
	Score             int     `json:"score"`
	RuleVersion       string  `json:"ruleVersion"`
	Comparable        bool    `json:"comparable"`
}

// TaskVersionAlignment aligns the versions of one task across weeks.
type TaskVersionAlignment struct {
	TaskID     string          `json:"taskId"`
	TaskName   string          `json:"taskName"`
	Versions   []VersionMetric `json:"versions"`
	Trend      string          `json:"trend"` // improved | declined | flat | insufficient
	TrendLabel string          `json:"trendLabel"`
}

// AdjustmentEffect compares one saved adjustment with the next week's data.
type AdjustmentEffect struct {
	FromWeek        string  `json:"fromWeek"`
	ToWeek          string  `json:"toWeek"`
	Adjustment      string  `json:"adjustment"`
	MatchedKey      string  `json:"matchedReasonKey,omitempty"`
	MatchedLabel    string  `json:"matchedReasonLabel,omitempty"`
	BeforeCount     int     `json:"beforeCount"`
	AfterCount      int     `json:"afterCount"`
	BeforeRate      float64 `json:"beforeRatePerSession"`
	AfterRate       float64 `json:"afterRatePerSession"`
	DeltaCount      int     `json:"deltaCount"`
	AdherenceBefore float64 `json:"adherenceBefore"`
	AdherenceAfter  float64 `json:"adherenceAfter"`
	Verdict         string  `json:"verdict"` // improved | declined | flat | unlinked
	VerdictLabel    string  `json:"verdictLabel"`
	Detail          string  `json:"detail"`
}

// Report is the full cross-week merge result.
type Report struct {
	GeneratedAt          string                 `json:"generatedAt"`
	CurrentRuleVersion   string                 `json:"currentRuleVersion"`
	WeekIDs              []string               `json:"weekIds"`
	Weeks                []WeekComparison       `json:"weeks"`
	MergedReasons        []MergedReason         `json:"mergedReasons"`
	TaskAlignments       []TaskVersionAlignment `json:"taskVersionAlignments"`
	AdjustmentEffects    []AdjustmentEffect     `json:"adjustmentEffects"`
	RawSessions          []domain.FocusSession  `json:"rawSessions"`
	PreservedRecordCount int                    `json:"preservedRecordCount"`
	DistinctRawWording   int                    `json:"distinctRawWording"`
	MergedDuplicateCount int                    `json:"mergedDuplicateCount"`
	Notes                []string               `json:"notes"`
}

// Build constructs a cross-week report for the requested weeks. Week ids are
// sorted chronologically; sessions/reviews outside them are ignored.
func Build(weekIDs []string, allSessions []domain.FocusSession, reviews []domain.WeeklyReview, currentRule scoring.Rule, now time.Time) (*Report, error) {
	weeks := weekly.SortWeekIDs(weekIDs)
	if len(weeks) == 0 {
		return nil, fmt.Errorf("请至少选择一个周")
	}
	weekSet := map[string]struct{}{}
	for _, w := range weeks {
		if _, _, err := weekly.Range(w); err != nil {
			return nil, err
		}
		weekSet[w] = struct{}{}
	}

	sessions := make([]domain.FocusSession, 0)
	for _, s := range allSessions {
		if _, ok := weekSet[s.WeekID]; ok {
			sessions = append(sessions, s)
		}
	}
	reviewByWeek := map[string]domain.WeeklyReview{}
	for _, r := range reviews {
		if _, ok := weekSet[r.WeekID]; ok {
			reviewByWeek[r.WeekID] = r
		}
	}

	rep := &Report{
		GeneratedAt:          now.Format(time.RFC3339),
		CurrentRuleVersion:   currentRule.Version,
		WeekIDs:              weeks,
		RawSessions:          sessions,
		PreservedRecordCount: len(sessions),
		Notes:                []string{},
	}

	rep.Weeks = buildWeekComparisons(weeks, sessions, reviewByWeek, currentRule)
	rep.MergedReasons, rep.DistinctRawWording, rep.MergedDuplicateCount = buildMergedReasons(weeks, sessions)
	rep.TaskAlignments = buildTaskAlignments(weeks, sessions, currentRule)
	rep.AdjustmentEffects = buildAdjustmentEffects(weeks, sessions, reviewByWeek)
	rep.Notes = buildNotes(rep)
	return rep, nil
}

func weekSessions(sessions []domain.FocusSession, weekID string) []domain.FocusSession {
	out := make([]domain.FocusSession, 0)
	for _, s := range sessions {
		if s.WeekID == weekID {
			out = append(out, s)
		}
	}
	return out
}

func buildWeekComparisons(weeks []string, sessions []domain.FocusSession, reviews map[string]domain.WeeklyReview, currentRule scoring.Rule) []WeekComparison {
	out := make([]WeekComparison, 0, len(weeks))
	var prevAdherence *float64
	for _, wid := range weeks {
		ss := weekSessions(sessions, wid)
		// Prefer the rule stamped by the saved review; otherwise the rule used
		// by the majority of session analyses; fallback current.
		ruleVersion := currentRule.Version
		if rv, ok := reviews[wid]; ok && rv.RuleVersion != "" {
			ruleVersion = rv.RuleVersion
		} else if len(ss) > 0 {
			ruleVersion = dominantRule(ss)
		}
		rule, _ := scoring.ByVersion(ruleVersion)
		if rule.Version == "" {
			rule = currentRule
			ruleVersion = currentRule.Version
		}
		m := weekly.Aggregate(wid, ss, rule)
		row := WeekComparison{
			WeekID:            wid,
			StartDate:         m.StartDate,
			EndDate:           m.EndDate,
			SessionCount:      m.SessionCount,
			PlannedMin:        m.PlannedMin,
			ActualMin:         m.ActualMin,
			AdherencePct:      m.AdherencePct,
			InterruptionCount: m.InterruptionCount,
			AvgInterruptions:  m.AvgInterruptions,
			Score:             m.Score,
			RuleVersion:       ruleVersion,
			Comparable:        ruleVersion == currentRule.Version,
			ReasonStats:       m.ReasonStats,
		}
		if prevAdherence != nil {
			d := round1(m.AdherencePct - *prevAdherence)
			row.AdherenceDelta = &d
		}
		v := m.AdherencePct
		prevAdherence = &v
		if rv, ok := reviews[wid]; ok {
			row.HasReview = true
			row.ReviewConclusion = rv.Conclusion
			row.Adjustments = rv.Adjustments
			row.Score = rv.Score
			row.RuleVersion = rv.RuleVersion
			row.Comparable = rv.RuleVersion == currentRule.Version
			if !row.Comparable {
				row.IncomparableReason = scoring.IncomparableReason(rv.RuleVersion)
			}
		} else if !row.Comparable {
			row.IncomparableReason = scoring.IncomparableReason(ruleVersion)
		}
		out = append(out, row)
	}
	return out
}

func dominantRule(ss []domain.FocusSession) string {
	counts := map[string]int{}
	for _, s := range ss {
		if s.RuleVersion != "" {
			counts[s.RuleVersion]++
		}
	}
	best, bestN := "", 0
	for v, n := range counts {
		if n > bestN {
			best, bestN = v, n
		}
	}
	return best
}

type mergedAcc struct {
	reason  MergedReason
	rawSet  map[string]struct{}
	weekCnt map[string]*ReasonWeekCount
	sessSet map[string]struct{}
}

func buildMergedReasons(weeks []string, sessions []domain.FocusSession) ([]MergedReason, int, int) {
	byKey := map[string]*mergedAcc{}
	var order []string
	distinctRaw := map[string]struct{}{}

	for _, s := range sessions {
		for _, it := range s.Interruptions {
			key := it.ReasonKey
			label := it.Label
			if key == "" {
				key, label = analyze.NormalizeReason(it.RawReason)
			}
			if label == "" {
				label = analyze.LabelOf(key)
			}
			raw := strings.TrimSpace(it.RawReason)
			if raw != "" {
				distinctRaw[raw] = struct{}{}
			}
			acc, ok := byKey[key]
			if !ok {
				acc = &mergedAcc{
					reason:  MergedReason{ReasonKey: key, Label: label, Aliases: []string{}, Weeks: []ReasonWeekCount{}, SessionIDs: []string{}},
					rawSet:  map[string]struct{}{},
					weekCnt: map[string]*ReasonWeekCount{},
					sessSet: map[string]struct{}{},
				}
				byKey[key] = acc
				order = append(order, key)
			}
			acc.reason.TotalCount += it.Count
			acc.sessSet[s.ID] = struct{}{}
			if raw != "" {
				acc.rawSet[raw] = struct{}{}
			}
			wc, ok := acc.weekCnt[s.WeekID]
			if !ok {
				wc = &ReasonWeekCount{WeekID: s.WeekID}
				acc.weekCnt[s.WeekID] = wc
			}
			wc.Count += it.Count
			wc.Sessions++
		}
	}

	// Preserve requested week order in per-week breakdowns.
	weekOrder := map[string]int{}
	for i, w := range weeks {
		weekOrder[w] = i
	}
	out := make([]MergedReason, 0, len(order))
	duplicateMergeCount := 0
	for _, key := range order {
		acc := byKey[key]
		aliases := make([]string, 0, len(acc.rawSet))
		for raw := range acc.rawSet {
			aliases = append(aliases, raw)
		}
		sort.Strings(aliases)
		acc.reason.Aliases = aliases
		// Number of raw wordings that were folded into this canonical key
		// beyond the single most common one = "duplicate reasons merged".
		if len(aliases) > 1 {
			duplicateMergeCount += len(aliases) - 1
		}
		wcs := make([]ReasonWeekCount, 0, len(acc.weekCnt))
		for _, wc := range acc.weekCnt {
			wcs = append(wcs, *wc)
		}
		sort.SliceStable(wcs, func(i, j int) bool { return weekOrder[wcs[i].WeekID] < weekOrder[wcs[j].WeekID] })
		acc.reason.Weeks = wcs
		ids := make([]string, 0, len(acc.sessSet))
		for id := range acc.sessSet {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		acc.reason.SessionIDs = ids
		acc.reason.SessionCount = len(ids)
		out = append(out, acc.reason)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TotalCount != out[j].TotalCount {
			return out[i].TotalCount > out[j].TotalCount
		}
		return out[i].ReasonKey < out[j].ReasonKey
	})
	return out, len(distinctRaw), duplicateMergeCount
}

type taskAcc struct {
	taskID, taskName string
	versions         map[string]*VersionMetric
}

func buildTaskAlignments(weeks []string, sessions []domain.FocusSession, currentRule scoring.Rule) []TaskVersionAlignment {
	tasks := map[string]*taskAcc{}
	var taskOrder []string
	for _, s := range sessions {
		acc, ok := tasks[s.TaskID]
		if !ok {
			acc = &taskAcc{taskID: s.TaskID, taskName: s.TaskName, versions: map[string]*VersionMetric{}}
			tasks[s.TaskID] = acc
			taskOrder = append(taskOrder, s.TaskID)
		}
		if acc.taskName == "" {
			acc.taskName = s.TaskName
		}
		vm, ok := acc.versions[s.TaskVersion]
		if !ok {
			ruleVersion := s.RuleVersion
			if ruleVersion == "" {
				ruleVersion = currentRule.Version
			}
			rule, _ := scoring.ByVersion(ruleVersion)
			if rule.Version == "" {
				rule = currentRule
				ruleVersion = currentRule.Version
			}
			vm = &VersionMetric{
				TaskID: s.TaskID, TaskName: s.TaskName, TaskVersion: s.TaskVersion,
				WeekID: s.WeekID, RuleVersion: ruleVersion, Comparable: ruleVersion == currentRule.Version,
			}
			acc.versions[s.TaskVersion] = vm
		}
		vm.Sessions++
		vm.PlannedMin += s.PlannedMin
		vm.ActualMin += s.ActualMin
		for _, it := range s.Interruptions {
			vm.InterruptionCount += it.Count
		}
	}

	out := make([]TaskVersionAlignment, 0, len(taskOrder))
	for _, tid := range taskOrder {
		acc := tasks[tid]
		versions := make([]VersionMetric, 0, len(acc.versions))
		for _, vm := range acc.versions {
			if vm.PlannedMin > 0 {
				vm.AdherencePct = round1(float64(vm.ActualMin) / float64(vm.PlannedMin) * 100)
			}
			if vm.Sessions > 0 {
				vm.AvgInterruptions = round1(float64(vm.InterruptionCount) / float64(vm.Sessions))
			}
			rule, ok := scoring.ByVersion(vm.RuleVersion)
			if !ok {
				rule = currentRule
			}
			vm.Score = scoring.Score(rule, vm.PlannedMin, vm.ActualMin, vm.InterruptionCount)
			versions = append(versions, *vm)
		}
		sort.SliceStable(versions, func(i, j int) bool {
			return versionRank(versions[i].TaskVersion) < versionRank(versions[j].TaskVersion)
		})
		align := TaskVersionAlignment{TaskID: tid, TaskName: acc.taskName, Versions: versions}
		align.Trend, align.TrendLabel = trendOf(versions)
		out = append(out, align)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].TaskName < out[j].TaskName })
	return out
}

// versionRank orders "v10" after "v2"; non-numeric suffixes sort after digits.
func versionRank(v string) int {
	v = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(v)), "v")
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return 9000 + int(r)
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func trendOf(versions []VersionMetric) (string, string) {
	if len(versions) < 2 {
		return "insufficient", "版本数据不足，暂无跨版本趋势"
	}
	first, last := versions[0], versions[len(versions)-1]
	adhDelta := last.AdherencePct - first.AdherencePct
	rateDelta := last.AvgInterruptions - first.AvgInterruptions
	switch {
	case adhDelta >= 5 || rateDelta <= -0.5:
		return "improved", fmt.Sprintf("改善：达成率 %+.0f 个百分点，人均中断 %+.1f 次", adhDelta, rateDelta)
	case adhDelta <= -5 || rateDelta >= 0.5:
		return "declined", fmt.Sprintf("退步：达成率 %+.0f 个百分点，人均中断 %+.1f 次", adhDelta, rateDelta)
	default:
		return "flat", fmt.Sprintf("基本持平：达成率 %+.0f 个百分点，人均中断 %+.1f 次", adhDelta, rateDelta)
	}
}

func buildAdjustmentEffects(weeks []string, sessions []domain.FocusSession, reviews map[string]domain.WeeklyReview) []AdjustmentEffect {
	var effects []AdjustmentEffect
	for i, wid := range weeks {
		rv, ok := reviews[wid]
		if !ok || len(rv.Adjustments) == 0 {
			continue
		}
		// Next selected week that has sessions.
		nextID := ""
		for j := i + 1; j < len(weeks); j++ {
			if len(weekSessions(sessions, weeks[j])) > 0 {
				nextID = weeks[j]
				break
			}
		}
		before := weekly.Aggregate(wid, sessions, scoring.Current())
		var after domain.WeekMetrics
		hasAfter := nextID != ""
		if hasAfter {
			after = weekly.Aggregate(nextID, sessions, scoring.Current())
		}
		for _, adj := range rv.Adjustments {
			eff := AdjustmentEffect{
				FromWeek:        wid,
				ToWeek:          nextID,
				Adjustment:      adj,
				AdherenceBefore: before.AdherencePct,
				AdherenceAfter:  after.AdherencePct,
			}
			key, label, matched := analyze.MatchAdjustment(adj)
			if !matched || !hasAfter {
				eff.Verdict = "unlinked"
				eff.VerdictLabel = "待下一周期验证"
				if !hasAfter {
					eff.Detail = "之后没有可对比的周记录，效果将在后续周复盘中验证。"
				} else {
					eff.Detail = "该调整未关联到可量化的中断原因，可结合达成率变化人工判断。"
				}
				effects = append(effects, eff)
				continue
			}
			eff.MatchedKey = key
			eff.MatchedLabel = label
			eff.BeforeCount = reasonCount(before.ReasonStats, key)
			eff.AfterCount = reasonCount(after.ReasonStats, key)
			if before.SessionCount > 0 {
				eff.BeforeRate = round1(float64(eff.BeforeCount) / float64(before.SessionCount))
			}
			if after.SessionCount > 0 {
				eff.AfterRate = round1(float64(eff.AfterCount) / float64(after.SessionCount))
			}
			eff.DeltaCount = eff.AfterCount - eff.BeforeCount
			switch {
			case eff.DeltaCount < 0:
				eff.Verdict = "improved"
				eff.VerdictLabel = "效果改善"
				eff.Detail = fmt.Sprintf("「%s」从 %d 次（人均 %.1f）降至 %d 次（人均 %.1f）。",
					label, eff.BeforeCount, eff.BeforeRate, eff.AfterCount, eff.AfterRate)
			case eff.DeltaCount > 0:
				eff.Verdict = "declined"
				eff.VerdictLabel = "仍在反复"
				eff.Detail = fmt.Sprintf("「%s」从 %d 次（人均 %.1f）升至 %d 次（人均 %.1f），需要换更强的干预。",
					label, eff.BeforeCount, eff.BeforeRate, eff.AfterCount, eff.AfterRate)
			default:
				if eff.BeforeCount == 0 && eff.AfterCount == 0 {
					eff.Verdict = "flat"
					eff.VerdictLabel = "该干扰无记录"
					eff.Detail = fmt.Sprintf("「%s」在两周均无记录，保持当前环境即可。", label)
				} else {
					eff.Verdict = "flat"
					eff.VerdictLabel = "变化不明显"
					eff.Detail = fmt.Sprintf("「%s」维持在 %d 次（人均 %.1f → %.1f），建议调整干预方式或观察更长周期。",
						label, eff.AfterCount, eff.BeforeRate, eff.AfterRate)
				}
			}
			effects = append(effects, eff)
		}
	}
	return effects
}

func reasonCount(stats []domain.ReasonStat, key string) int {
	for _, s := range stats {
		if s.ReasonKey == key {
			return s.Count
		}
	}
	return 0
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

func buildNotes(rep *Report) []string {
	notes := []string{
		"合并只生成归并视图：每条原始专注记录与中断原文都原样保存在 JSON 数据中，未被改写或删除。",
		fmt.Sprintf("本次跨周合并覆盖 %d 个周、%d 条原始记录；%d 种原始中断写法归并为 %d 个标准原因，其中 %d 个重复写法被识别合并。",
			len(rep.WeekIDs), rep.PreservedRecordCount, rep.DistinctRawWording, len(rep.MergedReasons), rep.MergedDuplicateCount),
		"任务版本对齐按 (任务, 版本) 分组：同一任务的 v1/v2/v3 分开比较，避免把不同版本的工作内容混在一起。",
	}
	for _, w := range rep.Weeks {
		if !w.Comparable && w.IncomparableReason != "" {
			notes = append(notes, fmt.Sprintf("%s：%s", w.WeekID, w.IncomparableReason))
		}
	}
	if len(rep.AdjustmentEffects) == 0 {
		notes = append(notes, "所选周中没有已保存的周复盘调整措施，保存周复盘后即可比较调整效果。")
	}
	return notes
}
