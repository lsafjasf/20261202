// Package weekly groups focus sessions by ISO week and builds weekly review
// drafts. Saved reviews remain user-editable; the draft is only a starting
// point.
package weekly

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"focusreview/internal/analyze"
	"focusreview/internal/domain"
	"focusreview/internal/scoring"
)

// DayLayout is the JSON date format used across the app.
const DayLayout = "2006-01-02"

// WeekIDOf returns the ISO week id such as "2026-W49" for a date.
func WeekIDOf(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

// WeekIDOfDate parses a YYYY-MM-DD date and returns its ISO week id.
func WeekIDOfDate(date string) (string, error) {
	t, err := time.Parse(DayLayout, strings.TrimSpace(date))
	if err != nil {
		return "", fmt.Errorf("日期格式应为 YYYY-MM-DD: %w", err)
	}
	return WeekIDOf(t), nil
}

// Range returns the Monday and Sunday dates of an ISO week id.
func Range(weekID string) (start time.Time, end time.Time, err error) {
	var year, week int
	if _, err := fmt.Sscanf(weekID, "%d-W%d", &year, &week); err != nil || year < 2000 || week < 1 || week > 53 {
		return time.Time{}, time.Time{}, fmt.Errorf("非法周 ID: %q", weekID)
	}
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
	// Jan 4 always belongs to ISO week 1; move back to its Monday.
	mondayOfWeek1 := jan4.AddDate(0, 0, -(int(jan4.Weekday())+6)%7)
	start = mondayOfWeek1.AddDate(0, 0, 7*(week-1))
	end = start.AddDate(0, 0, 6)
	return start, end, nil
}

// RangeStrings returns formatted Monday/Sunday dates for a week id.
func RangeStrings(weekID string) (string, string, error) {
	start, end, err := Range(weekID)
	if err != nil {
		return "", "", err
	}
	return start.Format(DayLayout), end.Format(DayLayout), nil
}

// SortWeekIDs sorts ISO week ids chronologically (oldest first).
func SortWeekIDs(ids []string) []string {
	out := append([]string(nil), ids...)
	sort.SliceStable(out, func(i, j int) bool {
		si, ei, _ := Range(out[i])
		sj, ej, _ := Range(out[j])
		if si.Equal(sj) {
			return ei.Before(ej)
		}
		return si.Before(sj)
	})
	return out
}

// Aggregate builds WeekMetrics from the given sessions (caller filters week).
// The rule version determines the aggregated score.
func Aggregate(weekID string, sessions []domain.FocusSession, rule scoring.Rule) domain.WeekMetrics {
	start, end, _ := RangeStrings(weekID)
	m := domain.WeekMetrics{
		WeekID:      weekID,
		StartDate:   start,
		EndDate:     end,
		RuleVersion: rule.Version,
		ReasonStats: []domain.ReasonStat{},
	}
	ids := make(map[string]struct{})
	for _, s := range sessions {
		if s.WeekID != weekID {
			continue
		}
		m.SessionCount++
		m.PlannedMin += s.PlannedMin
		m.ActualMin += s.ActualMin
		for _, it := range s.Interruptions {
			m.InterruptionCount += it.Count
		}
		ids[s.ID] = struct{}{}
	}
	m.DeviationMin = m.ActualMin - m.PlannedMin
	if m.PlannedMin > 0 {
		m.AdherencePct = float64(int(float64(m.ActualMin)/float64(m.PlannedMin)*1000+0.5)) / 10
	}
	if m.SessionCount > 0 {
		m.AvgInterruptions = float64(int(float64(m.InterruptionCount)/float64(m.SessionCount)*10+0.5)) / 10
	}
	weekSessions := make([]domain.FocusSession, 0, m.SessionCount)
	for _, s := range sessions {
		if s.WeekID == weekID {
			weekSessions = append(weekSessions, s)
		}
	}
	m.ReasonStats = analyze.AggregateReasons(weekSessions)
	m.Score = scoring.Score(rule, m.PlannedMin, m.ActualMin, m.InterruptionCount)
	return m
}

// TaskVersions collects the distinct task/version pairs in sessions.
func TaskVersions(sessions []domain.FocusSession, weekID string) []domain.TaskVersionRef {
	seen := map[string]domain.TaskVersionRef{}
	var out []domain.TaskVersionRef
	for _, s := range sessions {
		if s.WeekID != weekID {
			continue
		}
		key := s.TaskID + "|" + s.TaskVersion
		if _, ok := seen[key]; ok {
			continue
		}
		ref := domain.TaskVersionRef{TaskID: s.TaskID, TaskName: s.TaskName, TaskVersion: s.TaskVersion}
		seen[key] = ref
		out = append(out, ref)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TaskName != out[j].TaskName {
			return out[i].TaskName < out[j].TaskName
		}
		return out[i].TaskVersion < out[j].TaskVersion
	})
	return out
}

// DraftReview builds an unsaved weekly review draft. If prev is non-nil its
// metrics feed the week-over-week narrative.
func DraftReview(weekID string, sessions []domain.FocusSession, rule scoring.Rule, prev *domain.WeeklyReview) domain.WeeklyReview {
	m := Aggregate(weekID, sessions, rule)
	var prevAdherence *float64
	if prev != nil && prev.Metrics.SessionCount > 0 {
		v := prev.Metrics.AdherencePct
		prevAdherence = &v
	}
	var top *domain.ReasonStat
	if len(m.ReasonStats) > 0 {
		top = &m.ReasonStats[0]
	}
	conclusion := analyze.WeeklyConclusion(m, prevAdherence, top)
	adjustments := analyze.WeeklyAdjustments(m)
	ids := make([]string, 0, m.SessionCount)
	for _, s := range sessions {
		if s.WeekID == weekID {
			ids = append(ids, s.ID)
		}
	}
	return domain.WeeklyReview{
		ID:              "WR-" + weekID,
		WeekID:          weekID,
		Title:           weekID + " 专注周复盘",
		Conclusion:      conclusion,
		DraftConclusion: conclusion,
		Adjustments:     adjustments,
		SessionIDs:      ids,
		TaskVersions:    TaskVersions(sessions, weekID),
		Metrics:         m,
		Score:           m.Score,
		RuleVersion:     rule.Version,
	}
}

// AllWeekIDs returns sorted unique week ids present in sessions and reviews.
func AllWeekIDs(sessions []domain.FocusSession, reviews []domain.WeeklyReview) []string {
	set := map[string]struct{}{}
	for _, s := range sessions {
		set[s.WeekID] = struct{}{}
	}
	for _, r := range reviews {
		set[r.WeekID] = struct{}{}
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	return SortWeekIDs(ids)
}
