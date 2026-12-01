package domain

import "time"

// 改写方式（管理者在生成前选择）。
const (
	StyleFactClear   = "fact_clear"  // 事实清晰
	StyleImprovement = "improvement" // 支持改进
	StyleConcise     = "concise"     // 简洁直接
)

// 分支状态：draft 未生成；pending 有待确认提案；current 最新已确认版本有效；
// stale 表示当前已确认版本中的句子受事实/称谓变更影响，需要重新改写。
const (
	BranchDraft   = "draft"
	BranchPending = "pending"
	BranchCurrent = "current"
	BranchStale   = "stale"
)

// 句子在模板结构中的段落位置。
const (
	SectionGreeting   = "greeting"
	SectionFact       = "fact"
	SectionImpact     = "impact"
	SectionSuggestion = "suggestion"
	SectionClosing    = "closing"
)

// 句子的改写动作类型，用于修改说明与界面徽标。
const (
	ChangeGreeting     = "greeting"
	ChangePreserved    = "preserved"
	ChangeClarified    = "clarified"
	ChangeSoftened     = "softened"
	ChangeRestructured = "restructured"
	ChangeActionable   = "actionable"
	ChangeConcise      = "concise"
	ChangeClosing      = "closing"
)

// 对比对齐结果类型。
const (
	PairEqual     = "equal"
	PairModified  = "modified"
	PairOnlyLeft  = "only_left"
	PairOnlyRight = "only_right"
)

// Catalog 是本地目录数据：三种改写方式、收件人、模板版本与内置示例。
type Catalog struct {
	Title      string      `json:"title"`
	Version    string      `json:"version"`
	Model      ModelInfo   `json:"model"`
	Styles     []Style     `json:"styles"`
	Recipients []Recipient `json:"recipients"`
	Templates  []Template  `json:"templates"`
	Samples    []Sample    `json:"samples"`
}

type ModelInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Style struct {
	Value       string   `json:"value"`
	Label       string   `json:"label"`
	Tagline     string   `json:"tagline"`
	Description string   `json:"description"`
	Rules       []string `json:"rules"`
}

type Recipient struct {
	ID                string `json:"id"`
	Label             string `json:"label"`
	DefaultName       string `json:"default_name"`
	DefaultSalutation string `json:"default_salutation"`
	Description       string `json:"description"`
}

type Template struct {
	ID        string   `json:"id"`
	Version   string   `json:"version"`
	Name      string   `json:"name"`
	Audience  string   `json:"audience"`
	Structure []string `json:"structure"`
	Opening   string   `json:"opening"`
	Closing   string   `json:"closing"`
	Impact    bool     `json:"impact"`
}

type Sample struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Manager string `json:"manager"`
	RawText string `json:"raw_text"`
}

// Fact 是从原始反馈中抽取、并由管理者维护的事实约束点。
type Fact struct {
	ID             string   `json:"id"`
	Content        string   `json:"content"`
	Anchors        []string `json:"anchors"`
	SourceSentence string   `json:"source_sentence,omitempty"`
}

// FactSnapshot 固化某次生成时使用的事实内容与锚点，
// 用于事后判断事实变更是否影响已生成的句子。
type FactSnapshot struct {
	FactID  string   `json:"fact_id"`
	Content string   `json:"content"`
	Anchors []string `json:"anchors"`
}

// FactConstraint 描述某个分支（收件人 + 模板版本）需要追踪的事实约束。
type FactConstraint struct {
	FactID   string `json:"fact_id"`
	Required bool   `json:"required"`
}

// Sentence 是改写结果中的一个可复核句子。
type Sentence struct {
	ID              string   `json:"id"`
	Index           int      `json:"index"`
	Section         string   `json:"section"`
	Text            string   `json:"text"`
	SourceText      string   `json:"source_text,omitempty"`
	FactIDs         []string `json:"fact_ids"`
	AddressUsed     bool     `json:"address_used"`
	ChangeType      string   `json:"change_type"`
	ChangeNote      string   `json:"change_note"`
	Affected        bool     `json:"affected,omitempty"`
	AffectedReasons []string `json:"affected_reasons,omitempty"`
}

// FactReport 是单个事实点在一次改写中的保留核对结果。
type FactReport struct {
	FactID         string   `json:"fact_id"`
	Content        string   `json:"content"`
	Required       bool     `json:"required"`
	Preserved      bool     `json:"preserved"`
	SentenceIDs    []string `json:"sentence_ids"`
	MatchedAnchors []string `json:"matched_anchors"`
	MissingAnchors []string `json:"missing_anchors"`
}

// Proposal 是模型生成、等待管理者确认的改写提案；确认前不形成正式版本。
type Proposal struct {
	ID              string         `json:"id"`
	Style           string         `json:"style"`
	Model           string         `json:"model"`
	TemplateID      string         `json:"template_id"`
	TemplateVersion string         `json:"template_version"`
	Salutation      string         `json:"salutation"`
	CreatedAt       time.Time      `json:"created_at"`
	Sentences       []Sentence     `json:"sentences"`
	Notes           []string       `json:"notes"`
	FactReports     []FactReport   `json:"fact_reports"`
	FactSnapshots   []FactSnapshot `json:"fact_snapshots"`
	Edited          bool           `json:"edited"`
}

// Version 是管理者确认后固化保存的分支版本，内容不再被后续编辑覆盖。
type Version struct {
	Number          int            `json:"number"`
	ID              string         `json:"id"`
	Style           string         `json:"style"`
	Model           string         `json:"model"`
	TemplateID      string         `json:"template_id"`
	TemplateVersion string         `json:"template_version"`
	Salutation      string         `json:"salutation"`
	ConfirmedBy     string         `json:"confirmed_by"`
	ConfirmNote     string         `json:"confirm_note"`
	ConfirmedAt     time.Time      `json:"confirmed_at"`
	Sentences       []Sentence     `json:"sentences"`
	Notes           []string       `json:"notes"`
	FactReports     []FactReport   `json:"fact_reports"`
	FactSnapshots   []FactSnapshot `json:"fact_snapshots"`
}

// Branch 是同一反馈下的一条改写分支：一个收件人 + 一个模板版本，
// 独立追踪自己的事实约束、提案与已确认版本。
type Branch struct {
	ID                  string           `json:"id"`
	RecipientID         string           `json:"recipient_id"`
	RecipientLabel      string           `json:"recipient_label"`
	RecipientName       string           `json:"recipient_name"`
	Salutation          string           `json:"salutation"`
	TemplateID          string           `json:"template_id"`
	TemplateVersion     string           `json:"template_version"`
	TemplateName        string           `json:"template_name"`
	Constraints         []FactConstraint `json:"constraints"`
	Status              string           `json:"status"`
	AffectedSentenceIDs []string         `json:"affected_sentence_ids,omitempty"`
	StaleReasons        []string         `json:"stale_reasons,omitempty"`
	Pending             *Proposal        `json:"pending,omitempty"`
	Versions            []Version        `json:"versions"`
	CurrentVersion      int              `json:"current_version"`
	CreatedAt           time.Time        `json:"created_at"`
	UpdatedAt           time.Time        `json:"updated_at"`
}

// Event 是追加式审计留痕事件。
type Event struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Type    string    `json:"type"`
	Actor   string    `json:"actor,omitempty"`
	Message string    `json:"message"`
}

// Feedback 是一份原始反馈及其全部事实点、分支与审计事件。
type Feedback struct {
	ID        string    `json:"id"`
	Manager   string    `json:"manager"`
	Title     string    `json:"title"`
	RawText   string    `json:"raw_text"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Facts     []Fact    `json:"facts"`
	Branches  []Branch  `json:"branches"`
	Events    []Event   `json:"events"`
}

// FeedbackSummary 用于反馈列表。
type FeedbackSummary struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	Manager          string    `json:"manager"`
	RawPreview       string    `json:"raw_preview"`
	FactCount        int       `json:"fact_count"`
	BranchCount      int       `json:"branch_count"`
	StaleBranchCount int       `json:"stale_branch_count"`
	PendingCount     int       `json:"pending_branch_count"`
	VersionCount     int       `json:"version_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// SentencePair 是并列比较中的一行对齐结果。
type SentencePair struct {
	Kind       string    `json:"kind"`
	Similarity float64   `json:"similarity"`
	Left       *Sentence `json:"left,omitempty"`
	Right      *Sentence `json:"right,omitempty"`
}

type CompareSide struct {
	BranchID        string     `json:"branch_id"`
	BranchLabel     string     `json:"branch_label"`
	RecipientLabel  string     `json:"recipient_label"`
	RecipientName   string     `json:"recipient_name"`
	Salutation      string     `json:"salutation"`
	TemplateID      string     `json:"template_id"`
	TemplateLabel   string     `json:"template_label"`
	TemplateVersion string     `json:"template_version"`
	Style           string     `json:"style"`
	VersionNumber   int        `json:"version_number"`
	IsPending       bool       `json:"is_pending"`
	ConfirmedBy     string     `json:"confirmed_by,omitempty"`
	ConfirmedAt     *time.Time `json:"confirmed_at,omitempty"`
	Sentences       []Sentence `json:"sentences"`
}

type CompareStats struct {
	Equal     int `json:"equal"`
	Modified  int `json:"modified"`
	OnlyLeft  int `json:"only_left"`
	OnlyRight int `json:"only_right"`
}

// CompareResult 是两个分支版本的并列比较结果。
type CompareResult struct {
	Left  CompareSide    `json:"left"`
	Right CompareSide    `json:"right"`
	Pairs []SentencePair `json:"pairs"`
	Stats CompareStats   `json:"stats"`
}

// SentenceMark 标识一个被变更影响的句子。
type SentenceMark struct {
	VersionNumber int      `json:"version_number"` // 0 表示待确认提案
	SentenceID    string   `json:"sentence_id"`
	SentenceIndex int      `json:"sentence_index"`
	Text          string   `json:"text"`
	Reasons       []string `json:"reasons"`
}

// ImpactBranch 是单个分支的影响分析。
type ImpactBranch struct {
	BranchID        string         `json:"branch_id"`
	BranchLabel     string         `json:"branch_label"`
	Status          string         `json:"status"`
	CurrentVersion  int            `json:"current_version"`
	VersionAffected []SentenceMark `json:"version_affected"`
	PendingAffected []SentenceMark `json:"pending_affected"`
	Affected        bool           `json:"affected"`
}

// ImpactReport 回答“这次事实/称谓变更影响了哪些分支”。
type ImpactReport struct {
	FeedbackID          string         `json:"feedback_id"`
	Branches            []ImpactBranch `json:"branches"`
	StaleBranchIDs      []string       `json:"stale_branch_ids"`
	UnaffectedBranchIDs []string       `json:"unaffected_branch_ids"`
}
