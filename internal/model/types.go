// Package model defines the domain types for the metric anomaly
// explanation workbench. All persisted state is represented by State.
package model

// Human decision states for a candidate cause. Re-verification must never
// overwrite a decision made by an analyst.
const (
	DecisionPending   = "pending"
	DecisionConfirmed = "confirmed"
	DecisionExcluded  = "excluded"
)

// Anomaly conclusion lifecycle.
const (
	AnomalyAnalyzing = "analyzing" // analysis in progress, no final conclusion
	AnomalyConcluded = "concluded" // analyst finished the conclusion
	AnomalyReopened  = "reopened"  // a later data/event change reopened it
)

// Reasons why a concluded anomaly is reopened.
const (
	ReopenDataBackfill   = "data_backfill"
	ReopenEventWithdrawn = "event_withdrawn"
	ReopenManual         = "manual"
)

// Event lifecycle.
const (
	EventActive    = "active"
	EventWithdrawn = "withdrawn"
)

// Evidence validity.
const (
	EvidenceActive  = "active"
	EvidenceInvalid = "invalid"
)

// Mock re-verification verdicts for a cause after data changes.
const (
	VerifySupported    = "supported"    // new data still supports the cause
	VerifyStrengthened = "strengthened" // new data strengthens the cause
	VerifyWeakened     = "weakened"     // new data weakens the cause
	VerifyContradicted = "contradicted" // new data contradicts the cause
	VerifyUncertain    = "uncertain"    // cannot tell from new data
)

// Point is one metric observation. Value is expressed in the metric unit.
type Point struct {
	T          string  `json:"t"`                    // RFC3339 with offset
	V          float64 `json:"v"`                    // observed value
	Anomaly    bool    `json:"anomaly,omitempty"`    // part of a detected anomaly
	Backfilled bool    `json:"backfilled,omitempty"` // corrected by a backfill
}

// Metric is a monitored business metric with its baseline and series.
type Metric struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Unit      string  `json:"unit"`
	Baseline  float64 `json:"baseline"`
	Direction string  `json:"direction"` // "down_bad" | "up_bad"
	Series    []Point `json:"series"`
}

// DimensionSlice is one value of a dimension breakdown inside the anomaly
// window (e.g. channel=微信支付).
type DimensionSlice struct {
	Name         string  `json:"name"`
	Value        float64 `json:"value"`
	Baseline     float64 `json:"baseline"`
	Delta        float64 `json:"delta"`        // value - baseline, in metric units
	Contribution float64 `json:"contribution"` // 0..1 share of the total impact
	Anomalous    bool    `json:"anomalous"`
	Note         string  `json:"note,omitempty"`
}

// Dimension is one breakdown axis (channel, payment method, ...).
type Dimension struct {
	Key    string           `json:"key"`
	Label  string           `json:"label"`
	Slices []DimensionSlice `json:"slices"`
}

// HistoryWindow is a past anomaly interval used for similarity matching.
// Profile is the normalized drop shape sampled over the window (8 buckets,
// drop in metric units / 10) used by the local mock similarity model.
type HistoryWindow struct {
	ID             string    `json:"id"`
	MetricID       string    `json:"metricId"`
	Title          string    `json:"title"`
	Start          string    `json:"start"`
	End            string    `json:"end"`
	DurationMin    int       `json:"durationMin"`
	Baseline       float64   `json:"baseline"`
	MinValue       float64   `json:"minValue"`
	Profile        []float64 `json:"profile"`
	Outcome        string    `json:"outcome"`
	ConfirmedCause string    `json:"confirmedCause"`
}

// SimilarInterval is a history window plus the mock similarity score.
type SimilarInterval struct {
	HistoryWindow
	Score   float64  `json:"score"`
	Reasons []string `json:"reasons"`
}

// Evidence is one piece of support for a candidate cause.
type Evidence struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"` // metric|dimension|event|log|pipeline|similar
	Title         string  `json:"title"`
	Detail        string  `json:"detail"`
	Source        string  `json:"source"`
	Ref           string  `json:"ref,omitempty"` // event id / dim:key:slice / point time
	Value         string  `json:"value,omitempty"`
	Strength      float64 `json:"strength"` // 0..1
	Status        string  `json:"status"`   // active | invalid
	InvalidReason string  `json:"invalidReason,omitempty"`
	UpdatedAt     string  `json:"updatedAt,omitempty"`
}

// CauseChange records one re-verification change on a cause.
type CauseChange struct {
	At      string `json:"at"`
	Trigger string `json:"trigger"` // data_backfill | event_withdrawn
	Kind    string `json:"kind"`    // evidence_value | evidence_invalid | confidence | verdict
	Summary string `json:"summary"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
}

// Cause is a candidate explanation for an anomaly. The Decision fields are
// human input and are preserved across every re-verification.
type Cause struct {
	ID                string     `json:"id"`
	Title             string     `json:"title"`
	Category          string     `json:"category"` // deploy|incident|traffic|data_quality|capacity
	Summary           string     `json:"summary"`
	Confidence        float64    `json:"confidence"`
	InitialConfidence float64    `json:"initialConfidence"`
	Evidence          []Evidence `json:"evidence"`
	LinkedEventIDs    []string   `json:"linkedEventIds,omitempty"`

	// Human decision (never touched by model re-verification).
	Decision     string `json:"decision"`
	DecisionNote string `json:"decisionNote,omitempty"`
	DecidedBy    string `json:"decidedBy,omitempty"`
	DecidedAt    string `json:"decidedAt,omitempty"`

	// Model re-verification state.
	VerifyState         string        `json:"verifyState"`
	VerifyNote          string        `json:"verifyNote,omitempty"`
	EvidenceChanged     bool          `json:"evidenceChanged"`
	EvidenceChangedAt   string        `json:"evidenceChangedAt,omitempty"`
	EvidenceFingerprint string        `json:"evidenceFingerprint"`
	Changes             []CauseChange `json:"changes,omitempty"`
}

// Note is an analyst annotation attached to an anomaly.
type Note struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

// ReopenRecord is an immutable entry in the anomaly reopen history.
type ReopenRecord struct {
	At      string `json:"at"`
	Trigger string `json:"trigger"`
	Actor   string `json:"actor"`
	Summary string `json:"summary"`
}

// Anomaly is one clicked abnormal time point together with its full
// explanation workspace.
type Anomaly struct {
	ID        string `json:"id"`
	MetricID  string `json:"metricId"`
	Title     string `json:"title"`
	Start     string `json:"start"`
	End       string `json:"end"`
	PointTime string `json:"pointTime"`
	Severity  string `json:"severity"` // high | medium | low

	Status        string         `json:"status"`
	ReopenReason  string         `json:"reopenReason,omitempty"`
	ReopenedAt    string         `json:"reopenedAt,omitempty"`
	ReopenSummary string         `json:"reopenSummary,omitempty"`
	Reopens       []ReopenRecord `json:"reopens,omitempty"`

	ConcludedAt       string `json:"concludedAt,omitempty"`
	ConcludedBy       string `json:"concludedBy,omitempty"`
	ConclusionSummary string `json:"conclusionSummary,omitempty"`

	ExpectedValue       float64 `json:"expectedValue"`
	DetectedActualValue float64 `json:"detectedActualValue"` // value at detection, frozen
	ActualValue         float64 `json:"actualValue"`         // value in current data
	DataVersion         int     `json:"dataVersion"`

	Dimensions []Dimension       `json:"dimensions"`
	Similar    []SimilarInterval `json:"similar"`
	Causes     []Cause           `json:"causes"`
	Notes      []Note            `json:"notes"`

	AnalysisModel string `json:"analysisModel"`
	AnalysisAt    string `json:"analysisAt"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// Event is an operational event (release, incident, campaign, pipeline
// job) that may serve as cause evidence. Events can be withdrawn.
type Event struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Type           string `json:"type"`
	Start          string `json:"start"`
	End            string `json:"end,omitempty"`
	Status         string `json:"status"`
	Source         string `json:"source"`
	Detail         string `json:"detail"`
	Impact         string `json:"impact,omitempty"`
	WithdrawnAt    string `json:"withdrawnAt,omitempty"`
	WithdrawReason string `json:"withdrawReason,omitempty"`
	WithdrawnBy    string `json:"withdrawnBy,omitempty"`
}

// PointChange records one metric value corrected by a backfill.
type PointChange struct {
	MetricID string  `json:"metricId"`
	T        string  `json:"t"`
	Before   float64 `json:"before"`
	After    float64 `json:"after"`
}

// SliceCorrection is a corrected dimension slice after backfill.
type SliceCorrection struct {
	DimensionKey string  `json:"dimensionKey"`
	SliceName    string  `json:"sliceName"`
	Value        float64 `json:"value"`
	Delta        float64 `json:"delta"`
	Note         string  `json:"note,omitempty"`
}

// BackfillRecord audits one data backfill / reprocessing run.
type BackfillRecord struct {
	ID                string            `json:"id"`
	Scenario          string            `json:"scenario"`
	Title             string            `json:"title"`
	At                string            `json:"at"`
	RangeStart        string            `json:"rangeStart"`
	RangeEnd          string            `json:"rangeEnd"`
	Summary           string            `json:"summary"`
	DataVersionFrom   int               `json:"dataVersionFrom"`
	DataVersionTo     int               `json:"dataVersionTo"`
	ChangedPoints     []PointChange     `json:"changedPoints"`
	CorrectedSlices   []SliceCorrection `json:"correctedSlices,omitempty"`
	ReopenedAnomalies []string          `json:"reopenedAnomalies"`
	FlaggedCauses     []CauseFlag       `json:"flaggedCauses"`
	AlreadyApplied    bool              `json:"alreadyApplied,omitempty"`
}

// CauseFlag summarizes a human decision whose evidence changed.
type CauseFlag struct {
	AnomalyID  string `json:"anomalyId"`
	CauseID    string `json:"causeId"`
	CauseTitle string `json:"causeTitle"`
	Decision   string `json:"decision"`
	Summary    string `json:"summary"`
}

// AuditEntry is an append-only timeline entry.
type AuditEntry struct {
	Seq        int64          `json:"seq"`
	At         string         `json:"at"`
	Action     string         `json:"action"`
	TargetType string         `json:"targetType"`
	TargetID   string         `json:"targetId"`
	Actor      string         `json:"actor"`
	Summary    string         `json:"summary"`
	Detail     map[string]any `json:"detail,omitempty"`
}

// ModelCall is one local mock model invocation record (JSONL log).
type ModelCall struct {
	ID        string `json:"id"`
	At        string `json:"at"`
	Model     string `json:"model"`
	Op        string `json:"op"`
	Prompt    string `json:"prompt"`
	Output    string `json:"output"`
	TokensIn  int    `json:"tokensIn"`
	TokensOut int    `json:"tokensOut"`
	LatencyMS int64  `json:"latencyMs"`
}

// State is the root persisted document.
type State struct {
	SchemaVersion  int              `json:"schemaVersion"`
	DataVersion    int              `json:"dataVersion"`
	DataUpdatedAt  string           `json:"dataUpdatedAt,omitempty"`
	Analyst        string           `json:"analyst"`
	Metrics        []Metric         `json:"metrics"`
	Anomalies      []Anomaly        `json:"anomalies"`
	Events         []Event          `json:"events"`
	HistoryWindows []HistoryWindow  `json:"historyWindows"`
	Backfills      []BackfillRecord `json:"backfills"`
	Audit          []AuditEntry     `json:"audit"`
	Seq            int64            `json:"seq"`
}

const SchemaVersion = 1
const ModelName = "local-mock-v1"
