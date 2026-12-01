package model

import "time"

// MatchEvidence is one article-to-topic match with its inclusion basis.
type MatchEvidence struct {
	ArticleID     string   `json:"articleId"`
	Title         string   `json:"title"`
	Source        string   `json:"source"`
	BatchID       string   `json:"batchId"`
	HitKeywords   []string `json:"hitKeywords"`
	Basis         string   `json:"basis"`
	Excluded      bool     `json:"excluded"`
	ExcludeReason string   `json:"excludeReason,omitempty"`
}

// Advice is the (mock) model output for one topic or the whole report.
type Advice struct {
	Model         string    `json:"model"`
	Kind          string    `json:"kind"` // topic | overall
	Suggestion    string    `json:"suggestion"`
	Actions       []string  `json:"actions"`
	PromptPreview string    `json:"promptPreview"`
	Tokens        int       `json:"tokens"`
	LatencyMS     int       `json:"latencyMs"`
	GeneratedAt   time.Time `json:"generatedAt"`
}

// TopicReport is the analysis result for one topic in a report snapshot.
type TopicReport struct {
	TopicID         string           `json:"topicId"`
	Name            string           `json:"name"`
	Department      string           `json:"department"`
	Kind            string           `json:"kind"`
	LifecycleStatus string           `json:"lifecycleStatus"`
	Classification  string           `json:"classification"` // sufficient | sparse | missing | na
	Keywords        []string         `json:"keywords"`
	Count           int              `json:"count"`
	CandidateCount  int              `json:"candidateCount"`
	Threshold       int              `json:"threshold"`
	Matches         []MatchEvidence  `json:"matches"`
	ExcludedMatches []MatchEvidence  `json:"excludedMatches"`
	NAReason        string           `json:"naReason,omitempty"`
	Sources         []TopicSourceRef `json:"sources,omitempty"`
	ParentID        string           `json:"parentId,omitempty"`
	Advice          *Advice          `json:"advice,omitempty"`
}

// ReportSummary holds the headline counts.
type ReportSummary struct {
	TotalActive      int `json:"totalActive"`
	Sufficient       int `json:"sufficient"`
	Sparse           int `json:"sparse"`
	Missing          int `json:"missing"`
	NotApplicable    int `json:"notApplicable"`
	TotalArticles    int `json:"totalArticles"`
	IncludedArticles int `json:"includedArticles"`
	ExcludedArticles int `json:"excludedArticles"`
}

// Report is an immutable, self-contained snapshot of one recomputation.
type Report struct {
	ID            string            `json:"id"`
	Seq           int               `json:"seq"`
	CreatedAt     time.Time         `json:"createdAt"`
	Trigger       string            `json:"trigger"`
	TriggerDetail string            `json:"triggerDetail"`
	Revision      int               `json:"revision"`
	Settings      Settings          `json:"settings"`
	Summary       ReportSummary     `json:"summary"`
	OverallAdvice *Advice           `json:"overallAdvice,omitempty"`
	Topics        []TopicReport     `json:"topics"`
	ModelCalls    []ModelCallRecord `json:"modelCalls"`
}

// ModelCallRecord is an auditable record of one local mock model invocation.
type ModelCallRecord struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Model     string    `json:"model"`
	Purpose   string    `json:"purpose"`
	Prompt    string    `json:"prompt"`
	Output    string    `json:"output"`
	Tokens    int       `json:"tokens"`
	LatencyMS int       `json:"latencyMs"`
}

// Classification constants.
const (
	ClassSufficient = "sufficient"
	ClassSparse     = "sparse"
	ClassMissing    = "missing"
	ClassNA         = "na"
)

// Topic lifecycle status constants.
const (
	StatusActive   = "active"
	StatusMerged   = "merged"
	StatusSplit    = "split"
	StatusNA       = "not_applicable"
	StatusReverted = "reverted"
)
