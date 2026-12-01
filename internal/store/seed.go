package store

import (
	"math"

	"groupcompare/internal/model"
)

// seedState 构造首次启动时的演示数据：三个不同口径的群组，30 天指标。
func seedState() *model.PersistedState {
	groups := []model.Group{
		{ID: "g_beijing", Name: "北京用户", Segment: model.SegmentCity, Criteria: "city = Beijing"},
		{ID: "g_shanghai", Name: "上海用户", Segment: model.SegmentCity, Criteria: "city = Shanghai"},
		{ID: "g_paid", Name: "付费渠道用户", Segment: model.SegmentChannel, Criteria: "channel = paid_ads"},
	}
	gm := map[string]model.Group{}
	now := model.Now()
	for i := range groups {
		g := groups[i]
		g.CriteriaHash = CriteriaHash(g.Segment, g.Criteria)
		g.CreatedAt, g.UpdatedAt, g.Version = now, now, 1
		gm[g.ID] = g
	}

	points := map[string][]model.DailyPoint{}
	// 三个群组使用不同基线，保证差异有方向性且可复现。
	base := map[string][3]float64{
		"g_beijing":  {12000, 0.62, 0.18},
		"g_shanghai": {15000, 0.58, 0.21},
		"g_paid":     {8000, 0.47, 0.27},
	}
	for id, b := range base {
		rows := make([]model.DailyPoint, 0, 30)
		for d := 1; d <= 30; d++ {
			wave := math.Sin(float64(d) / 3.0)
			rows = append(rows, model.DailyPoint{
				Date:       dayLabel(d),
				Scale:      math.Round(b[0] * (1 + 0.05*wave)),
				Retention:  round4(b[1] + 0.02*wave),
				Conversion: round4(b[2] + 0.01*math.Cos(float64(d)/4.0)),
			})
		}
		points[id] = rows
	}

	return &model.PersistedState{
		Groups: gm,
		Metrics: model.MetricStore{
			Points:       points,
			DataVersion:  1,
			LastBackfill: "",
			UpdatedAt:    now,
		},
		Comparisons: map[string]*model.Comparison{},
		Seq:         0,
	}
}

func dayLabel(d int) string {
	// 演示数据固定在 2026-11，避免随运行日期漂移。
	return "2026-11-" + twoDigit(d)
}

func twoDigit(d int) string {
	if d < 10 {
		return "0" + string(rune('0'+d))
	}
	// 10..30
	tens := d / 10
	ones := d % 10
	return string(rune('0'+tens)) + string(rune('0'+ones))
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
