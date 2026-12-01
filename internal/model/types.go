// Package model 定义表单帮助文案工具的领域类型。
package model

import "time"

// FieldType 是表单字段的控件类型。
type FieldType string

const (
	TypeText     FieldType = "text"
	TypeTextarea FieldType = "textarea"
	TypeEmail    FieldType = "email"
	TypePhone    FieldType = "phone"
	TypeNumber   FieldType = "number"
	TypeDate     FieldType = "date"
	TypeSelect   FieldType = "select"
	TypeRadio    FieldType = "radio"
)

// Option 是 select / radio 的一个选项。
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Condition 描述一条条件引用：当 Field 的值满足 Op 与 Value 时条件成立。
type Condition struct {
	Field string `json:"field"`
	Op    string `json:"op"` // eq | neq | in | nonempty | empty | gte | lte
	Value string `json:"value,omitempty"`
}

// Visibility 描述条件显示规则，Mode 为 all / any。
type Visibility struct {
	Mode       string      `json:"mode"`
	Conditions []Condition `json:"conditions"`
}

// CrossCheck 描述跨字段校验：本字段与 Field 比较，Type 为 gte / lte / eq / neq。
type CrossCheck struct {
	Type    string `json:"type"`
	Field   string `json:"field"`
	Message string `json:"message,omitempty"`
}

// Rules 是字段的校验与依赖规则。
type Rules struct {
	Required    bool        `json:"required"`
	MinLength   int         `json:"minLength,omitempty"`
	MaxLength   int         `json:"maxLength,omitempty"`
	Min         *float64    `json:"min,omitempty"`
	Max         *float64    `json:"max,omitempty"`
	Pattern     string      `json:"pattern,omitempty"`
	PatternHint string      `json:"patternHint,omitempty"`
	Options     []Option    `json:"options,omitempty"`
	VisibleWhen *Visibility `json:"visibleWhen,omitempty"`
	Cross       *CrossCheck `json:"cross,omitempty"`
	DependsOn   []string    `json:"dependsOn,omitempty"`
}

// Mark 标记文案中可能引起歧义的位置，Start/End 为 target 文本的字节偏移。
type Mark struct {
	Target     string `json:"target"` // help | example
	Start      int    `json:"start"`
	End        int    `json:"end"`
	Quote      string `json:"quote"`
	Kind       string `json:"kind"` // constraint | conditional | vague | option
	Reason     string `json:"reason"`
	Suggestion string `json:"suggestion"`
}

// Proposal 是本地 Mock 模型生成的一版建议文案。
type Proposal struct {
	Help        string    `json:"help"`
	Example     string    `json:"example"`
	Marks       []Mark    `json:"marks"`
	Model       string    `json:"model"`
	Sig         string    `json:"sig"`
	GeneratedAt time.Time `json:"generatedAt"`
	Tokens      int       `json:"tokens"`
	LatencyMS   int       `json:"latencyMs"`
}

// Copy 是字段当前生效、展示在表单中的文案。
type Copy struct {
	Help      string    `json:"help"`
	Example   string    `json:"example"`
	Marks     []Mark    `json:"marks,omitempty"`
	Origin    string    `json:"origin"` // mock | manual
	Revision  int       `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CopyRevision 是人工/自动文案的历史版本，人工版本永久保留。
type CopyRevision struct {
	Revision int       `json:"revision"`
	Help     string    `json:"help"`
	Example  string    `json:"example"`
	Origin   string    `json:"origin"`
	Note     string    `json:"note,omitempty"`
	At       time.Time `json:"at"`
}

// RuleRevision 记录一次字段规则变更，用于冲突检测对照旧规则。
type RuleRevision struct {
	At      time.Time `json:"at"`
	Summary string    `json:"summary"`
	Rules   Rules     `json:"rules"`
}

// Conflict 是批量重算后需要逐字段确认的冲突建议。
type Conflict struct {
	ID          string     `json:"id"`
	FieldID     string     `json:"fieldId"`
	Reasons     []string   `json:"reasons"`
	Chain       []string   `json:"chain"`
	OldHelp     string     `json:"oldHelp"`
	OldExample  string     `json:"oldExample"`
	NewProposal Proposal   `json:"newProposal"`
	CreatedAt   time.Time  `json:"createdAt"`
	Status      string     `json:"status"` // pending | resolved-adopt | resolved-keep | resolved-edit
	ResolvedAt  *time.Time `json:"resolvedAt,omitempty"`
}

// Field 是表单中的一个字段及其文案状态。
type Field struct {
	ID           string         `json:"id"`
	Label        string         `json:"label"`
	Purpose      string         `json:"purpose"`
	CommonErrors string         `json:"commonErrors"`
	Type         FieldType      `json:"type"`
	Placeholder  string         `json:"placeholder,omitempty"`
	Order        int            `json:"order"`
	Rules        Rules          `json:"rules"`
	Proposal     *Proposal      `json:"proposal,omitempty"`
	Applied      *Copy          `json:"applied,omitempty"`
	History      []CopyRevision `json:"history,omitempty"`
	RuleHistory  []RuleRevision `json:"ruleHistory,omitempty"`
	Conflict     *Conflict      `json:"conflict,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

// Event 是审计时间线中的一条动作记录。
type Event struct {
	ID      string         `json:"id"`
	At      time.Time      `json:"at"`
	Type    string         `json:"type"`
	Target  string         `json:"target,omitempty"`
	Summary string         `json:"summary"`
	Detail  map[string]any `json:"detail,omitempty"`
}

// ModelCall 是一次本地 Mock 模型调用记录（追加到 model-calls.jsonl）。
type ModelCall struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Model      string    `json:"model"`
	FieldID    string    `json:"fieldId"`
	FieldLabel string    `json:"fieldLabel"`
	Prompt     string    `json:"prompt"`
	Output     string    `json:"output"`
	Tokens     int       `json:"tokens"`
	LatencyMS  int       `json:"latencyMs"`
}

// State 是持久化到 data/state.json 的完整工作区状态。
type State struct {
	FormTitle string    `json:"formTitle"`
	Fields    []*Field  `json:"fields"`
	Events    []Event   `json:"events"`
	Seq       int       `json:"seq"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AffectedNode 描述影响传播链上的一个字段。
type AffectedNode struct {
	FieldID string   `json:"fieldId"`
	Label   string   `json:"label"`
	Depth   int      `json:"depth"`
	Path    []string `json:"path"`
	Via     []string `json:"via"`
}

// ImpactReport 是规则变更后的依赖链影响分析结果。
type ImpactReport struct {
	ChangedFieldID string         `json:"changedFieldId"`
	ChangedLabel   string         `json:"changedLabel"`
	Affected       []AffectedNode `json:"affected"`
	Edges          []GraphEdge    `json:"edges"`
}

// GraphEdge 是依赖图中的一条边：From 的规则变化会传播到 To。
type GraphEdge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
	Via    string `json:"via"` // visibility | cross | explicit
}

// RecomputeResult 是批量重算的汇总结果。
type RecomputeResult struct {
	ChangedFieldID string   `json:"changedFieldId"`
	Total          int      `json:"total"`
	Regenerated    []string `json:"regenerated"`
	AutoUpdated    []string `json:"autoUpdated"`
	Conflicts      []string `json:"conflicts"`
	Unchanged      []string `json:"unchanged"`
}
