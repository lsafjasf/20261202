package model

import "time"

// MetricVersion 是指标口径的一个不可变版本快照。
type MetricVersion struct {
	Version     int       `json:"version"`
	Formula     string    `json:"formula"`
	Scope       string    `json:"scope"`
	TimeWindow  string    `json:"timeWindow"`
	Description string    `json:"description"`
	Owner       string    `json:"owner"`
	CreatedAt   time.Time `json:"createdAt"`
	Note        string    `json:"note,omitempty"`
}

// Metric 是指标聚合根，CurrentVersion 指向当前生效口径。
type Metric struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Category       string          `json:"category"`
	CurrentVersion int             `json:"currentVersion"`
	Versions       []MetricVersion `json:"versions"`
}

// MetricDraft 是分析员提交的新版口径草案。
type MetricDraft struct {
	Formula     string `json:"formula"`
	Scope       string `json:"scope"`
	TimeWindow  string `json:"timeWindow"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	Note        string `json:"note"`
	EffectiveAt string `json:"effectiveAt"`
}
