package main

import "time"

// Role 标识模型在一次仲裁中的角色。
type Role string

const (
	RolePrimary Role = "primary"
	RoleBackup  Role = "backup"
)

// ClaimStatus 是事实主张比对后的仲裁状态。
type ClaimStatus string

const (
	// ClaimAgree 表示双方对同一主张给出了等价结论。
	ClaimAgree ClaimStatus = "agree"
	// ClaimConflict 表示双方对同一主张给出了互相矛盾的结论。
	ClaimConflict ClaimStatus = "conflict"
	// ClaimMissing 表示主张只出现在其中一方的输出中。
	ClaimMissing ClaimStatus = "missing"
)

// CaseStatus 是仲裁单整体状态。
type CaseStatus string

const (
	CasePending   CaseStatus = "pending"
	CaseFinalized CaseStatus = "finalized"
)

// FactClaim 是统一 Schema 下的单条事实主张。
// 主张以 Subject + Predicate 作为跨模型对齐的稳定键，Object 为结论值。
type FactClaim struct {
	ID        string `json:"id"`
	Subject   string `json:"subject"`
	Predicate string `json:"predicate"`
	Object    string `json:"object"`
	Source    Role   `json:"source"`
}

// ModelResponse 是一次模型调用经过统一 Schema 解析后的结果。
type ModelResponse struct {
	Round      int         `json:"round"`
	Role       Role        `json:"role"`
	Model      string      `json:"model"`
	Version    string      `json:"version"`
	RawText    string      `json:"raw_text"`
	Summary    string      `json:"summary"`
	Claims     []FactClaim `json:"claims"`
	TokensIn   int         `json:"tokens_in"`
	TokensOut  int         `json:"tokens_out"`
	CostUSD    float64     `json:"cost_usd"`
	LatencyMS  int64       `json:"latency_ms"`
	AnsweredAt time.Time   `json:"answered_at"`
}

// ComparisonEntry 是一条主张在两个模型之间的比对结果。
type ComparisonEntry struct {
	Key       string      `json:"key"`
	Subject   string      `json:"subject"`
	Predicate string      `json:"predicate"`
	Status    ClaimStatus `json:"status"`
	Primary   *FactClaim  `json:"primary,omitempty"`
	Backup    *FactClaim  `json:"backup,omitempty"`
	// Adopted 记录该主张被采纳的一方；空字符串表示尚未决定。
	Adopted Role   `json:"adopted,omitempty"`
	Note    string `json:"note,omitempty"`
}

// Arbitration 记录最终仲裁信息。
type Arbitration struct {
	Decided     bool      `json:"decided"`
	Responsible Role      `json:"responsible,omitempty"`
	Arbitrator  string    `json:"arbitrator,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	FinalAnswer string    `json:"final_answer,omitempty"`
	DecidedAt   time.Time `json:"decided_at,omitempty"`
}

// Case 是一次多模型一致性仲裁的完整状态。
type Case struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Prompt      string            `json:"prompt"`
	Scenario    string            `json:"scenario"`
	Status      CaseStatus        `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	Primary     []ModelResponse   `json:"primary_responses"`
	Backup      []ModelResponse   `json:"backup_responses"`
	Comparison  []ComparisonEntry `json:"comparison"`
	Arbitration Arbitration       `json:"arbitration"`
	// CostTotal 是双方所有轮次调用成本的累计，便于列表页直接展示。
	CostTotal float64 `json:"cost_total"`
}

// LatestPrimary 与 LatestBackup 返回各模型当前生效（最新一轮）的响应。
func (c *Case) LatestPrimary() *ModelResponse {
	if len(c.Primary) == 0 {
		return nil
	}
	return &c.Primary[len(c.Primary)-1]
}

func (c *Case) LatestBackup() *ModelResponse {
	if len(c.Backup) == 0 {
		return nil
	}
	return &c.Backup[len(c.Backup)-1]
}
