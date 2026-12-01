// Package domain defines the core records of the personal focus review app.
//
// All persistence is JSON files (see internal/store). The analysis model is a
// deterministic local mock (see internal/analyze); no network or external
// services are involved.
package domain

// Interruption is one interruption reason attached to a focus session.
// RawReason keeps the user's original wording forever; ReasonKey/Label are
// the normalized merge view produced by the mock analyzer.
type Interruption struct {
	RawReason string `json:"rawReason"`
	ReasonKey string `json:"reasonKey,omitempty"`
	Label     string `json:"label,omitempty"`
	Count     int    `json:"count"`
	Note      string `json:"note,omitempty"`
}

// FocusSession is one recorded focus block (the raw original record).
type FocusSession struct {
	ID            string         `json:"id"`
	WeekID        string         `json:"weekId"`
	Date          string         `json:"date"` // YYYY-MM-DD
	TaskID        string         `json:"taskId"`
	TaskName      string         `json:"taskName"`
	TaskVersion   string         `json:"taskVersion"`
	PlannedMin    int            `json:"plannedMin"`
	ActualMin     int            `json:"actualMin"`
	Interruptions []Interruption `json:"interruptions"`
	Analysis      *Analysis      `json:"analysis,omitempty"`
	RuleVersion   string         `json:"ruleVersion"`
	CreatedAt     string         `json:"createdAt"`
	UpdatedAt     string         `json:"updatedAt"`
}

// ReasonStat is an aggregated interruption reason.
type ReasonStat struct {
	ReasonKey  string   `json:"reasonKey"`
	Label      string   `json:"label"`
	Count      int      `json:"count"`
	Sessions   int      `json:"sessions"`
	RawReasons []string `json:"rawReasons,omitempty"`
}

// Analysis is the mock model output for one focus session.
type Analysis struct {
	RuleVersion       string       `json:"ruleVersion"`
	PlannedMin        int          `json:"plannedMin"`
	ActualMin         int          `json:"actualMin"`
	DeviationMin      int          `json:"deviationMin"` // actual - planned
	DeviationPct      float64      `json:"deviationPct"` // (actual-planned)/planned*100
	AdherencePct      float64      `json:"adherencePct"` // actual/planned*100
	InterruptionCount int          `json:"interruptionCount"`
	Score             int          `json:"score"`
	TimeNote          string       `json:"timeNote"`
	CommonReasons     []ReasonStat `json:"commonReasons"`
	Suggestions       []string     `json:"suggestions"`
	DraftConclusion   string       `json:"draftConclusion"`
}

// WeekMetrics aggregates all sessions of one ISO week.
type WeekMetrics struct {
	WeekID            string       `json:"weekId"`
	StartDate         string       `json:"startDate"`
	EndDate           string       `json:"endDate"`
	SessionCount      int          `json:"sessionCount"`
	PlannedMin        int          `json:"plannedMin"`
	ActualMin         int          `json:"actualMin"`
	DeviationMin      int          `json:"deviationMin"`
	AdherencePct      float64      `json:"adherencePct"`
	InterruptionCount int          `json:"interruptionCount"`
	AvgInterruptions  float64      `json:"avgInterruptionsPerSession"`
	ReasonStats       []ReasonStat `json:"reasonStats"`
	Score             int          `json:"score"`
	RuleVersion       string       `json:"ruleVersion"`
}

// TaskVersionRef references one task version touched in a review.
type TaskVersionRef struct {
	TaskID      string `json:"taskId"`
	TaskName    string `json:"taskName"`
	TaskVersion string `json:"taskVersion"`
}

// WeeklyReview is the user-edited weekly conclusion saved to the JSON store.
type WeeklyReview struct {
	ID              string           `json:"id"`
	WeekID          string           `json:"weekId"`
	Title           string           `json:"title"`
	Conclusion      string           `json:"conclusion"`
	DraftConclusion string           `json:"draftConclusion,omitempty"`
	Adjustments     []string         `json:"adjustments"`
	SessionIDs      []string         `json:"sessionIds"`
	TaskVersions    []TaskVersionRef `json:"taskVersions"`
	Metrics         WeekMetrics      `json:"metrics"`
	Score           int              `json:"score"`
	RuleVersion     string           `json:"ruleVersion"`
	CreatedAt       string           `json:"createdAt"`
	UpdatedAt       string           `json:"updatedAt"`
}

// StoreData is the on-disk JSON document.
type StoreData struct {
	Sessions []FocusSession `json:"sessions"`
	Reviews  []WeeklyReview `json:"reviews"`
	Seq      int            `json:"seq"`
}
