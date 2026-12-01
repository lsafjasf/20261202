package model

// Task 是已完成（或其他状态）的历史任务。
type Task struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Category  string      `json:"category"`
	Status    string      `json:"status"`
	Summary   string      `json:"summary"`
	Fields    []TaskField `json:"fields"`
	Steps     []TaskStep  `json:"steps"`
	CreatedAt string      `json:"createdAt"`
}

// TaskField 是任务执行时实际填写的输入字段。
type TaskField struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Value     string `json:"value"`
	Sensitive bool   `json:"sensitive"`
}

// TaskStep 是任务的一个执行步骤。
type TaskStep struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Detail         string       `json:"detail"`
	Checkpoints    []Checkpoint `json:"checkpoints"`
	TaskSpecific   bool         `json:"taskSpecific"`
	SpecificReason string       `json:"specificReason,omitempty"`
	FieldKeys      []string     `json:"fieldKeys"`
}

// Checkpoint 是步骤下的验收检查点。
type Checkpoint struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
}

// Template 是由任务提炼、或由模板合并得到的可复用模板。
type Template struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Scope            string            `json:"scope"`
	Status           string            `json:"status"` // draft | saved | merged | archived
	Sources          []TemplateSource  `json:"sources"`
	Steps            []TemplateStep    `json:"steps"`
	Fields           []TemplateField   `json:"fields"`
	NonReusableSteps []NonReusableStep `json:"nonReusableSteps"`
	MergedFrom       []string          `json:"mergedFrom"`
	MergeRecords     []MergeRecord     `json:"mergeRecords"`
	CreatedAt        string            `json:"createdAt"`
	UpdatedAt        string            `json:"updatedAt"`
}

// TemplateSource 记录模板的来源任务及其字段映射。
type TemplateSource struct {
	TaskID       string         `json:"taskId"`
	TaskTitle    string         `json:"taskTitle"`
	JoinedAt     string         `json:"joinedAt"`
	FieldMapping []FieldMapping `json:"fieldMapping"`
}

// FieldMapping 描述模板字段与来源任务字段之间的映射关系。
type FieldMapping struct {
	TemplateFieldKey   string `json:"templateFieldKey"`
	TemplateFieldLabel string `json:"templateFieldLabel"`
	TaskFieldKey       string `json:"taskFieldKey"`
	TaskFieldLabel     string `json:"taskFieldLabel"`
}

// TemplateStep 是模板中的步骤，差异步骤带 OriginTemplateID 以便拆分恢复。
type TemplateStep struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Detail           string       `json:"detail"`
	Reusable         bool         `json:"reusable"`
	Checkpoints      []Checkpoint `json:"checkpoints"`
	SourceTaskIDs    []string     `json:"sourceTaskIds"`
	OriginTemplateID string       `json:"originTemplateId,omitempty"`
	DiffKind         string       `json:"diffKind,omitempty"` // common | only_a | only_b | changed
}

// TemplateField 是模板暴露给后续任务的输入字段。
type TemplateField struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Required  bool   `json:"required"`
	Sensitive bool   `json:"sensitive"`
}

// NonReusableStep 记录只与某个来源任务相关、不可复用的步骤。
type NonReusableStep struct {
	TaskID    string `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	StepID    string `json:"stepId"`
	Name      string `json:"name"`
	Reason    string `json:"reason"`
}

// MergeRecord 保留一次合并的审计信息。
type MergeRecord struct {
	TemplateID   string   `json:"templateId"`
	TemplateName string   `json:"templateName"`
	DiffSteps    []string `json:"diffSteps"`
	MergedAt     string   `json:"mergedAt"`
}

// StepDiff 是两个模板之间单个步骤的差异比较结果。
type StepDiff struct {
	Name            string        `json:"name"`
	Kind            string        `json:"kind"` // common | only_a | only_b | changed
	StepA           *TemplateStep `json:"stepA,omitempty"`
	StepB           *TemplateStep `json:"stepB,omitempty"`
	CheckpointDelta []Checkpoint  `json:"checkpointDelta,omitempty"`
}

// SimilarTemplate 是相似模板冲突提示。
type SimilarTemplate struct {
	Template  Template   `json:"template"`
	Score     float64    `json:"score"`
	StepDiffs []StepDiff `json:"stepDiffs"`
}

// State 是 JSON 文件持久化的根对象。
type State struct {
	Tasks     []Task     `json:"tasks"`
	Templates []Template `json:"templates"`
	Seq       int        `json:"seq"`
}
