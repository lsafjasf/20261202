package model

import "time"

// Hypothesis 是预测表中的一行：一条预测假设。
type Hypothesis struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Unit      string   `json:"unit"`
	Value     *float64 `json:"value"`
	Note      string   `json:"note"`
	Locked    bool     `json:"locked"`
	Upstream  []string `json:"upstream"`
	Stale     bool     `json:"stale"`
	StaleFrom []string `json:"staleFrom,omitempty"`
	// PendingRecompute 表示上游变化后该假设尚未刷新；锁定期间会持续保留，
	// 解锁后的下一次检查自动补算。
	PendingRecompute bool `json:"pendingRecompute,omitempty"`
	// CheckedValue 是上次通过检查时使用的值，用于判断上游是否发生变化。
	CheckedValue *float64 `json:"checkedValue,omitempty"`
}

// Severity 等级。
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// Kind 问题类别。
type Kind string

const (
	KindMissing   Kind = "missing"
	KindConflict  Kind = "conflict"
	KindDeviation Kind = "deviation"
	KindStale     Kind = "stale"
)

// Issue 是检查发现的一条问题。
type Issue struct {
	ID         string   `json:"id"`
	Kind       Kind     `json:"kind"`
	Severity   Severity `json:"severity"`
	Keys       []string `json:"keys"`
	Message    string   `json:"message"`
	Suggestion string   `json:"suggestion"`
}

// Report 是一次检查的完整报告。
type Report struct {
	ID          string       `json:"id"`
	CreatedAt   time.Time    `json:"createdAt"`
	IssueCount  int          `json:"issueCount"`
	ErrorCount  int          `json:"errorCount"`
	Issues      []Issue      `json:"issues"`
	Hypotheses  []Hypothesis `json:"hypotheses"`
	Recomputed  []string     `json:"recomputed"`
	SkippedLock []string     `json:"skippedLock"`
}

// State 是持久化到 JSON 文件的全部状态。
type State struct {
	Hypotheses  []Hypothesis `json:"hypotheses"`
	CurrentNote string       `json:"currentNote"`
	UpdatedAt   time.Time    `json:"updatedAt"`
	Reports     []ReportMeta `json:"reports"`
}

// ReportMeta 是报告列表中的摘要信息。
type ReportMeta struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"createdAt"`
	IssueCount int       `json:"issueCount"`
	ErrorCount int       `json:"errorCount"`
}
