package model

import "time"

// Segment 是群组的分组口径，例如按城市、按渠道、按等级划分。
type Segment string

const (
	SegmentCity    Segment = "city"
	SegmentChannel Segment = "channel"
	SegmentLevel   Segment = "level"
)

// Group 是用户群组定义。CriteriaHash 由口径 + 条件计算，
// 定义变更会改变 CriteriaHash，从而让历史对比检测到漂移。
type Group struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Segment      Segment `json:"segment"`
	Criteria     string  `json:"criteria"`
	CriteriaHash string  `json:"criteriaHash"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
	Version      int     `json:"version"`
}

// DailyPoint 是某群组在某一天的指标原始值。
type DailyPoint struct {
	Date        string  `json:"date"`
	Scale       float64 `json:"scale"`
	Retention   float64 `json:"retention"`
	Conversion  float64 `json:"conversion"`
	BackfillTag string  `json:"backfillTag,omitempty"`
}

// MetricStore 保存每个群组的每日数据及数据版本。
// DataVersion 在回填变化时递增，回填前最后一个标签记入 LastBackfill。
type MetricStore struct {
	Points       map[string][]DailyPoint `json:"points"`
	DataVersion  int                     `json:"dataVersion"`
	LastBackfill string                  `json:"lastBackfill"`
	UpdatedAt    string                  `json:"updatedAt"`
}

// MetricSummary 是一个群组在某个时间窗内的聚合结果。
type MetricSummary struct {
	GroupID     string  `json:"groupId"`
	GroupName   string  `json:"groupName"`
	Segment     Segment `json:"segment"`
	StartDate   string  `json:"startDate"`
	EndDate     string  `json:"endDate"`
	Days        int     `json:"days"`
	AvgScale    float64 `json:"avgScale"`
	Retention   float64 `json:"retention"`
	Conversion  float64 `json:"conversion"`
	DataVersion int     `json:"dataVersion"`
}

// Diff 是单个指标上两个群组的差异。
type Diff struct {
	Metric    string  `json:"metric"`
	Left      float64 `json:"left"`
	Right     float64 `json:"right"`
	Absolute  float64 `json:"absolute"`
	Relative  float64 `json:"relative"`
	Direction string  `json:"direction"`
}

// Snapshot 保存某次计算时群组定义与数据口径的完整快照。
type Snapshot struct {
	Group        Group         `json:"group"`
	Summary      MetricSummary `json:"summary"`
	CriteriaHash string        `json:"criteriaHash"`
	DataVersion  int           `json:"dataVersion"`
}

// RecomputeEntry 记录一次重算，旧口径与差异说明均被保留。
type RecomputeEntry struct {
	At         string   `json:"at"`
	Reason     string   `json:"reason"`
	OldStatus  string   `json:"status"`
	OldDiffs   []Diff   `json:"oldDiffs"`
	OldSummary string   `json:"oldSummary"`
	OldExplan  string   `json:"oldExplanation"`
	OldWindow  Window   `json:"oldWindow"`
	NewWindow  Window   `json:"newWindow"`
	NewStatus  string   `json:"newStatus"`
	DriftNotes []string `json:"driftNotes"`
}

// Window 是对比使用的时间窗。
type Window struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// Comparison 是一次保存下来的群组对比结果。
type Comparison struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Left               Snapshot `json:"left"`
	Right              Snapshot `json:"right"`
	Window             Window   `json:"window"`
	Diffs              []Diff   `json:"diffs"`
	Metric             string   `json:"metric"`
	Explanation        string   `json:"explanation"`
	Status             string   `json:"status"`
	DriftNotes         []string `json:"driftNotes"`
	ManualIncomparable bool     `json:"manualIncomparable"`
	ManualReason       string   `json:"manualReason"`
	// WindowIncomparable 在时间窗被改动重算后置真且不会自动清除，
	// 表示对比口径与最初保存时不一致，需要分析员显式确认。
	WindowIncomparable bool             `json:"windowIncomparable"`
	History            []RecomputeEntry `json:"history"`
	CreatedAt          string           `json:"createdAt"`
	UpdatedAt          string           `json:"updatedAt"`
}

// PersistedState 是 JSON 文件的完整落盘结构。
type PersistedState struct {
	Groups      map[string]Group       `json:"groups"`
	Metrics     MetricStore            `json:"metrics"`
	Comparisons map[string]*Comparison `json:"comparisons"`
	Seq         int                    `json:"seq"`
	SavedAt     string                 `json:"savedAt"`
}

func Now() string { return time.Now().UTC().Format(time.RFC3339) }
