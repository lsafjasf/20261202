package model

import "time"

// ChangeKind 标记一个字段的变化类型。
const (
	KindFormula    = "formula"
	KindScope      = "scope"
	KindTimeWindow = "timeWindow"
	KindOther      = "other"
)

// FieldDiff 描述单个口径字段的前后对照。
type FieldDiff struct {
	Kind     string `json:"kind"`
	Field    string `json:"field"`
	Label    string `json:"label"`
	OldValue string `json:"oldValue"`
	NewValue string `json:"newValue"`
	Changed  bool   `json:"changed"`
	// Excluded 为 true 表示分析员将该变化标记为误报并排除。
	Excluded bool `json:"excluded"`
	// ExcludeReason 记录误报排除原因。
	ExcludeReason string `json:"excludeReason,omitempty"`
}

// BackfillRange 是需要补数的时间段。
type BackfillRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
	// Reason 说明为什么需要补这段数据。
	Reason string `json:"reason"`
	// Driver 是触发补数的变化类型。
	Driver string `json:"driver"`
}

// ImpactItem 是一个受影响的下游产物（图表/报表/自动化任务）。
type ImpactItem struct {
	AssetID       string         `json:"assetId"`
	AssetName     string         `json:"assetName"`
	AssetType     string         `json:"assetType"`
	Owner         string         `json:"owner"`
	Path          string         `json:"path"`
	MetricRefs    []string       `json:"metricRefs"`
	Published     bool           `json:"published"`
	SnapshotVer   int            `json:"snapshotVersion"`
	Backfill      *BackfillRange `json:"backfill,omitempty"`
	Excluded      bool           `json:"excluded"`
	ExcludeReason string         `json:"excludeReason,omitempty"`
}

// ChangeStatus 变更单状态。
const (
	StatusAnalyzing = "analyzing"
	StatusConfirmed = "confirmed"
	StatusReviewing = "reviewing"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
)

// Change 是一次口径变更单及其分析结果。
type Change struct {
	ID           string       `json:"id"`
	MetricID     string       `json:"metricId"`
	MetricName   string       `json:"metricName"`
	OldVersion   int          `json:"oldVersion"`
	Draft        MetricDraft  `json:"draft"`
	Diffs        []FieldDiff  `json:"diffs"`
	Impacts      []ImpactItem `json:"impacts"`
	Explanations []string     `json:"explanations"`
	Status       string       `json:"status"`
	ReviewTaskID string       `json:"reviewTaskId,omitempty"`
	NewVersion   int          `json:"newVersion,omitempty"`
	SubmittedBy  string       `json:"submittedBy"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}
