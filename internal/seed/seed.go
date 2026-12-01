// Package seed builds the deterministic offline demo workspace: one metric
// with a full day of 30-minute observations, two detected anomalies,
// dimensional breakdowns, operational events and historical windows.
package seed

import (
	"fmt"
	"math"
	"time"

	"anomalyexplainer/internal/model"
)

// CST is the fixed demo timezone (Asia/Shanghai, UTC+8).
var CST = time.FixedZone("CST", 8*60*60)

const rfc3339 = "2006-01-02T15:04:05-07:00"

func ts(year int, month time.Month, day, hour, minute int) string {
	return time.Date(year, month, day, hour, minute, 0, 0, CST).Format(rfc3339)
}

// BuildRaw returns the seeded state BEFORE the mock model runs. The mock
// fills Similar intervals and Cause explanations from this raw data.
func BuildRaw() *model.State {
	metric := buildPaySuccessMetric()
	evening := buildEveningAnomaly(&metric)
	noon := buildNoonAnomaly(&metric)
	st := &model.State{
		SchemaVersion:  model.SchemaVersion,
		DataVersion:    1,
		DataUpdatedAt:  ts(2026, time.December, 1, 21, 30),
		Analyst:        "林岚",
		Metrics:        []model.Metric{metric},
		Events:         buildEvents(),
		HistoryWindows: buildHistoryWindows(),
		Anomalies:      []model.Anomaly{evening, noon},
		Backfills:      []model.BackfillRecord{},
	}
	st.Seq = 2
	st.Audit = []model.AuditEntry{
		{
			Seq: 1, At: ts(2026, time.December, 1, 20, 6),
			Action: "anomaly.detected", TargetType: "anomaly", TargetID: "an_20261201_evening",
			Actor:   "system",
			Summary: fmt.Sprintf("检测到晚高峰支付成功率异常下跌（20:00 最低点 %.1f%%，基线 %.1f%%）", evening.DetectedActualValue, metric.Baseline),
		},
		{
			Seq: 2, At: ts(2026, time.December, 1, 11, 35),
			Action: "anomaly.detected", TargetType: "anomaly", TargetID: "an_20261201_noon",
			Actor:   "system",
			Summary: fmt.Sprintf("检测到午间支付成功率小幅下跌（11:30 最低点 %.1f%%）", noon.DetectedActualValue),
		},
	}
	return st
}

// buildPaySuccessMetric generates 2026-12-01 00:00 .. 2026-12-02 00:00
// at 30-minute granularity (49 points) with two injected dips.
func buildPaySuccessMetric() model.Metric {
	const baseline = 98.6
	// index -> dip in percentage points below baseline. Index i is
	// 00:00 + i*30min, so index 40 is 20:00 and index 23 is 11:30.
	eveningDip := map[int]float64{
		38: 1.8, 39: 5.6, 40: 7.4, 41: 6.1, 42: 3.2, 43: 0.9,
	}
	noonDip := map[int]float64{
		22: 0.8, 23: 2.6, 24: 1.1,
	}
	anomalyIndexes := map[int]bool{}
	for i := range eveningDip {
		anomalyIndexes[i] = true
	}
	for i := range noonDip {
		anomalyIndexes[i] = true
	}

	start := time.Date(2026, time.December, 1, 0, 0, 0, 0, CST)
	points := make([]model.Point, 0, 49)
	for i := 0; i <= 48; i++ {
		t := start.Add(time.Duration(i) * 30 * time.Minute)
		wobble := 0.12*math.Sin(float64(i)*1.7) + 0.08*math.Cos(float64(i)*0.9)
		v := baseline + wobble
		if d, ok := eveningDip[i]; ok {
			v -= d
		}
		if d, ok := noonDip[i]; ok {
			v -= d
		}
		points = append(points, model.Point{
			T:       t.Format(rfc3339),
			V:       round1(v),
			Anomaly: anomalyIndexes[i],
		})
	}
	return model.Metric{
		ID: "m_pay_success", Name: "支付成功率", Unit: "%",
		Baseline: baseline, Direction: "down_bad", Series: points,
	}
}

// PointAt returns the series point at the given RFC3339 time for metric m.
func PointAt(m *model.Metric, at string) *model.Point {
	for i := range m.Series {
		if m.Series[i].T == at {
			return &m.Series[i]
		}
	}
	return nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
