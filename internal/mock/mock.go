// Package mock implements the deterministic local mock "model". It turns
// raw metric/dimension/event/history data into structured anomaly
// explanations (related dimensions are collected data; the model ranks
// similar intervals and assembles candidate causes with evidence).
//
// The rule engine is intentionally deterministic and offline; a real model
// client can replace Model via the same Analyze/Reverify entry points.
package mock

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"anomalyexplainer/internal/model"
)

const (
	modelName = model.ModelName
	buckets   = 8
)

// Model is the local mock model. No external services are contacted.
type Model struct{}

// New creates the mock model.
func New() *Model { return &Model{} }

// Name returns the model identifier reported by the health endpoint.
func (m *Model) Name() string { return modelName }

// CallRecord is the telemetry for one model invocation.
type CallRecord struct {
	Op        string
	Prompt    string
	Output    string
	TokensIn  int
	TokensOut int
	LatencyMS int64
}

// AnalyzeAll runs the mock analysis for every anomaly in the state.
func (m *Model) AnalyzeAll(st *model.State) []CallRecord {
	records := make([]CallRecord, 0, len(st.Anomalies))
	for i := range st.Anomalies {
		records = append(records, m.AnalyzeAnomaly(st, &st.Anomalies[i]))
	}
	return records
}

// AnalyzeAnomaly fills Similar and Causes for one anomaly.
func (m *Model) AnalyzeAnomaly(st *model.State, a *model.Anomaly) CallRecord {
	start := time.Now()
	metric := metricByID(st, a.MetricID)

	prompt := m.buildPrompt(st, a, metric)

	similar := m.matchSimilar(st, a, metric)
	a.Similar = similar

	causes := m.buildCauses(st, a, metric, similar)
	a.Causes = causes

	now := time.Now().Format(time.RFC3339)
	a.AnalysisModel = modelName
	a.AnalysisAt = now
	a.UpdatedAt = now

	outBytes, _ := json.Marshal(map[string]any{
		"model":          modelName,
		"anomalyId":      a.ID,
		"similarCount":   len(similar),
		"causeCount":     len(causes),
		"causes":         causeSummary(causes),
		"recommendation": "优先核对置信度最高且证据完整的原因；人工确认/排除后保存结论。",
	})
	output := string(outBytes)

	return CallRecord{
		Op:        "analyze",
		Prompt:    prompt,
		Output:    output,
		TokensIn:  utf8.RuneCountInString(prompt),
		TokensOut: utf8.RuneCountInString(output),
		LatencyMS: maxInt64(1, time.Since(start).Milliseconds()),
	}
}

func (m *Model) buildPrompt(st *model.State, a *model.Anomaly, metric *model.Metric) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[mock-model:%s] 任务：解释指标异常 %s（%s，窗口 %s ~ %s，异常点 %s）\n",
		modelName, a.ID, a.Title, a.Start, a.End, a.PointTime)
	if metric != nil {
		fmt.Fprintf(&b, "指标：%s（单位 %s，基线 %.2f）；异常点读数 %.2f，检测值 %.2f\n",
			metric.Name, metric.Unit, metric.Baseline, a.ActualValue, a.DetectedActualValue)
	}
	fmt.Fprintf(&b, "相关维度分组：%d 组；", len(a.Dimensions))
	top := topSlices(a, 6)
	for _, s := range top {
		fmt.Fprintf(&b, " %s/%s=%.1f(Δ%.1f)", s.dim.Label, s.slice.Name, s.slice.Value, s.slice.Delta)
	}
	b.WriteString("\n窗口重叠事件：")
	for _, ev := range overlappingEvents(st, a) {
		fmt.Fprintf(&b, "[%s]%s(%s) ", ev.Type, ev.ID, ev.Title)
	}
	fmt.Fprintf(&b, "\n历史区间候选：%d 个；要求输出相似区间排序、候选原因与逐条证据。\n", len(st.HistoryWindows))
	return b.String()
}

type rankedSlice struct {
	dim   model.Dimension
	slice model.DimensionSlice
}

func topSlices(a *model.Anomaly, n int) []rankedSlice {
	var out []rankedSlice
	for _, d := range a.Dimensions {
		for _, s := range d.Slices {
			if s.Anomalous {
				out = append(out, rankedSlice{dim: d, slice: s})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return math.Abs(out[i].slice.Delta) > math.Abs(out[j].slice.Delta)
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// windowProfile samples the anomaly window into buckets normalized as
// baseline-minus-value drops in metric units.
func windowProfile(metric *model.Metric, a *model.Anomaly, n int) []float64 {
	profiles := make([]float64, n)
	if metric == nil {
		return profiles
	}
	start, err1 := time.Parse(time.RFC3339, a.Start)
	end, err2 := time.Parse(time.RFC3339, a.End)
	if err1 != nil || err2 != nil || !end.After(start) {
		return profiles
	}
	width := end.Sub(start) / time.Duration(n)
	for b := 0; b < n; b++ {
		center := start.Add(width*time.Duration(b) + width/2)
		v := interpolateSeries(metric.Series, center)
		profiles[b] = math.Max(0, metric.Baseline-v)
	}
	return profiles
}

func interpolateSeries(points []model.Point, at time.Time) float64 {
	if len(points) == 0 {
		return 0
	}
	ts := make([]time.Time, len(points))
	for i, p := range points {
		t, err := time.Parse(time.RFC3339, p.T)
		if err != nil {
			return points[i].V
		}
		ts[i] = t
	}
	if !at.After(ts[0]) {
		return points[0].V
	}
	if !at.Before(ts[len(ts)-1]) {
		return points[len(points)-1].V
	}
	for i := 0; i < len(points)-1; i++ {
		if !at.Before(ts[i]) && !at.After(ts[i+1]) {
			span := ts[i+1].Sub(ts[i]).Seconds()
			if span == 0 {
				return points[i].V
			}
			frac := at.Sub(ts[i]).Seconds() / span
			return points[i].V + (points[i+1].V-points[i].V)*frac
		}
	}
	return points[len(points)-1].V
}

func cosine(x, y []float64) float64 {
	var dot, nx, ny float64
	for i := range x {
		dot += x[i] * y[i]
		nx += x[i] * x[i]
		ny += y[i] * y[i]
	}
	if nx == 0 || ny == 0 {
		return 0
	}
	return dot / (math.Sqrt(nx) * math.Sqrt(ny))
}

func mean(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	var sum float64
	for _, v := range x {
		sum += v
	}
	return sum / float64(len(x))
}

func (m *Model) matchSimilar(st *model.State, a *model.Anomaly, metric *model.Metric) []model.SimilarInterval {
	cur := windowProfile(metric, a, buckets)
	curPeak := 0.0
	for _, v := range cur {
		curPeak = math.Max(curPeak, v)
	}
	winStart, _ := time.Parse(time.RFC3339, a.Start)
	winEnd, _ := time.Parse(time.RFC3339, a.End)
	curDuration := int(winEnd.Sub(winStart).Minutes())

	out := make([]model.SimilarInterval, 0)
	for _, h := range st.HistoryWindows {
		if h.MetricID != a.MetricID {
			continue
		}
		cos := cosine(cur, h.Profile)
		histMean := mean(h.Profile)
		curMean := mean(cur)
		magDen := math.Max(curMean, histMean)
		magScore := 1.0
		if magDen > 1e-9 {
			magScore = 1 - math.Min(1, math.Abs(curMean-histMean)/magDen)
		}
		durDen := math.Max(float64(curDuration), float64(h.DurationMin))
		durScore := 1 - math.Min(1, math.Abs(float64(curDuration-h.DurationMin))/durDen)
		score := 0.75*cos + 0.15*magScore + 0.10*durScore
		score = math.Round(score*1000) / 1000
		if score < 0.45 {
			continue
		}
		histPeak := 0.0
		for _, v := range h.Profile {
			histPeak = math.Max(histPeak, v)
		}
		reasons := []string{
			fmt.Sprintf("异常波形余弦相似度 %.2f（8 段跌幅轮廓）", cos),
			fmt.Sprintf("峰值跌幅量级接近：本次 %.1fpp vs 历史 %.1fpp", curPeak, histPeak),
		}
		if durScore > 0.7 {
			reasons = append(reasons, fmt.Sprintf("持续时长接近：本次约 %d 分钟 vs 历史 %d 分钟", curDuration, h.DurationMin))
		}
		out = append(out, model.SimilarInterval{
			HistoryWindow: h, Score: score, Reasons: reasons,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

func overlappingEvents(st *model.State, a *model.Anomaly) []model.Event {
	as, err1 := time.Parse(time.RFC3339, a.Start)
	ae, err2 := time.Parse(time.RFC3339, a.End)
	if err1 != nil || err2 != nil {
		return nil
	}
	var out []model.Event
	for _, ev := range st.Events {
		es, errS := time.Parse(time.RFC3339, ev.Start)
		ee := es
		if ev.End != "" {
			if t, err := time.Parse(time.RFC3339, ev.End); err == nil {
				ee = t
			}
		}
		if errS != nil {
			continue
		}
		if !ee.Before(as) && !es.After(ae) {
			out = append(out, ev)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

func metricByID(st *model.State, id string) *model.Metric {
	for i := range st.Metrics {
		if st.Metrics[i].ID == id {
			return &st.Metrics[i]
		}
	}
	return nil
}

func causeSummary(causes []model.Cause) []map[string]any {
	out := make([]map[string]any, 0, len(causes))
	for _, c := range causes {
		out = append(out, map[string]any{
			"id": c.ID, "title": c.Title, "category": c.Category,
			"confidence": c.Confidence, "evidence": len(c.Evidence),
		})
	}
	return out
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
