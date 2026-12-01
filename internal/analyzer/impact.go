package analyzer

import (
	"sort"

	"metriccaliber/internal/model"
)

var assetTypeLabel = map[string]string{
	model.AssetChart:      "图表",
	model.AssetReport:     "报表",
	model.AssetAutomation: "自动化任务",
}

// AssetTypeLabel 返回资产类型的中文展示名。
func AssetTypeLabel(t string) string {
	if label, ok := assetTypeLabel[t]; ok {
		return label
	}
	return t
}

// BuildImpacts 沿 图表 -> 报表 -> 自动化任务 传播指标变更。
// 已发布产物保留发布时的旧口径快照版本号，仅提示需要重新发布；
// 未发布产物直接跟随新口径并给出补数时间段。
func BuildImpacts(assets []*model.Asset, metricID string, diffs []model.FieldDiff, effectiveAt string) []model.ImpactItem {
	backfill := ComputeBackfill(diffs, effectiveAt)
	impacts := make([]model.ImpactItem, 0)
	for _, a := range assets {
		if !containsRef(a.MetricRefs, metricID) {
			continue
		}
		item := model.ImpactItem{
			AssetID:    a.ID,
			AssetName:  a.Name,
			AssetType:  a.Type,
			Owner:      a.Owner,
			Path:       a.Path,
			MetricRefs: append([]string(nil), a.MetricRefs...),
			Published:  a.Published,
		}
		if a.Published {
			item.SnapshotVer = a.SnapshotVersion[metricID]
		}
		// 仅未发布产物需要立即补数；已发布产物保留旧快照，重新发布时再补。
		if !a.Published && backfill != nil {
			bf := *backfill
			item.Backfill = &bf
		}
		if a.Published && backfill != nil {
			bf := *backfill
			bf.Reason = "重新发布前需按新口径补数：" + bf.Reason
			item.Backfill = &bf
		}
		impacts = append(impacts, item)
	}
	sortImpacts(impacts)
	return impacts
}

func sortImpacts(items []model.ImpactItem) {
	rank := map[string]int{
		model.AssetChart: 0, model.AssetReport: 1, model.AssetAutomation: 2,
	}
	sort.SliceStable(items, func(i, j int) bool {
		if rank[items[i].AssetType] != rank[items[j].AssetType] {
			return rank[items[i].AssetType] < rank[items[j].AssetType]
		}
		return items[i].AssetID < items[j].AssetID
	})
}

func containsRef(refs []string, metricID string) bool {
	for _, r := range refs {
		if r == metricID {
			return true
		}
	}
	return false
}
