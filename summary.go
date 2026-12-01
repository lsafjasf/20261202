package main

import (
	"fmt"
	"sort"
	"time"
)

// MetricSpec 指标口径定义。
type MetricSpec struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Unit           string `json:"unit"`
	HigherIsBetter bool   `json:"higherIsBetter"`
	Version        int    `json:"version"` // 该指标的口径版本
}

// MetricsFile 指标口径文件，SpecVersion 为整体口径版本。
type MetricsFile struct {
	SpecVersion int          `json:"specVersion"`
	Metrics     []MetricSpec `json:"metrics"`
}

// WeekPoint 单周数据点。
type WeekPoint struct {
	Week   string             `json:"week"` // 如 2026-W48
	Start  string             `json:"start"`
	End    string             `json:"end"`
	Values map[string]float64 `json:"values"`
}

// DataFile 周度数据快照文件。
type DataFile struct {
	DataVersion int         `json:"dataVersion"`
	Weeks       []WeekPoint `json:"weeks"`
}

func (d *DataFile) week(week string) *WeekPoint {
	for i := range d.Weeks {
		if d.Weeks[i].Week == week {
			return &d.Weeks[i]
		}
	}
	return nil
}

// Section 摘要中单个指标的段落。
type Section struct {
	MetricID    string  `json:"metricId"`
	Name        string  `json:"name"`
	Unit        string  `json:"unit"`
	Trend       string  `json:"trend"` // up / down / flat
	This        float64 `json:"this"`
	Last        float64 `json:"last"`
	ChangePct   float64 `json:"changePct"`
	Analysis    string  `json:"analysis"`
	SpecVersion int     `json:"specVersion"` // 生成时该指标的口径版本
	DataVersion int     `json:"dataVersion"` // 生成时的数据快照版本
	Stale       bool    `json:"stale"`       // 口径或数据版本已变化 → 过期
	Edited      bool    `json:"edited"`      // 用户手工编辑过
}

// Summary 周度经营指标摘要。
type Summary struct {
	ID          string    `json:"id"`
	ThisWeek    string    `json:"thisWeek"`
	LastWeek    string    `json:"lastWeek"`
	Period      string    `json:"period"` // 周期展示文案
	SpecVersion int       `json:"specVersion"`
	DataVersion int       `json:"dataVersion"`
	Sections    []Section `json:"sections"`
	Stale       bool      `json:"stale"`  // 口径或数据版本变化 → 摘要过期
	Notice      string    `json:"notice"` // 最近一次重算失败等提示
	UpdatedAt   string    `json:"updatedAt"`
}

const flatThresholdPct = 1.0 // 涨跌幅绝对值 <= 1% 视为持平

func trendOf(changePct float64) string {
	switch {
	case changePct > flatThresholdPct:
		return "up"
	case changePct < -flatThresholdPct:
		return "down"
	default:
		return "flat"
	}
}

func periodOf(this, last *WeekPoint) string {
	return fmt.Sprintf("本周 %s（%s ~ %s）对比上周 %s（%s ~ %s）",
		this.Week, this.Start, this.End, last.Week, last.Start, last.End)
}

// buildSection 用 mock 模型为单个指标生成段落。
func buildSection(spec MetricSpec, this, last *WeekPoint, dataVersion int) (Section, error) {
	thisV, ok1 := this.Values[spec.ID]
	lastV, ok2 := last.Values[spec.ID]
	if !ok1 || !ok2 {
		return Section{}, fmt.Errorf("指标 %s 在数据快照 v%d 中缺少周数据", spec.Name, dataVersion)
	}
	var changePct float64
	if lastV != 0 {
		changePct = (thisV - lastV) / lastV * 100
	}
	analysis, err := mockAnalyze(spec, thisV, lastV, changePct)
	if err != nil {
		return Section{}, err
	}
	return Section{
		MetricID:    spec.ID,
		Name:        spec.Name,
		Unit:        spec.Unit,
		Trend:       trendOf(changePct),
		This:        thisV,
		Last:        lastV,
		ChangePct:   round1(changePct),
		Analysis:    analysis,
		SpecVersion: spec.Version,
		DataVersion: dataVersion,
	}, nil
}

func round1(f float64) float64 {
	if f >= 0 {
		return float64(int(f*10+0.5)) / 10
	}
	return float64(int(f*10-0.5)) / 10
}

// GenerateSummary 全量生成新摘要。
func GenerateSummary(specs *MetricsFile, data *DataFile, thisWeek, lastWeek string) (*Summary, error) {
	this := data.week(thisWeek)
	last := data.week(lastWeek)
	if this == nil || last == nil {
		return nil, fmt.Errorf("数据快照 v%d 中找不到所选周次", data.DataVersion)
	}
	sum := &Summary{
		ID:          fmt.Sprintf("sum-%d", time.Now().UnixNano()),
		ThisWeek:    thisWeek,
		LastWeek:    lastWeek,
		Period:      periodOf(this, last),
		SpecVersion: specs.SpecVersion,
		DataVersion: data.DataVersion,
		UpdatedAt:   time.Now().Format(time.RFC3339),
	}
	for _, spec := range specs.Metrics {
		sec, err := buildSection(spec, this, last, data.DataVersion)
		if err != nil {
			return nil, err
		}
		sum.Sections = append(sum.Sections, sec)
	}
	sortSections(sum.Sections)
	return sum, nil
}

// sortSections 按变化幅度降序排列，便于前端找出变化最大项。
func sortSections(sections []Section) {
	sort.SliceStable(sections, func(i, j int) bool {
		ai, aj := sections[i].ChangePct, sections[j].ChangePct
		if ai < 0 {
			ai = -ai
		}
		if aj < 0 {
			aj = -aj
		}
		return ai > aj
	})
}

// RefreshStale 根据当前口径/数据版本刷新摘要与段落的过期标记。
func RefreshStale(sum *Summary, specs *MetricsFile, data *DataFile) {
	sum.Stale = sum.SpecVersion != specs.SpecVersion || sum.DataVersion != data.DataVersion
	specVer := map[string]int{}
	for _, m := range specs.Metrics {
		specVer[m.ID] = m.Version
	}
	for i := range sum.Sections {
		sec := &sum.Sections[i]
		sec.Stale = sec.DataVersion != data.DataVersion || specVer[sec.MetricID] != sec.SpecVersion
	}
}

// RecomputeAffected 只重算受影响（口径或数据快照变化）的段落，保留其余段落的旧分析结论。
// 返回重算的段落数；若模型失败，保留旧段落并在摘要上记录提示。
func RecomputeAffected(sum *Summary, specs *MetricsFile, data *DataFile) (int, error) {
	this := data.week(sum.ThisWeek)
	last := data.week(sum.LastWeek)
	if this == nil || last == nil {
		sum.Notice = fmt.Sprintf("重算失败：数据快照 v%d 缺少周次数据，已保留上一版结论", data.DataVersion)
		return 0, fmt.Errorf("数据快照 v%d 缺少周次数据", data.DataVersion)
	}
	specByID := map[string]MetricSpec{}
	for _, m := range specs.Metrics {
		specByID[m.ID] = m
	}
	recomputed := 0
	var failed []string
	for i := range sum.Sections {
		sec := &sum.Sections[i]
		spec, ok := specByID[sec.MetricID]
		if !ok {
			continue // 口径中已删除的指标保留旧结论
		}
		affected := sec.DataVersion != data.DataVersion || sec.SpecVersion != spec.Version
		if !affected {
			continue // 未受影响，保留旧分析结论
		}
		newSec, err := buildSection(spec, this, last, data.DataVersion)
		if err != nil {
			failed = append(failed, spec.Name)
			continue // 失败段落保留旧结论
		}
		if sec.Edited {
			newSec.Analysis = sec.Analysis // 用户编辑过的内容不被覆盖
			newSec.Edited = true
		}
		sum.Sections[i] = newSec
		recomputed++
	}
	sum.SpecVersion = specs.SpecVersion
	sum.DataVersion = data.DataVersion
	sum.UpdatedAt = time.Now().Format(time.RFC3339)
	if len(failed) > 0 {
		sum.Notice = fmt.Sprintf("部分段落重算失败（%v），已保留上一版结论；当前数据版本 v%d", failed, data.DataVersion)
	} else {
		sum.Notice = ""
	}
	RefreshStale(sum, specs, data)
	return recomputed, nil
}
