package main

import "time"

type traceFile struct {
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
	Tasks     []task    `json:"tasks"`
}

type task struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Goal      string `json:"goal"`
	Status    string `json:"status"`
	Agent     string `json:"agent"`
	Model     string `json:"model"`
	Trigger   string `json:"trigger"`
	StartedAt string `json:"startedAt"`
	EndedAt   string `json:"endedAt"`
	Calls     []call `json:"calls"`
}

type call struct {
	ID              string         `json:"id"`
	ParentID        string         `json:"parentId,omitempty"`
	Label           string         `json:"label"`
	Tool            string         `json:"tool"`
	Category        string         `json:"category"`
	Status          string         `json:"status"`
	StartedAt       string         `json:"startedAt"`
	DurationMS      int64          `json:"durationMs"`
	Permission      permission     `json:"permission"`
	Params          map[string]any `json:"params"`
	ReturnStatus    string         `json:"returnStatus"`
	ReturnSummary   string         `json:"returnSummary"`
	Error           string         `json:"error,omitempty"`
	SideEffects     []string       `json:"sideEffects"`
	Relation        *relation      `json:"relation,omitempty"`
	Impacts         []impact       `json:"impacts,omitempty"`
	MaskedFields    []string       `json:"maskedFields,omitempty"`
	ParamSummary    string         `json:"paramSummary,omitempty"`
	ChildCount      int            `json:"childCount,omitempty"`
	RelationLabel   string         `json:"relationLabel,omitempty"`
	RelationOrigin  string         `json:"relationOrigin,omitempty"`
	OriginNodeIndex int            `json:"originNodeIndex,omitempty"`
}

type permission struct {
	Scope     string `json:"scope"`
	Mode      string `json:"mode"`
	GrantedBy string `json:"grantedBy"`
	Resource  string `json:"resource"`
	Risk      string `json:"risk"`
}

type relation struct {
	Type         string `json:"type"`
	OriginCallID string `json:"originCallId"`
	Reason       string `json:"reason"`
}

type impact struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Label  string `json:"label"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

type callView struct {
	call
	Children []*callView `json:"children"`
}

type taskView struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	Goal           string         `json:"goal"`
	Status         string         `json:"status"`
	Agent          string         `json:"agent"`
	Model          string         `json:"model"`
	Trigger        string         `json:"trigger"`
	StartedAt      string         `json:"startedAt"`
	EndedAt        string         `json:"endedAt"`
	DurationMS     int64          `json:"durationMs"`
	CallCount      int            `json:"callCount"`
	FailureCount   int            `json:"failureCount"`
	RetryCount     int            `json:"retryCount"`
	FallbackCount  int            `json:"fallbackCount"`
	Compensation   int            `json:"compensationCount"`
	SideEffectKeys []string       `json:"sideEffectKeys"`
	MaskedCount    int            `json:"maskedCount"`
	ImpactSummary  impactSummary  `json:"impactSummary"`
	Calls          []*callView    `json:"calls"`
	AllCalls       []call         `json:"allCalls"`
	RelatedTasks   []taskRelation `json:"relatedTasks,omitempty"`
}

type impactSummary struct {
	Files    int `json:"files"`
	Records  int `json:"records"`
	External int `json:"external"`
	Failed   int `json:"failed"`
}

type taskRelation struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

type overview struct {
	Tasks       []*taskView   `json:"tasks"`
	Stats       overviewStats `json:"stats"`
	GeneratedAt string        `json:"generatedAt"`
	DataVersion int           `json:"dataVersion"`
}

type overviewStats struct {
	TaskCount      int   `json:"taskCount"`
	CallCount      int   `json:"callCount"`
	FailureCount   int   `json:"failureCount"`
	DegradedCount  int   `json:"degradedCount"`
	AffectedTotal  int   `json:"affectedTotal"`
	AverageLatency int64 `json:"averageLatency"`
}

type apiError struct {
	Error string `json:"error"`
}
