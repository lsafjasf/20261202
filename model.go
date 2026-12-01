package main

import "time"

const (
	decisionActive     = "active"
	decisionReopened   = "reopened"
	decisionSuperseded = "superseded"

	actionOpen       = "open"
	actionInProgress = "in_progress"
	actionBlocked    = "blocked"
	actionDone       = "done"
	actionSuperseded = "superseded"

	taskOpen       = "open"
	taskInProgress = "in_progress"
	taskDone       = "done"
	taskCancelled  = "cancelled"
	taskSuperseded = "superseded"

	healthOnTrack    = "on_track"
	healthDueSoon    = "due_soon"
	healthOverdue    = "overdue"
	healthDone       = "done"
	healthBlocked    = "blocked"
	healthSuperseded = "superseded"
	healthReopened   = "reopened"
)

type State struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Revision      int64               `json:"revision"`
	UpdatedAt     time.Time           `json:"updatedAt"`
	Meeting       Meeting             `json:"meeting"`
	Decisions     []*Decision         `json:"decisions"`
	Actions       []*Action           `json:"actions"`
	FollowUps     []*FollowUp         `json:"followUps"`
	Events        []Event             `json:"events"`
	Recalcs       []RecalcRun         `json:"recalcs"`
	Derived       map[string]*Derived `json:"derived"`
}

type Meeting struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	StartedAt time.Time `json:"startedAt"`
	Attendees []string  `json:"attendees"`
}

type Decision struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Summary       string         `json:"summary"`
	Meeting       string         `json:"meeting"`
	Owner         string         `json:"owner"`
	Status        string         `json:"status"`
	SourceQuote   string         `json:"sourceQuote,omitempty"`
	DecidedAt     time.Time      `json:"decidedAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	Supersedes    []string       `json:"supersedes,omitempty"`
	SupersededBy  string         `json:"supersededBy,omitempty"`
	StatusHistory []StatusChange `json:"statusHistory"`
}

type Action struct {
	ID            string         `json:"id"`
	DecisionID    string         `json:"decisionId"`
	Title         string         `json:"title"`
	Owner         string         `json:"owner"`
	DueDate       string         `json:"dueDate"`
	Status        string         `json:"status"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	CompletedAt   *time.Time     `json:"completedAt,omitempty"`
	OwnerHistory  []OwnerChange  `json:"ownerHistory"`
	StatusHistory []StatusChange `json:"statusHistory"`
	Evidence      []Evidence     `json:"evidence"`
}

type FollowUp struct {
	ID            string         `json:"id"`
	DecisionID    string         `json:"decisionId"`
	ActionID      string         `json:"actionId"`
	Title         string         `json:"title"`
	Type          string         `json:"type"`
	Owner         string         `json:"owner"`
	DueDate       string         `json:"dueDate"`
	Status        string         `json:"status"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	StatusHistory []StatusChange `json:"statusHistory"`
}

type OwnerChange struct {
	From  string    `json:"from"`
	To    string    `json:"to"`
	At    time.Time `json:"at"`
	Actor string    `json:"actor"`
	Note  string    `json:"note,omitempty"`
}

type StatusChange struct {
	From   string    `json:"from"`
	To     string    `json:"to"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Reason string    `json:"reason"`
}

type Evidence struct {
	ID      string    `json:"id"`
	Summary string    `json:"summary"`
	Link    string    `json:"link,omitempty"`
	AddedBy string    `json:"addedBy"`
	At      time.Time `json:"at"`
}

type Event struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Kind       string    `json:"kind"`
	EntityType string    `json:"entityType"`
	EntityID   string    `json:"entityId"`
	Actor      string    `json:"actor"`
	Summary    string    `json:"summary"`
	Detail     string    `json:"detail,omitempty"`
	Revision   int64     `json:"revision"`
}

type RecalcRun struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Trigger    string    `json:"trigger"`
	Reason     string    `json:"reason"`
	Seeds      []string  `json:"seeds"`
	Affected   []string  `json:"affected"`
	Revision   int64     `json:"revision"`
	DurationMS int64     `json:"durationMs"`
}

type Derived struct {
	NodeID       string    `json:"nodeId"`
	Kind         string    `json:"kind"`
	Health       string    `json:"health"`
	Overdue      bool      `json:"overdue"`
	DaysToDue    int       `json:"daysToDue"`
	Progress     int       `json:"progress,omitempty"`
	Total        int       `json:"total,omitempty"`
	Attention    bool      `json:"attention"`
	CalculatedAt time.Time `json:"calculatedAt"`
}
