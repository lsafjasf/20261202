package model

// 资产类型常量。
const (
	AssetChart      = "chart"
	AssetReport     = "report"
	AssetAutomation = "automation"
)

// Asset 是引用指标的下游产物。
// Published 为 true 时 SnapshotVersion 记录发布时锁定的指标口径版本，
// 后续指标升级不改变已发布产物，从而保留旧口径快照。
type Asset struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Type            string         `json:"type"`
	Owner           string         `json:"owner"`
	Path            string         `json:"path"`
	MetricRefs      []string       `json:"metricRefs"`
	Published       bool           `json:"published"`
	SnapshotVersion map[string]int `json:"snapshotVersion,omitempty"`
	LastPublishedAt string         `json:"lastPublishedAt,omitempty"`
	// PendingRepublish 表示已发布产物引用的指标口径已升级，等待重新发布；
	// 在重新发布前该产物继续保留旧口径快照。
	PendingRepublish bool `json:"pendingRepublish,omitempty"`
}

// ReviewTask 是确认变更后生成的复核任务。
type ReviewTask struct {
	ID          string          `json:"id"`
	ChangeID    string          `json:"changeId"`
	MetricID    string          `json:"metricId"`
	MetricName  string          `json:"metricName"`
	Title       string          `json:"title"`
	Status      string          `json:"status"`
	Assignees   []string        `json:"assignees"`
	Backfills   []BackfillRange `json:"backfills"`
	Checkpoints []string        `json:"checkpoints"`
	CreatedAt   string          `json:"createdAt"`
	DoneAt      string          `json:"doneAt,omitempty"`
}
