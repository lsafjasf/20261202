package model

import "time"

// 审批状态机：draft -> submitted -> approved / returned / supplement_requested
// returned / supplement_requested 后可继续编辑并重新提交，历史记录与版本永不删除。
const (
	StatusDraft      = "draft"
	StatusSubmitted  = "submitted"
	StatusApproved   = "approved"
	StatusReturned   = "returned"
	StatusSupplement = "supplement_requested"
)

// 审阅人操作。
const (
	ActionApprove    = "approve"
	ActionReturn     = "return"
	ActionSupplement = "supplement"
)

// 版本来源类型。
const (
	VersionCreate   = "create"
	VersionSave     = "save"
	VersionSubmit   = "submit"
	VersionRollback = "rollback"
)

// Paragraph 是带稳定 ID 的正文段落，审批锚点通过 ParagraphID 跨版本定位。
type Paragraph struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Anchor 把一条审批意见定位到具体段落（可附带选中文本快照 Quote）。
type Anchor struct {
	ID          string    `json:"id"`
	ParagraphID string    `json:"paragraphId"`
	Quote       string    `json:"quote"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Review 是一次审批操作的完整留痕：意见、所基于的版本、聚合修订号、锚点。
type Review struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Comment   string    `json:"comment"`
	Reviewer  string    `json:"reviewer"`
	VersionNo int       `json:"versionNo"`
	Revision  int64     `json:"revision"`
	Anchors   []Anchor  `json:"anchors"`
	CreatedAt time.Time `json:"createdAt"`
}

// Version 是不可变的文章内容快照，回退时基于旧快照生成新版本。
type Version struct {
	No         int         `json:"no"`
	Revision   int64       `json:"revision"`
	Kind       string      `json:"kind"`
	Title      string      `json:"title"`
	Paragraphs []Paragraph `json:"paragraphs"`
	Note       string      `json:"note,omitempty"`
	Author     string      `json:"author"`
	BasedOn    int         `json:"basedOn,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
}

// ChangeItem 是 Mock 模型给出的“修改清单”条目（含新旧文本供前端做差异渲染）。
type ChangeItem struct {
	Kind        string `json:"kind"`
	Location    string `json:"location"`
	Detail      string `json:"detail"`
	ParagraphID string `json:"paragraphId,omitempty"`
	OldText     string `json:"oldText,omitempty"`
	NewText     string `json:"newText,omitempty"`
}

// Issue 是 Mock 模型给出的问题位置，可直接映射到段落锚点。
type Issue struct {
	ParagraphID string `json:"paragraphId"`
	Location    string `json:"location"`
	Quote       string `json:"quote"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Suggestion  string `json:"suggestion"`
}

// Analysis 是本地 Mock 模型对某个提交版本的响应。
type Analysis struct {
	VersionNo   int          `json:"versionNo"`
	Model       string       `json:"model"`
	Summary     string       `json:"summary"`
	ChangeList  []ChangeItem `json:"changeList"`
	Issues      []Issue      `json:"issues"`
	GeneratedAt time.Time    `json:"generatedAt"`
}

// Article 是聚合根，JSON 文件中保存的就是 DB.Articles 数组。
type Article struct {
	ID         string              `json:"id"`
	Title      string              `json:"title"`
	Paragraphs []Paragraph         `json:"paragraphs"`
	Status     string              `json:"status"`
	Owner      string              `json:"owner"`
	Revision   int64               `json:"revision"`
	VersionNo  int                 `json:"versionNo"`
	Versions   []Version           `json:"versions"`
	Reviews    []Review            `json:"reviews"`
	Analyses   map[string]Analysis `json:"analyses"`
	CreatedAt  time.Time           `json:"createdAt"`
	UpdatedAt  time.Time           `json:"updatedAt"`
}

// DB 是 JSON 文件存储的根结构。
type DB struct {
	Seq      int        `json:"seq"`
	Articles []*Article `json:"articles"`
}
