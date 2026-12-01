package model

// RequirementItem 是从需求文本中拆分出的一个功能条目。
type RequirementItem struct {
	Key       string   `json:"key"`       // 稳定标识，由内容签名派生，跨版本对齐用
	Text      string   `json:"text"`      // 条目原文
	Signature []string `json:"signature"` // 规范化词集合，用于拆分/合并检测
	Order     int      `json:"order"`
}

// Criterion 是一条可确认的验收条件。
type Criterion struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Confirmed bool   `json:"confirmed"`
}

// 任务状态与类型常量。
const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"

	TypeDev    = "dev"
	TypeTest   = "test"
	TypeAccept = "accept"

	// 修订对齐的生命周期标记。
	LifecycleActive     = "active"
	LifecycleObsolete   = "obsolete"   // 条目在新版本中消失
	LifecycleSuperseded = "superseded" // 被拆分/合并后的父条目
)

// Task 是拆解产生的工作项。
type Task struct {
	ID          string      `json:"id"`
	ItemKey     string      `json:"itemKey"`
	Type        string      `json:"type"`
	Title       string      `json:"title"`
	Owner       string      `json:"owner"`
	Status      string      `json:"status"`
	MissingInfo []string    `json:"missingInfo"`
	Criteria    []Criterion `json:"criteria"`
	SourceModel string      `json:"sourceModel"` // mock 模型给出的原始标题

	// 血缘：由哪些旧条目拆分/合并而来。
	Lineage []string `json:"lineage"`

	// 修订生命周期，正常条目为 active。
	Lifecycle string `json:"lifecycle"`

	// 用户是否手动改过标题，改过后模型不再覆盖标题。
	TitleEdited bool `json:"titleEdited"`

	Deleted   bool   `json:"deleted,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

// Requirement 保存一次需求修订。
type Requirement struct {
	Version   int               `json:"version"`
	RawText   string            `json:"rawText"`
	Items     []RequirementItem `json:"items"`
	UpdatedAt string            `json:"updatedAt"`
}

// Conflict 描述已完成/受保护内容与模型修订建议之间的冲突。
type Conflict struct {
	ID         string `json:"id"`
	TaskID     string `json:"taskId"`
	ItemKey    string `json:"itemKey"`
	Kind       string `json:"kind"` // title_change | criteria_change | obsolete_done
	Current    string `json:"current"`
	Proposed   string `json:"proposed"`
	Resolved   bool   `json:"resolved"`
	Resolution string `json:"resolution,omitempty"` // keep | accept
	CreatedAt  string `json:"createdAt"`
}

// RevisionReport 是每次需求修订后对齐引擎给出的报告。
type RevisionReport struct {
	FromVersion int      `json:"fromVersion"`
	ToVersion   int      `json:"toVersion"`
	Added       []string `json:"added"`
	Removed     []string `json:"removed"`
	Split       []string `json:"split"`
	Merged      []string `json:"merged"`
	Conflicts   []string `json:"conflicts"`
	Notes       []string `json:"notes"`
	CreatedAt   string   `json:"createdAt"`
}

// Workspace 是 JSON 文件的完整持久化结构。
type Workspace struct {
	Requirement Requirement      `json:"requirement"`
	Tasks       []Task           `json:"tasks"`
	Conflicts   []Conflict       `json:"conflicts"`
	Reports     []RevisionReport `json:"reports"`
	Seq         int              `json:"seq"` // 任务/冲突 ID 自增序列
}
