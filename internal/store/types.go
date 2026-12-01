package store

import "time"

// Task 是一条待办任务。
type Task struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Context     string   `json:"context"`
	Project     string   `json:"project"`
	Assignees   []string `json:"assignees"`
	DueDate     string   `json:"dueDate"`
	Status      string   `json:"status"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
	MergedFrom  []string `json:"mergedFrom,omitempty"`
	SourceTitle string   `json:"sourceTitle,omitempty"`
}

// Reason 描述两个任务相似的具体原因。
type Reason struct {
	TaskID     string   `json:"taskId"`
	OtherID    string   `json:"otherId"`
	TitleSim   float64  `json:"titleSimilarity"`
	ContextSim float64  `json:"contextSimilarity"`
	Score      float64  `json:"score"`
	SharedKeys []string `json:"sharedKeywords"`
	Detail     string   `json:"detail"`
}

// MergeSuggestion 是 mock 模型给出的合并建议。
type MergeSuggestion struct {
	CanMerge        bool     `json:"canMerge"`
	CrossProject    bool     `json:"crossProject"`
	AssigneeMatch   bool     `json:"assigneeMatch"`
	DueDateMatch    bool     `json:"dueDateMatch"`
	ContextCompat   bool     `json:"contextCompat"`
	BlockReasons    []string `json:"blockReasons"`
	SuggestedTitle  string   `json:"suggestedTitle"`
	SuggestedAction string   `json:"suggestedAction"`
}

// GroupStatus 枚举: pending / merged / kept / ignored。
const (
	StatusPending = "pending"
	StatusMerged  = "merged"
	StatusKept    = "kept"
	StatusIgnored = "ignored"
)

// DuplicateGroup 是一次扫描识别出的重复任务组。
type DuplicateGroup struct {
	ID           string          `json:"id"`
	TaskIDs      []string        `json:"taskIds"`
	Reasons      []Reason        `json:"reasons"`
	Score        float64         `json:"score"`
	Status       string          `json:"status"`
	Suggestion   MergeSuggestion `json:"suggestion"`
	MergedTaskID string          `json:"mergedTaskId,omitempty"`
	UpdatedAt    string          `json:"updatedAt"`
}

// MergeRecord 保存一次合并的完整快照，用于无损失撤销。
type MergeRecord struct {
	GroupID    string `json:"groupId"`
	MergedTask Task   `json:"mergedTask"`
	Originals  []Task `json:"originals"`
	MergedAt   string `json:"mergedAt"`
}

// Database 是 JSON 文件持久化的完整数据结构。
type Database struct {
	Tasks        []Task           `json:"tasks"`
	Groups       []DuplicateGroup `json:"groups"`
	MergeRecords []MergeRecord    `json:"mergeRecords"`
	UpdatedAt    string           `json:"updatedAt"`
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}
