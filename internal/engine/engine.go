package engine

import (
	"errors"
	"fmt"
	"sort"

	"groupcompare/internal/model"
)

const (
	StatusCurrent      = "current"
	StatusIncomparable = "incomparable"
	StatusStale        = "stale"
)

var (
	ErrGroupNotFound = errors.New("群组不存在")
	ErrSameGroup     = errors.New("请选择两个不同的群组")
	ErrEmptyWindow   = errors.New("时间窗内没有数据")
	ErrBadWindow     = errors.New("时间窗开始日期不能晚于结束日期")
)

// Summarize 在给定时间窗内聚合一个群组的指标。
func Summarize(g model.Group, ms model.MetricStore, w model.Window) (model.MetricSummary, error) {
	if w.Start > w.End {
		return model.MetricSummary{}, ErrBadWindow
	}
	rows, ok := ms.Points[g.ID]
	if !ok {
		return model.MetricSummary{}, fmt.Errorf("%w: %s", ErrGroupNotFound, g.ID)
	}
	var scaleSum, retSum, convSum float64
	days := 0
	for _, p := range rows {
		if p.Date < w.Start || p.Date > w.End {
			continue
		}
		scaleSum += p.Scale
		retSum += p.Retention
		convSum += p.Conversion
		days++
	}
	if days == 0 {
		return model.MetricSummary{}, ErrEmptyWindow
	}
	return model.MetricSummary{
		GroupID: g.ID, GroupName: g.Name, Segment: g.Segment,
		StartDate: w.Start, EndDate: w.End, Days: days,
		AvgScale:    round2(scaleSum / float64(days)),
		Retention:   round4(retSum / float64(days)),
		Conversion:  round4(convSum / float64(days)),
		DataVersion: ms.DataVersion,
	}, nil
}

// BuildDiffs 计算三个指标上左群组相对右群组的差异。
func BuildDiffs(l, r model.MetricSummary) []model.Diff {
	return []model.Diff{
		diff("scale", l.AvgScale, r.AvgScale),
		diff("retention", l.Retention, r.Retention),
		diff("conversion", l.Conversion, r.Conversion),
	}
}

func diff(metric string, left, right float64) model.Diff {
	abs := round4(left - right)
	rel := 0.0
	if right != 0 {
		rel = round4((left - right) / right)
	}
	dir := "flat"
	if abs > 0 {
		dir = "left_higher"
	} else if abs < 0 {
		dir = "right_higher"
	}
	return model.Diff{Metric: metric, Left: left, Right: right,
		Absolute: abs, Relative: rel, Direction: dir}
}

// Evaluate 按优先级判定对比当前状态并给出漂移说明。
// 1) 手动不可比 2) 口径/时间窗导致的不可比 3) 回填/定义导致的历史失效 4) 当前可用。
func Evaluate(c *model.Comparison, groups map[string]model.Group, ms model.MetricStore) (string, []string) {
	if c.ManualIncomparable {
		notes := append([]string{}, c.DriftNotes...)
		note := "分析员手动标记不可比"
		if c.ManualReason != "" {
			note += "：" + c.ManualReason
		}
		return StatusIncomparable, mergeNotes(notes, note)
	}
	if c.WindowIncomparable {
		notes := append([]string{}, c.DriftNotes...)
		return StatusIncomparable, mergeNotes(notes,
			"时间窗曾被调整，与原始保存口径不一致，标记为不可比（需分析员显式确认）")
	}

	notes := driftNotes(c, groups, ms)
	hard := false
	for _, n := range notes {
		if n.kind == kindWindow || n.kind == kindCriteria || n.kind == kindSegment {
			hard = true
		}
	}
	texts := make([]string, 0, len(notes))
	for _, n := range notes {
		texts = append(texts, n.text)
	}
	switch {
	case hard:
		return StatusIncomparable, texts
	case len(notes) > 0:
		return StatusStale, texts
	default:
		return StatusCurrent, nil
	}
}

type noteKind int

const (
	kindWindow noteKind = iota
	kindCriteria
	kindSegment
	kindBackfill
)

type note struct {
	kind noteKind
	text string
}

func driftNotes(c *model.Comparison, groups map[string]model.Group, ms model.MetricStore) []note {
	var notes []note
	add := func(k noteKind, format string, args ...any) {
		notes = append(notes, note{k, fmt.Sprintf(format, args...)})
	}
	for _, snap := range []model.Snapshot{c.Left, c.Right} {
		g, ok := groups[snap.Group.ID]
		if !ok {
			add(kindCriteria, "群组 %s 已被删除，历史对比不可直接使用", snap.Group.Name)
			continue
		}
		if g.CriteriaHash != snap.CriteriaHash {
			add(kindCriteria, "群组 %s 的定义口径已变更（v%d → v%d），历史对比不可直接使用",
				g.Name, snap.Group.Version, g.Version)
		}
		if ms.DataVersion != snap.DataVersion {
			add(kindBackfill, "底层数据已回填，群组 %s 的快照基于旧数据版本 %d（当前 %d），历史数值需重算",
				g.Name, snap.DataVersion, ms.DataVersion)
		}
	}
	if c.Left.Group.Segment != c.Right.Group.Segment {
		add(kindSegment, "两个群组分组口径不同（%s vs %s），跨口径对比需谨慎",
			c.Left.Group.Segment, c.Right.Group.Segment)
	}
	liveWindow := model.Window{Start: c.Left.Summary.StartDate, End: c.Left.Summary.EndDate}
	if liveWindow != c.Window {
		add(kindWindow, "对比时间窗与快照聚合窗口不一致（保存 %s~%s，快照 %s~%s）",
			c.Window.Start, c.Window.End, liveWindow.Start, liveWindow.End)
	}
	return notes
}

func mergeNotes(existing []string, extra string) []string {
	for _, n := range existing {
		if n == extra {
			return existing
		}
	}
	out := append([]string{}, existing...)
	return append(out, extra)
}

func round2(v float64) float64 { return round(v, 100) }
func round4(v float64) float64 { return round(v, 10000) }
func round(v float64, scale float64) float64 {
	return float64(int64(v*scale+sign(v)*0.5)) / scale
}
func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// SortedDiffs 供测试与展示使用，保证指标顺序稳定。
func SortedDiffs(diffs []model.Diff) []model.Diff {
	out := append([]model.Diff{}, diffs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Metric < out[j].Metric })
	return out
}
