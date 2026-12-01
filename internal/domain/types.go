package domain

// Status is the lifecycle state of an expense row.
type Status string

const (
	StatusPending   Status = "pending"   // suggestion produced, awaiting review
	StatusConfirmed Status = "confirmed" // locked; evidence preserved
	StatusSplit     Status = "split"     // parent row replaced by split children
	StatusReversed  Status = "reversed"  // parent row offset by a refund
)

// TxnType distinguishes normal expenses from reversals and split pieces.
type TxnType string

const (
	TxnExpense TxnType = "expense"
	TxnSplit   TxnType = "split"
	TxnRefund  TxnType = "refund"
)

// Source records how the current suggestion was produced.
type Source string

const (
	SourceMock     Source = "mock"
	SourceManual   Source = "manual"
	SourceMerchant Source = "merchant_rule"
	SourceKeyword  Source = "keyword_rule"
	SourceBudget   Source = "budget_rule"
)

// Suggestion is the classification proposed for a row.
type Suggestion struct {
	Category string  `json:"category"`
	Project  string  `json:"project"`
	Basis    string  `json:"basis"`
	Reason   string  `json:"reason"`
	Source   Source  `json:"source"`
	Score    float64 `json:"score"`
	RuleVer  string  `json:"ruleVersion"`
}

// Evidence is the immutable audit snapshot captured when a row is confirmed.
type Evidence struct {
	Snapshot      Suggestion `json:"snapshot"`
	InputHash     string     `json:"inputHash"`
	ConfirmedAt   string     `json:"confirmedAt"`
	ConfirmBatch  string     `json:"confirmBatch"`
	ManualEdit    bool       `json:"manualEdit"`
	OriginalMerch string     `json:"originalMerchant"`
	OriginalDesc  string     `json:"originalDesc"`
	OriginalAmt   float64    `json:"originalAmount"`
}

// Row is a single imported expense record and its working state.
type Row struct {
	ID         string       `json:"id"`
	Merchant   string       `json:"merchant"`
	Desc       string       `json:"desc"`
	Amount     float64      `json:"amount"`
	Currency   string       `json:"currency"`
	Date       string       `json:"date"`
	TxnType    TxnType      `json:"txnType"`
	Status     Status       `json:"status"`
	Suggestion Suggestion   `json:"suggestion"`
	History    []Suggestion `json:"history,omitempty"`
	Evidence   *Evidence    `json:"evidence,omitempty"`
	ParentID   string       `json:"parentId,omitempty"`
	ChildIDs   []string     `json:"childIds,omitempty"`
	RefundIDs  []string     `json:"refundIds,omitempty"`
	RefundOfID string       `json:"refundOfId,omitempty"`
	BatchIDs   []string     `json:"batchIds,omitempty"`
	UpdatedAt  string       `json:"updatedAt"`
}

// LowConfidence reports whether the row needs separate review.
func (r *Row) LowConfidence(threshold float64) bool {
	return r.Status == StatusPending && r.Suggestion.Score < threshold
}

// Locked means its classification must survive splits, refunds and rule changes.
func (r *Row) Locked() bool {
	return r.Status == StatusConfirmed
}

// ConfirmBatch groups the rows confirmed together so the batch can be undone.
type ConfirmBatch struct {
	ID        string   `json:"id"`
	RowIDs    []string `json:"rowIds"`
	CreatedAt string   `json:"createdAt"`
	Undone    bool     `json:"undone"`
	Note      string   `json:"note,omitempty"`
}

// MerchantRule maps an exact or fuzzy merchant name to a fixed category/project.
type MerchantRule struct {
	Name     string  `json:"name"`
	Contains string  `json:"contains"`
	Category string  `json:"category"`
	Project  string  `json:"project"`
	Score    float64 `json:"score"`
}

// KeywordRule maps a description/merchant keyword to a category/project.
type KeywordRule struct {
	Keyword  string  `json:"keyword"`
	Category string  `json:"category"`
	Project  string  `json:"project"`
	Score    float64 `json:"score"`
}

// BudgetRule maps an amount threshold to a budget category/project.
type BudgetRule struct {
	MinAmount float64 `json:"minAmount"`
	Category  string  `json:"category"`
	Project   string  `json:"project"`
	Score     float64 `json:"score"`
}

// RuleSet is the versioned rule configuration used by the local classifier.
type RuleSet struct {
	Version       string         `json:"version"`
	UpdatedAt     string         `json:"updatedAt"`
	MerchantRules []MerchantRule `json:"merchantRules"`
	KeywordRules  []KeywordRule  `json:"keywordRules"`
	BudgetRules   []BudgetRule   `json:"budgetRules"`
}
