package engine

import (
	"testing"

	"groupcompare/internal/model"
	"groupcompare/internal/store"
)

func testFixture(t *testing.T) (map[string]model.Group, model.MetricStore) {
	t.Helper()
	st := seedTestState()
	return st.Groups, st.Metrics
}

// seedTestState 与 store 的种子结构保持一致，但这里独立构造以隔离测试。
func seedTestState() *model.PersistedState {
	g1 := model.Group{ID: "a", Name: "A", Segment: model.SegmentCity,
		Criteria: "city = A", CriteriaHash: store.CriteriaHash(model.SegmentCity, "city = A"), Version: 1}
	g2 := model.Group{ID: "b", Name: "B", Segment: model.SegmentCity,
		Criteria: "city = B", CriteriaHash: store.CriteriaHash(model.SegmentCity, "city = B"), Version: 1}
	rows := func(scale float64) []model.DailyPoint {
		out := make([]model.DailyPoint, 0, 3)
		for d := 1; d <= 3; d++ {
			out = append(out, model.DailyPoint{
				Date:  "2026-11-0" + string(rune('0'+d)),
				Scale: scale, Retention: 0.5, Conversion: 0.2,
			})
		}
		return out
	}
	return &model.PersistedState{
		Groups: map[string]model.Group{"a": g1, "b": g2},
		Metrics: model.MetricStore{
			Points:      map[string][]model.DailyPoint{"a": rows(1000), "b": rows(2000)},
			DataVersion: 1,
		},
		Comparisons: map[string]*model.Comparison{},
	}
}

func TestSummarizeAndDiff(t *testing.T) {
	groups, ms := testFixture(t)
	w := model.Window{Start: "2026-11-01", End: "2026-11-03"}
	la, err := Summarize(groups["a"], ms, w)
	if err != nil {
		t.Fatal(err)
	}
	rb, err := Summarize(groups["b"], ms, w)
	if err != nil {
		t.Fatal(err)
	}
	if la.AvgScale != 1000 || rb.AvgScale != 2000 {
		t.Fatalf("规模聚合错误: %v vs %v", la.AvgScale, rb.AvgScale)
	}
	diffs := BuildDiffs(la, rb)
	var scaleDiff model.Diff
	for _, d := range diffs {
		if d.Metric == "scale" {
			scaleDiff = d
		}
	}
	if scaleDiff.Direction != "right_higher" || scaleDiff.Absolute != -1000 {
		t.Fatalf("规模差异方向或数值错误: %+v", scaleDiff)
	}
	if scaleDiff.Relative != -0.5 {
		t.Fatalf("相对差异应为 -0.5，实际 %v", scaleDiff.Relative)
	}
}

func TestBackfillMarksStaleAndRecomputeKeepsHistory(t *testing.T) {
	st := seedTestState()
	w := model.Window{Start: "2026-11-01", End: "2026-11-03"}
	la, _ := Summarize(st.Groups["a"], st.Metrics, w)
	rb, _ := Summarize(st.Groups["b"], st.Metrics, w)
	c := &model.Comparison{
		ID: "c1", Title: "t", Window: w,
		Left:  model.Snapshot{Group: st.Groups["a"], Summary: la, CriteriaHash: st.Groups["a"].CriteriaHash, DataVersion: 1},
		Right: model.Snapshot{Group: st.Groups["b"], Summary: rb, CriteriaHash: st.Groups["b"].CriteriaHash, DataVersion: 1},
		Diffs: BuildDiffs(la, rb), Explanation: "旧解释", Status: StatusCurrent,
		CreatedAt: model.Now(), UpdatedAt: model.Now(),
	}

	// 数据回填：版本推进，历史对比应变为 stale（不可直接用）。
	st.Metrics.DataVersion = 2
	status, notes := Evaluate(c, st.Groups, st.Metrics)
	if status != StatusStale {
		t.Fatalf("回填后应为 stale，实际 %s", status)
	}
	if len(notes) == 0 {
		t.Fatal("应给出回填漂移说明")
	}

	// 同窗口重算：旧口径与旧解释进入历史，状态恢复 current。
	drift, err := Recompute(c, st.Groups, st.Metrics, model.Window{}, "回填重算")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.History) != 1 {
		t.Fatalf("应保留 1 条重算历史，实际 %d", len(c.History))
	}
	h := c.History[0]
	if h.OldExplan != "旧解释" || h.OldStatus != StatusCurrent {
		t.Fatalf("旧口径未完整保留: %+v", h)
	}
	if c.Left.DataVersion != 2 || c.Status != StatusCurrent {
		t.Fatalf("重算后应基于新版本且恢复 current，dv=%d status=%s drift=%v",
			c.Left.DataVersion, c.Status, drift)
	}
}

func TestWindowChangeMarksIncomparable(t *testing.T) {
	st := seedTestState()
	w := model.Window{Start: "2026-11-01", End: "2026-11-02"}
	la, _ := Summarize(st.Groups["a"], st.Metrics, w)
	rb, _ := Summarize(st.Groups["b"], st.Metrics, w)
	c := &model.Comparison{
		ID: "c2", Title: "t", Window: w,
		Left:  model.Snapshot{Group: st.Groups["a"], Summary: la, CriteriaHash: st.Groups["a"].CriteriaHash, DataVersion: 1},
		Right: model.Snapshot{Group: st.Groups["b"], Summary: rb, CriteriaHash: st.Groups["b"].CriteriaHash, DataVersion: 1},
		Diffs: BuildDiffs(la, rb), Status: StatusCurrent,
	}
	newWindow := model.Window{Start: "2026-11-02", End: "2026-11-03"}
	if _, err := Recompute(c, st.Groups, st.Metrics, newWindow, "时间窗调整"); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusIncomparable {
		t.Fatalf("时间窗变化后应为 incomparable，实际 %s", c.Status)
	}
	if c.Window != newWindow || len(c.History[0].DriftNotes) == 0 {
		t.Fatal("新窗口与漂移说明未正确记录")
	}
	// 即使数据没有其它漂移，窗口标记也应持续存在，不会自动恢复 current。
	status, _ := Evaluate(c, st.Groups, st.Metrics)
	if status != StatusIncomparable || !c.WindowIncomparable {
		t.Fatalf("窗口不可比标记应持久化，实际 status=%s flag=%v", status, c.WindowIncomparable)
	}
	// 分析员显式确认后才允许恢复。
	c.WindowIncomparable = false
	status, _ = Evaluate(c, st.Groups, st.Metrics)
	if status != StatusCurrent {
		t.Fatalf("显式确认窗口变化后应为 current，实际 %s", status)
	}
}

func TestCriteriaChangeMarksIncomparable(t *testing.T) {
	st := seedTestState()
	w := model.Window{Start: "2026-11-01", End: "2026-11-03"}
	la, _ := Summarize(st.Groups["a"], st.Metrics, w)
	rb, _ := Summarize(st.Groups["b"], st.Metrics, w)
	c := &model.Comparison{
		ID: "c3", Window: w,
		Left:  model.Snapshot{Group: st.Groups["a"], Summary: la, CriteriaHash: st.Groups["a"].CriteriaHash, DataVersion: 1},
		Right: model.Snapshot{Group: st.Groups["b"], Summary: rb, CriteriaHash: st.Groups["b"].CriteriaHash, DataVersion: 1},
		Diffs: BuildDiffs(la, rb), Status: StatusCurrent,
	}
	g := st.Groups["a"]
	g.Criteria = "city = Hangzhou"
	g.CriteriaHash = store.CriteriaHash(g.Segment, g.Criteria)
	g.Version = 2
	st.Groups["a"] = g

	status, _ := Evaluate(c, st.Groups, st.Metrics)
	if status != StatusIncomparable {
		t.Fatalf("口径定义变化后应为 incomparable，实际 %s", status)
	}

	// 手动标记优先级最高。
	c.ManualIncomparable = true
	c.ManualReason = "样本量不足"
	status, notes := Evaluate(c, st.Groups, st.Metrics)
	if status != StatusIncomparable || len(notes) == 0 {
		t.Fatalf("手动标记应保持不可比并附带原因: %s %v", status, notes)
	}
}
