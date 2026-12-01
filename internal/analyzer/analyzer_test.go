package analyzer

import (
	"testing"

	"metriccaliber/internal/model"
)

func sampleOld() model.MetricVersion {
	return model.MetricVersion{
		Version:    1,
		Formula:    "paid_orders / visit_uv",
		Scope:      "全站流量，含取消订单",
		TimeWindow: "自然周（周一至周日）",
		Owner:      "李强",
	}
}

func TestBuildDiffsMarksChangedFields(t *testing.T) {
	old := sampleOld()
	draft := model.MetricDraft{
		Formula:    "paid_orders_valid / visit_uv",
		Scope:      "全站流量，剔除取消订单",
		TimeWindow: old.TimeWindow,
		Owner:      old.Owner,
	}
	diffs := BuildDiffs(old, draft)
	changed := map[string]bool{}
	for _, d := range diffs {
		changed[d.Field] = d.Changed
	}
	if !changed["formula"] || !changed["scope"] {
		t.Fatalf("公式与范围应被标记为变化，实际: %#v", changed)
	}
	if changed["timeWindow"] || changed["owner"] {
		t.Fatalf("未改动字段不应标记变化，实际: %#v", changed)
	}
}

func TestTokenDiffDetectsAddedAndRemoved(t *testing.T) {
	added, removed := TokenDiff(
		"COUNT(DISTINCT user_id) WHERE event='login'",
		"COUNT(DISTINCT user_id) WHERE event IN ('login','app_open')",
	)
	wantAdded := map[string]bool{"IN": true, "'app_open'": true}
	for _, tok := range added {
		if !wantAdded[tok] {
			t.Errorf("未预期的新增词元: %s", tok)
		}
	}
	if len(added) != len(wantAdded) {
		t.Errorf("新增词元数量不符: got %v want %v", added, wantAdded)
	}
	if len(removed) != 0 {
		t.Errorf("不应有移除词元，实际: %v", removed)
	}
}

func TestComputeBackfillPicksWidestDriver(t *testing.T) {
	diffs := []model.FieldDiff{
		{Kind: model.KindFormula, Changed: true},
		{Kind: model.KindTimeWindow, Changed: true},
	}
	bf := ComputeBackfill(diffs, "2027-01-01")
	if bf == nil {
		t.Fatal("应生成补数时间段")
	}
	if bf.Driver != model.KindTimeWindow {
		t.Fatalf("时间窗变化应优先，实际 driver=%s", bf.Driver)
	}
	if bf.Start != "2026-01-01" || bf.End != "2026-12-31" {
		t.Fatalf("12 个月回溯区间错误: %s ~ %s", bf.Start, bf.End)
	}
}

func TestComputeBackfillRespectsExclusion(t *testing.T) {
	diffs := []model.FieldDiff{
		{Kind: model.KindTimeWindow, Changed: true, Excluded: true},
		{Kind: model.KindFormula, Changed: true},
	}
	bf := ComputeBackfill(diffs, "2027-01-01")
	if bf == nil || bf.Driver != model.KindFormula {
		t.Fatalf("排除时间窗后应由公式驱动，实际: %+v", bf)
	}
	if bf.Start != "2026-07-01" || bf.End != "2026-12-31" {
		t.Fatalf("6 个月回溯区间错误: %s ~ %s", bf.Start, bf.End)
	}
}

func TestComputeBackfillNilWhenAllExcluded(t *testing.T) {
	diffs := []model.FieldDiff{
		{Kind: model.KindFormula, Changed: true, Excluded: true},
		{Kind: model.KindScope, Changed: false},
	}
	if bf := ComputeBackfill(diffs, "2027-01-01"); bf != nil {
		t.Fatalf("全部排除后不应有补数区间，实际: %+v", bf)
	}
}

func TestBuildImpactsPropagationAndSnapshot(t *testing.T) {
	assets := []*model.Asset{
		{ID: "C-1", Type: model.AssetChart, Owner: "甲", Published: true,
			MetricRefs: []string{"M-1"}, SnapshotVersion: map[string]int{"M-1": 1}},
		{ID: "R-1", Type: model.AssetReport, Owner: "乙", Published: false,
			MetricRefs: []string{"M-1", "M-2"}},
		{ID: "A-1", Type: model.AssetAutomation, Owner: "丙", Published: false,
			MetricRefs: []string{"M-9"}},
	}
	diffs := []model.FieldDiff{{Kind: model.KindScope, Changed: true}}
	impacts := BuildImpacts(assets, "M-1", diffs, "2027-01-01")
	if len(impacts) != 2 {
		t.Fatalf("仅引用 M-1 的两个产物应受影响，实际 %d 个", len(impacts))
	}
	if impacts[0].AssetType != model.AssetChart || impacts[1].AssetType != model.AssetReport {
		t.Fatalf("传播顺序应为 图表->报表->自动化，实际: %s, %s",
			impacts[0].AssetType, impacts[1].AssetType)
	}
	published := impacts[0]
	if !published.Published || published.SnapshotVer != 1 {
		t.Fatalf("已发布产物必须保留旧口径快照 v1，实际: %+v", published)
	}
	if impacts[1].Backfill == nil || published.Backfill == nil {
		t.Fatal("两类产物都应给出补数时间段")
	}
}

func TestMockExplainCoversEachChangedKind(t *testing.T) {
	old := sampleOld()
	draft := model.MetricDraft{
		Formula:    "paid_orders_valid / visit_uv",
		Scope:      "全站流量，剔除取消订单",
		TimeWindow: "自然日",
		Owner:      old.Owner,
	}
	diffs := BuildDiffs(old, draft)
	got := MockExplain("订单转化率", old, draft, diffs)
	if len(got) != 3 {
		t.Fatalf("三个实质变化字段各应产出一条解释，实际 %d 条: %v", len(got), got)
	}
}
