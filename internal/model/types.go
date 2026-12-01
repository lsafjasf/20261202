package model

// Task 是候选任务（由本地 mock 数据提供）。
type Task struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Estimate    int      `json:"estimate"`
	Priority    int      `json:"priority"`
	DependsOn   []string `json:"depends_on"`
	Description string   `json:"description"`
}

// Member 是团队成员及其本迭代可用容量（单位：人天）。
type Member struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Capacity int    `json:"capacity"`
}

// Plan 是迭代计划存档。
// ManualTaskIDs 为用户人工确认保留的任务，重算时不会被剔除；
// SavedTaskIDs 为最近一次保存的完整范围。
type Plan struct {
	IterationID   string   `json:"iteration_id"`
	IterationName string   `json:"iteration_name"`
	ManualTaskIDs []string `json:"manual_task_ids"`
	SavedTaskIDs  []string `json:"saved_task_ids"`
	UpdatedAt     string   `json:"updated_at"`
}

// Risk 描述计划项上的风险及其来源。
type Risk struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// PlanItem 是页面上每个任务的计算结果视图。
type PlanItem struct {
	Task
	InScope   bool   `json:"in_scope"`
	Manual    bool   `json:"manual"`
	Suggested bool   `json:"suggested"`
	Reason    string `json:"reason"`
	Risks     []Risk `json:"risks"`
}

// PlanView 是 /api/state 返回给页面的完整视图。
type PlanView struct {
	IterationID   string     `json:"iteration_id"`
	IterationName string     `json:"iteration_name"`
	Members       []Member   `json:"members"`
	TotalCapacity int        `json:"total_capacity"`
	UsedEstimate  int        `json:"used_estimate"`
	Remaining     int        `json:"remaining"`
	Overloaded    bool       `json:"overloaded"`
	OverloadBy    int        `json:"overload_by"`
	SuggestedIDs  []string   `json:"suggested_ids"`
	ScopeIDs      []string   `json:"scope_ids"`
	Items         []PlanItem `json:"items"`
	SavedTaskIDs  []string   `json:"saved_task_ids"`
	UpdatedAt     string     `json:"updated_at"`
}
