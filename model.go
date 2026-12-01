package main

import "time"

// Goal 绩效目标
type Goal struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	PeriodStart string `json:"periodStart"` // YYYY-MM-DD
	PeriodEnd   string `json:"periodEnd"`
}

// Achievement 成果记录
type Achievement struct {
	ID           string `json:"id"`
	GoalID       string `json:"goalId"`
	Title        string `json:"title"`
	Detail       string `json:"detail"`
	Date         string `json:"date"`                   // YYYY-MM-DD
	SupersededBy string `json:"supersededBy,omitempty"` // 被更新成果取代时指向新成果 ID
}

// Feedback 反馈记录
type Feedback struct {
	ID        string `json:"id"`
	GoalID    string `json:"goalId"`
	Author    string `json:"author"`
	Date      string `json:"date"`
	Text      string `json:"text"`
	Sentiment string `json:"sentiment"` // positive / neutral / negative
}

// EvidenceRef 评价语句引用的证据
type EvidenceRef struct {
	Kind  string `json:"kind"` // achievement / feedback / example
	ID    string `json:"id"`
	Note  string `json:"note,omitempty"`
	Stale bool   `json:"stale,omitempty"` // 过期成果标记
}

// Statement 草稿中的一条评价判断
type Statement struct {
	ID          string        `json:"id"`
	GoalID      string        `json:"goalId,omitempty"`
	Text        string        `json:"text"`
	Evidence    []EvidenceRef `json:"evidence"`
	Unsupported bool          `json:"unsupported"`        // 缺少证据的判断
	EditedBy    string        `json:"editedBy,omitempty"` // model / manager
}

// Example 管理者补充的实例
type Example struct {
	ID      string `json:"id"`
	GoalID  string `json:"goalId,omitempty"`
	Text    string `json:"text"`
	AddedAt string `json:"addedAt"`
}

// DraftVersion 草稿的一个历史版本
type DraftVersion struct {
	Version    int         `json:"version"`
	Statements []Statement `json:"statements"`
	Examples   []Example   `json:"examples"`
	Note       string      `json:"note,omitempty"`
	SavedAt    time.Time   `json:"savedAt"`
}

// Draft 评价草稿（含全部历史版本）
type Draft struct {
	ID           string         `json:"id"`
	EmployeeName string         `json:"employeeName"`
	Period       string         `json:"period"`
	GoalIDs      []string       `json:"goalIds"`
	Versions     []DraftVersion `json:"versions"`
	CreatedAt    time.Time      `json:"createdAt"`
}

// Latest 返回最新版本
func (d *Draft) Latest() *DraftVersion {
	if len(d.Versions) == 0 {
		return nil
	}
	return &d.Versions[len(d.Versions)-1]
}
