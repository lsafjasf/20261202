package analyzer

import (
	"strconv"
	"time"

	"metriccaliber/internal/model"
)

// 日期格式统一使用 ISO 日期，便于前端直接展示。
const dateLayout = "2006-01-02"

// 变化类型到补数优先级与说明的映射：时间窗变化影响面最大。
var backfillMonths = map[string]int{
	model.KindTimeWindow: 12,
	model.KindFormula:    6,
	model.KindScope:      6,
}

var driverLabel = map[string]string{
	model.KindFormula:    "计算公式变化",
	model.KindScope:      "统计范围变化",
	model.KindTimeWindow: "时间窗变化",
}

// activeKinds 返回未被误报排除、且真实发生变化的口径字段类型。
func activeKinds(diffs []model.FieldDiff) []string {
	kinds := make([]string, 0, 3)
	for _, d := range diffs {
		if d.Changed && !d.Excluded {
			if _, ok := backfillMonths[d.Kind]; ok {
				kinds = append(kinds, d.Kind)
			}
		}
	}
	return kinds
}

// ComputeBackfill 根据有效变化与生效日期推导需要补数的时间段。
// 规则为本地 mock 模型内置策略：取影响面最大的变化类型，
// 时间窗变化回溯 12 个月，公式/范围变化回溯 6 个月，截止到生效日前一天。
func ComputeBackfill(diffs []model.FieldDiff, effectiveAt string) *model.BackfillRange {
	kinds := activeKinds(diffs)
	if len(kinds) == 0 {
		return nil
	}
	effective, err := time.Parse(dateLayout, effectiveAt)
	if err != nil {
		effective = time.Now()
	}
	driver := kinds[0]
	for _, k := range kinds {
		if backfillMonths[k] > backfillMonths[driver] {
			driver = k
		}
	}
	months := backfillMonths[driver]
	end := effective.AddDate(0, 0, -1)
	start := effective.AddDate(0, -months, 0)
	return &model.BackfillRange{
		Start:  start.Format(dateLayout),
		End:    end.Format(dateLayout),
		Driver: driver,
		Reason: driverLabel[driver] + "，需按新口径重算近 " +
			strconv.Itoa(months) + " 个月历史数据（截至生效日前一天）",
	}
}
