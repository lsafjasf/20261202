package engine

import (
	"fmt"

	"groupcompare/internal/model"
)

// Recompute 用当前群组定义与数据重新计算对比。
// newWindow 为空表示沿用保存时的时间窗；无论结果如何，旧口径与差异说明都会保留在 History。
func Recompute(c *model.Comparison, groups map[string]model.Group, ms model.MetricStore, newWindow model.Window, reason string) ([]string, error) {
	oldWindow := c.Window
	windowChanged := newWindow != (model.Window{}) && newWindow != oldWindow
	if newWindow == (model.Window{}) {
		newWindow = oldWindow
	}

	lg, ok1 := groups[c.Left.Group.ID]
	rg, ok2 := groups[c.Right.Group.ID]
	if !ok1 || !ok2 {
		return nil, ErrGroupNotFound
	}

	ls, err := Summarize(lg, ms, newWindow)
	if err != nil {
		return nil, err
	}
	rs, err := Summarize(rg, ms, newWindow)
	if err != nil {
		return nil, err
	}

	entry := model.RecomputeEntry{
		At:        model.Now(),
		Reason:    reason,
		OldStatus: c.Status,
		OldDiffs:  append([]model.Diff{}, c.Diffs...),
		OldSummary: fmt.Sprintf("%s(口径=%s,条件=%s,v%d) vs %s(口径=%s,条件=%s,v%d)",
			c.Left.Group.Name, c.Left.Group.Segment, c.Left.Group.Criteria, c.Left.Group.Version,
			c.Right.Group.Name, c.Right.Group.Segment, c.Right.Group.Criteria, c.Right.Group.Version),
		OldExplan: c.Explanation,
		OldWindow: oldWindow,
		NewWindow: newWindow,
	}

	c.Left = model.Snapshot{Group: lg, Summary: ls, CriteriaHash: lg.CriteriaHash, DataVersion: ms.DataVersion}
	c.Right = model.Snapshot{Group: rg, Summary: rs, CriteriaHash: rg.CriteriaHash, DataVersion: ms.DataVersion}
	c.Window = newWindow
	c.Diffs = BuildDiffs(ls, rs)

	var drift []string
	if windowChanged {
		c.WindowIncomparable = true
		drift = append(drift, fmt.Sprintf("时间窗由 %s~%s 改为 %s~%s，口径不一致，标记为不可比",
			oldWindow.Start, oldWindow.End, newWindow.Start, newWindow.End))
	}
	if lg.Segment != rg.Segment {
		drift = append(drift, fmt.Sprintf("两个群组分组口径不同（%s vs %s），标记为不可比", lg.Segment, rg.Segment))
	}

	// 先跑通用漂移检测，回填与定义变化会产生 stale 级说明。
	status, notes := Evaluate(c, groups, ms)
	drift = append(drift, notes...)
	if windowChanged || lg.Segment != rg.Segment {
		status = StatusIncomparable
	}
	entry.NewStatus = status
	entry.DriftNotes = append([]string{}, drift...)
	c.History = append(c.History, entry)
	c.DriftNotes = drift
	c.Status = status
	c.UpdatedAt = model.Now()
	return drift, nil
}

// RefreshStatus 不重算数值，仅依据当前定义与数据版本刷新状态。
func RefreshStatus(c *model.Comparison, groups map[string]model.Group, ms model.MetricStore) {
	status, notes := Evaluate(c, groups, ms)
	c.Status = status
	c.DriftNotes = notes
	c.UpdatedAt = model.Now()
}
