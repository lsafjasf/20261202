package model

import "time"

const (
	MaterialActive    = "active"
	MaterialArchived  = "archived"
	MaterialWithdrawn = "withdrawn"
)

const (
	SuggestionTitle    = "title"
	SuggestionQuestion = "question"
	SuggestionMaterial = "material"
)

const (
	TaskPending = "pending"
	TaskMerged  = "merged"
)

type MaterialVersion struct {
	Version   string    `json:"version"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

type Material struct {
	ID             string            `json:"id"`
	Title          string            `json:"title"`
	Summary        string            `json:"summary"`
	Tags           []string          `json:"tags"`
	Status         string            `json:"status"`
	CurrentVersion string            `json:"currentVersion"`
	Versions       []MaterialVersion `json:"versions"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

type SourceRef struct {
	MaterialID string   `json:"materialId"`
	Title      string   `json:"title"`
	Version    string   `json:"version"`
	Tags       []string `json:"tags"`
}

type Suggestion struct {
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Content     string      `json:"content"`
	Relevance   int         `json:"relevance,omitempty"`
	Sources     []SourceRef `json:"sources"`
	Stale       bool        `json:"stale"`
	StaleReason string      `json:"staleReason,omitempty"`
	Generation  int         `json:"generation"`
}

type Generation struct {
	Number      int          `json:"number"`
	CreatedAt   time.Time    `json:"createdAt"`
	Reason      string       `json:"reason"`
	Suggestions []Suggestion `json:"suggestions"`
}

type BriefingEvent struct {
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
	Detail string    `json:"detail"`
}

type Briefing struct {
	ID          string          `json:"id"`
	Keyword     string          `json:"keyword"`
	Audience    string          `json:"audience"`
	Generation  int             `json:"generation"`
	Suggestions []Suggestion    `json:"suggestions"`
	History     []Generation    `json:"history"`
	Events      []BriefingEvent `json:"events"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

type Task struct {
	ID           string      `json:"id"`
	BriefingID   string      `json:"briefingId"`
	SuggestionID string      `json:"suggestionId"`
	Kind         string      `json:"kind"`
	Content      string      `json:"content"`
	Sources      []SourceRef `json:"sources"`
	Status       string      `json:"status"`
	Note         string      `json:"note,omitempty"`
	CreatedAt    time.Time   `json:"createdAt"`
	MergedAt     *time.Time  `json:"mergedAt,omitempty"`
}
