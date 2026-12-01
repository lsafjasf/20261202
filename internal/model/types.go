package model

import "time"

// Settings controls the gap-classification scope and thresholds.
type Settings struct {
	// SufficientThreshold is the minimum number of included articles a topic
	// needs to be classified as "covered sufficiently".
	SufficientThreshold int `json:"sufficientThreshold"`
}

// Article is an imported existing article title.
type Article struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Source        string     `json:"source"`
	BatchID       string     `json:"batchId"`
	Excluded      bool       `json:"excluded"`
	ExcludeReason string     `json:"excludeReason,omitempty"`
	ExcludedAt    *time.Time `json:"excludedAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// TopicSourceRef is an immutable snapshot of a topic's identity at the time a
// merge/split happens, so cross-department origins stay traceable.
type TopicSourceRef struct {
	TopicID    string `json:"topicId"`
	Name       string `json:"name"`
	Department string `json:"department"`
}

// Topic is a planned content topic. Status values:
// active | merged | split | not_applicable | reverted.
type Topic struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Department string           `json:"department"`
	Keywords   []string         `json:"keywords"`
	Kind       string           `json:"kind"` // planned | merged | split-child
	Status     string           `json:"status"`
	NAReason   string           `json:"naReason,omitempty"`
	ParentID   string           `json:"parentId,omitempty"`
	MergedInto string           `json:"mergedInto,omitempty"`
	SplitInto  []string         `json:"splitInto,omitempty"`
	Sources    []TopicSourceRef `json:"sources,omitempty"`
	MergeOpID  string           `json:"mergeOpId,omitempty"`
	SplitOpID  string           `json:"splitOpId,omitempty"`
	CreatedAt  time.Time        `json:"createdAt"`
	UpdatedAt  time.Time        `json:"updatedAt"`
}

// AuditEntry is an append-only trace of every operator/system action and the
// basis (reason / evidence) behind it.
type AuditEntry struct {
	ID         string    `json:"id"`
	Seq        int       `json:"seq"`
	At         time.Time `json:"at"`
	Actor      string    `json:"actor"`
	Action     string    `json:"action"`
	EntityType string    `json:"entityType"`
	EntityID   string    `json:"entityId"`
	Summary    string    `json:"summary"`
	Basis      string    `json:"basis,omitempty"`
	Detail     any       `json:"detail,omitempty"`
}

// MergeOp records a cross-department topic merge together with the preserved
// source topics and the report produced by the recompute.
type MergeOp struct {
	ID             string           `json:"id"`
	Seq            int              `json:"seq"`
	CreatedAt      time.Time        `json:"createdAt"`
	Operator       string           `json:"operator"`
	Reason         string           `json:"reason,omitempty"`
	SourceTopicIDs []string         `json:"sourceTopicIds"`
	Sources        []TopicSourceRef `json:"sources"`
	MergedTopicID  string           `json:"mergedTopicId"`
	MergedName     string           `json:"mergedName"`
	Department     string           `json:"department"`
	Keywords       []string         `json:"keywords"`
	Undone         bool             `json:"undone"`
	UndoneAt       *time.Time       `json:"undoneAt,omitempty"`
	UndoReason     string           `json:"undoReason,omitempty"`
	ReportID       string           `json:"reportId"`
	UndoReportID   string           `json:"undoReportId,omitempty"`
}

// Assignment records how an article was attributed to a split child topic and
// why — the inclusion/exclusion basis for split traceability.
type Assignment struct {
	ArticleID    string   `json:"articleId"`
	Title        string   `json:"title"`
	Decision     string   `json:"decision"` // assigned | ambiguous | unassigned
	ChildTopicID string   `json:"childTopicId,omitempty"`
	ChildName    string   `json:"childName,omitempty"`
	HitKeywords  []string `json:"hitKeywords,omitempty"`
	Reason       string   `json:"reason"`
}

// SplitOp records a topic split, its children and every article assignment.
type SplitOp struct {
	ID               string           `json:"id"`
	Seq              int              `json:"seq"`
	CreatedAt        time.Time        `json:"createdAt"`
	Operator         string           `json:"operator"`
	Reason           string           `json:"reason,omitempty"`
	ParentTopicID    string           `json:"parentTopicId"`
	ParentName       string           `json:"parentName"`
	ParentDepartment string           `json:"parentDepartment"`
	ChildIDs         []string         `json:"childIds"`
	Children         []TopicSourceRef `json:"children"`
	Assignments      []Assignment     `json:"assignments"`
	Undone           bool             `json:"undone"`
	UndoneAt         *time.Time       `json:"undoneAt,omitempty"`
	UndoReason       string           `json:"undoReason,omitempty"`
	ReportID         string           `json:"reportId"`
	UndoReportID     string           `json:"undoReportId,omitempty"`
}

// ReportIndexEntry is the index row for an immutable report snapshot file.
type ReportIndexEntry struct {
	ID            string        `json:"id"`
	Seq           int           `json:"seq"`
	File          string        `json:"file"`
	CreatedAt     time.Time     `json:"createdAt"`
	Trigger       string        `json:"trigger"`
	TriggerDetail string        `json:"triggerDetail"`
	Revision      int           `json:"revision"`
	Summary       ReportSummary `json:"summary"`
}

// State is the full JSON-persisted workspace state.
type State struct {
	Revision       int                `json:"revision"`
	Settings       Settings           `json:"settings"`
	Articles       []Article          `json:"articles"`
	Topics         []Topic            `json:"topics"`
	MergeOps       []MergeOp          `json:"mergeOps"`
	SplitOps       []SplitOp          `json:"splitOps"`
	Audit          []AuditEntry       `json:"audit"`
	Reports        []ReportIndexEntry `json:"reports"`
	LatestReportID string             `json:"latestReportId"`
	SeqCounter     int                `json:"seqCounter"`
}

// NewState returns an empty state with default settings.
func NewState() *State {
	return &State{
		Settings: Settings{SufficientThreshold: 3},
		Articles: []Article{},
		Topics:   []Topic{},
		MergeOps: []MergeOp{},
		SplitOps: []SplitOp{},
		Audit:    []AuditEntry{},
		Reports:  []ReportIndexEntry{},
	}
}
