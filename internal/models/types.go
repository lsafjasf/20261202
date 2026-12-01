package models

// Evidence 是一条反馈证据。同一反馈跨渠道重复上报时，按渠道合并证据。
type Evidence struct {
	Channel string   `json:"channel"`
	Excerpt string   `json:"excerpt"`
	UserIDs []string `json:"user_ids"`
	Count   int      `json:"count"`
	FirstAt string   `json:"first_at"`
	LastAt  string   `json:"last_at"`
}

// Feedback 是去重合并后的用户反馈。
type Feedback struct {
	ID              string     `json:"id"`
	Fingerprint     string     `json:"fingerprint"`
	Content         string     `json:"content"`
	PrimaryChannel  string     `json:"primary_channel"`
	Status          string     `json:"status"` // new / in_review / converted
	Evidence        []Evidence `json:"evidence"`
	SubmissionCount int        `json:"submission_count"`
	AffectedUserIDs []string   `json:"affected_user_ids"`
	CardID          string     `json:"card_id,omitempty"`
	FirstAt         string     `json:"first_at"`
	LastAt          string     `json:"last_at"`
}

// CardVersion 记录需求卡的一个历史版本。
// 需求优先级或负责人变化时，必须保留变化前的旧版本及其依据。
type CardVersion struct {
	Version       int          `json:"version"`
	Reason        string       `json:"reason"` // created / priority_change / owner_change
	ChangedFields []string     `json:"changed_fields"`
	EvidenceBasis string       `json:"evidence_basis"`
	Snapshot      CardSnapshot `json:"snapshot"`
	CreatedAt     string       `json:"created_at"`
}

// CardSnapshot 是需求卡字段的只读快照（不嵌套历史，避免无限膨胀）。
type CardSnapshot struct {
	ProblemDescription string   `json:"problem_description"`
	AffectedUsers      string   `json:"affected_users"`
	Evidence           []string `json:"evidence"`
	ExpectedOutcome    string   `json:"expected_outcome"`
	Priority           string   `json:"priority"`
	Owner              string   `json:"owner"`
	PendingFields      []string `json:"pending_fields"`
}

// ReqCard 是由反馈生成、经产品经理确认后进入需求池的需求卡。
type ReqCard struct {
	ID                 string          `json:"id"`
	FeedbackID         string          `json:"feedback_id"`
	ProblemDescription string          `json:"problem_description"`
	AffectedUsers      string          `json:"affected_users"`
	Evidence           []string        `json:"evidence"`
	ExpectedOutcome    string          `json:"expected_outcome"`
	Priority           string          `json:"priority"` // P0/P1/P2/P3
	Owner              string          `json:"owner"`
	PendingFields      map[string]bool `json:"pending_fields"`
	InPool             bool            `json:"in_pool"`
	History            []CardVersion   `json:"history"`
	CreatedAt          string          `json:"created_at"`
	UpdatedAt          string          `json:"updated_at"`
}

// Snapshot 导出当前需求卡的字段快照。
func (c *ReqCard) Snapshot() CardSnapshot {
	pending := make([]string, 0, len(c.PendingFields))
	for field, ok := range c.PendingFields {
		if ok {
			pending = append(pending, field)
		}
	}
	evidence := append([]string(nil), c.Evidence...)
	return CardSnapshot{
		ProblemDescription: c.ProblemDescription,
		AffectedUsers:      c.AffectedUsers,
		Evidence:           evidence,
		ExpectedOutcome:    c.ExpectedOutcome,
		Priority:           c.Priority,
		Owner:              c.Owner,
		PendingFields:      pending,
	}
}
