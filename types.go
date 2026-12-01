package main

import "time"

// 科目性质：决定差异方向的好坏含义。
const (
	KindRevenue = "revenue" // 收入类：实际低于预算为不利差异
	KindExpense = "expense" // 成本费用类：实际高于预算为不利差异
)

// 记录处理状态。
const (
	StatusOpen      = "open"      // 待财务核实 / 说明
	StatusCompleted = "completed" // 已标记完成（基于当前依据确认）
)

// 偏差等级。
const (
	SeverityHigh   = "high"   // 重大偏差
	SeverityMedium = "medium" // 较大偏差
	SeverityNone   = "none"   // 未达到大额偏差阈值
)

// Account 是科目层级中的一个节点。金额不直接挂在节点上，
// 而是由预算版本 / 实际快照按科目编码提供（通常只维护叶子科目），
// 父节点金额沿层级汇总得到。
type Account struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
	Kind   string `json:"kind"`
	Order  int    `json:"order"`
}

// Threshold 控制“偏差较大”的判定与等级划分。
type Threshold struct {
	FlagRatePct float64 `json:"flagRatePct"` // 触发大额偏差的差异率绝对值（百分比）
	FlagAmount  float64 `json:"flagAmount"`  // 触发大额偏差的影响金额（元）
	HighRatePct float64 `json:"highRatePct"` // 重大偏差差异率（百分比）
	HighAmount  float64 `json:"highAmount"`  // 重大偏差影响金额（元）
}

func (t Threshold) flagRate() float64 { return t.FlagRatePct / 100 }
func (t Threshold) highRate() float64 { return t.HighRatePct / 100 }

// BudgetVersion 是一个预算版本，Amounts 为该版本下各科目（叶子）预算金额。
type BudgetVersion struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Period    string             `json:"period"`
	Note      string             `json:"note,omitempty"`
	CreatedAt time.Time          `json:"createdAt"`
	Amounts   map[string]float64 `json:"amounts"`
}

// ActualSnapshot 是一次实际值快照（结账 / ERP 回刷），Amounts 为各科目实际金额。
type ActualSnapshot struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Source    string             `json:"source"`
	Note      string             `json:"note,omitempty"`
	CreatedAt time.Time          `json:"createdAt"`
	Amounts   map[string]float64 `json:"amounts"`
}

// RefreshBatch 描述一次 ERP 实际值回刷的补丁（按科目编码覆盖绝对值）。
type RefreshBatch struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Note    string             `json:"note,omitempty"`
	Patches map[string]float64 `json:"patches"`
}

// ModelOutput 是本地 mock 模型为一条差异记录生成的分析结果。
type ModelOutput struct {
	Provider    string    `json:"provider"`
	Model       string    `json:"model"`
	GeneratedAt time.Time `json:"generatedAt"`
	Causes      []string  `json:"causes"` // 可能原因
	Checks      []string  `json:"checks"` // 待核实事项
	Confidence  float64   `json:"confidence"`
}

// Confirmation 是一次“标记完成”时对当时依据与说明的快照，
// 预算版本 / 实际值重算后仍原样保留（上次确认结果）。
type Confirmation struct {
	ID                 string    `json:"id"`
	Actor              string    `json:"actor"`
	ConfirmedAt        time.Time `json:"confirmedAt"`
	Action             string    `json:"action"`
	BudgetVersionID    string    `json:"budgetVersionId"`
	BudgetVersionName  string    `json:"budgetVersionName"`
	ActualSnapshotID   string    `json:"actualSnapshotId"`
	ActualSnapshotName string    `json:"actualSnapshotName"`
	Budget             float64   `json:"budget"`
	Actual             float64   `json:"actual"`
	Variance           float64   `json:"variance"`
	VarianceRate       float64   `json:"varianceRate"`
	Impact             float64   `json:"impact"`
	Note               string    `json:"note"`
}

// VarianceRecord 是一个科目在当前依据下的差异说明记录。
type VarianceRecord struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Level  int    `json:"level"`
	IsLeaf bool   `json:"isLeaf"`

	// 当前依据下沿层级汇总 / 计算出的数值。
	Budget       float64 `json:"budget"`
	Actual       float64 `json:"actual"`
	Variance     float64 `json:"variance"` // 实际 - 预算
	VarianceRate float64 `json:"varianceRate"`
	Impact       float64 `json:"impact"` // |差异|
	Unfavorable  bool    `json:"unfavorable"`
	Flagged      bool    `json:"flagged"`
	Severity     string  `json:"severity"`

	// 当前数值所依据的版本 / 快照与签名。
	BudgetVersionID  string `json:"budgetVersionId"`
	ActualSnapshotID string `json:"actualSnapshotId"`
	BasisKey         string `json:"basisKey"`

	// 本地 mock 模型生成的可能原因与待核实事项（可重新生成）。
	Analysis *ModelOutput `json:"analysis,omitempty"`

	// 财务人员手工编辑的原因说明；重算时保留，依据变化后标过期。
	Note            string     `json:"note"`
	NoteEditor      string     `json:"noteEditor,omitempty"`
	NoteUpdatedAt   *time.Time `json:"noteUpdatedAt,omitempty"`
	NoteStale       bool       `json:"noteStale"`
	NoteStaleReason string     `json:"noteStaleReason,omitempty"`

	// 处理状态与当前完成信息（重算导致依据过期时回到 open，
	// 但 LastConfirmation / Confirmations 中的历史确认保留）。
	Status      string     `json:"status"`
	CompletedBy string     `json:"completedBy,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`

	LastConfirmation *Confirmation  `json:"lastConfirmation,omitempty"`
	Confirmations    []Confirmation `json:"confirmations,omitempty"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AuditEvent 记录页面上的关键操作，便于追溯。
type AuditEvent struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target,omitempty"`
	Detail string    `json:"detail,omitempty"`
}

// State 是 JSON 文件承载的全部状态。
type State struct {
	SchemaVersion int    `json:"schemaVersion"`
	Currency      string `json:"currency"`

	Accounts               []Account        `json:"accounts"`
	Threshold              Threshold        `json:"threshold"`
	BudgetVersions         []BudgetVersion  `json:"budgetVersions"`
	ActiveBudgetVersionID  string           `json:"activeBudgetVersionId"`
	ActualSnapshots        []ActualSnapshot `json:"actualSnapshots"`
	ActiveActualSnapshotID string           `json:"activeActualSnapshotId"`
	ActualStack            []string         `json:"actualStack"`
	RefreshBatches         []RefreshBatch   `json:"refreshBatches"`
	RefreshSeq             int              `json:"refreshSeq"`

	Records map[string]*VarianceRecord `json:"records"`
	Audits  []AuditEvent               `json:"audits"`
}

// SeedFile 是 data/seed.json 的结构，首次启动时用于初始化 State。
type SeedFile struct {
	SchemaVersion          int              `json:"schemaVersion"`
	Currency               string           `json:"currency"`
	Accounts               []Account        `json:"accounts"`
	Threshold              Threshold        `json:"threshold"`
	BudgetVersions         []BudgetVersion  `json:"budgetVersions"`
	ActiveBudgetVersionID  string           `json:"activeBudgetVersionId"`
	ActualSnapshots        []ActualSnapshot `json:"actualSnapshots"`
	ActiveActualSnapshotID string           `json:"activeActualSnapshotId"`
	ActualStack            []string         `json:"actualStack"`
	RefreshBatches         []RefreshBatch   `json:"refreshBatches"`
}

// ToState 把种子转换为运行时状态（尚无差异记录）。
func (s SeedFile) ToState() *State {
	stack := s.ActualStack
	if len(stack) == 0 && s.ActiveActualSnapshotID != "" {
		stack = []string{s.ActiveActualSnapshotID}
	}
	return &State{
		SchemaVersion:          s.SchemaVersion,
		Currency:               s.Currency,
		Accounts:               s.Accounts,
		Threshold:              s.Threshold,
		BudgetVersions:         s.BudgetVersions,
		ActiveBudgetVersionID:  s.ActiveBudgetVersionID,
		ActualSnapshots:        s.ActualSnapshots,
		ActiveActualSnapshotID: s.ActiveActualSnapshotID,
		ActualStack:            stack,
		RefreshBatches:         s.RefreshBatches,
		Records:                map[string]*VarianceRecord{},
		Audits:                 []AuditEvent{},
	}
}
