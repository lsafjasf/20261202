package domain

import "time"

const (
	SchemaVersion = 1

	EventInitial   = "initial"
	EventUpgrade   = "upgrade"
	EventDowngrade = "downgrade"
	EventRenewal   = "renewal"
	EventRollback  = "rollback"

	StatusAdmitted = "admitted"
	StatusDenied   = "denied"
	StatusRunning  = "running"
	StatusComplete = "completed"
)

type BillingMock struct {
	InvoicePrefix string `json:"invoice_prefix"`
	TaxRateBPS    int    `json:"tax_rate_bps"`
	Note          string `json:"note"`
}

type Catalog struct {
	Version     string      `json:"version"`
	Currency    string      `json:"currency"`
	BillingMock BillingMock `json:"billing_mock"`
	Models      []Model     `json:"models"`
	Tools       []Tool      `json:"tools"`
	Plans       []Plan      `json:"plans"`
}

type Model struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Vendor       string `json:"vendor"`
	ContextLimit int    `json:"context_limit"`
	Description  string `json:"description"`
	Mock         bool   `json:"mock"`
}

type Tool struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Plan struct {
	ID                     string   `json:"id"`
	Name                   string   `json:"name"`
	Tagline                string   `json:"tagline"`
	Tier                   int      `json:"tier"`
	PriceCents             int      `json:"price_cents"`
	PeriodDays             int      `json:"period_days"`
	Models                 []string `json:"models"`
	ContextLimit           int      `json:"context_limit"`
	Tools                  []string `json:"tools"`
	Concurrency            int      `json:"concurrency"`
	IncludedTokens         int      `json:"included_tokens"`
	OverageAllowed         bool     `json:"overage_allowed"`
	OveragePriceCentsPer1K int      `json:"overage_price_cents_per_1k"`
	Accent                 string   `json:"accent"`
}

type Account struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	Workspace   string    `json:"workspace"`
	MemberSince time.Time `json:"member_since"`
}

// EntitlementSnapshot is immutable once written. Events and running tasks
// retain their own copy so later plan changes cannot rewrite history.
type EntitlementSnapshot struct {
	PlanID                 string    `json:"plan_id"`
	PlanName               string    `json:"plan_name"`
	Tier                   int       `json:"tier"`
	Models                 []string  `json:"models"`
	ContextLimit           int       `json:"context_limit"`
	Tools                  []string  `json:"tools"`
	Concurrency            int       `json:"concurrency"`
	IncludedTokens         int       `json:"included_tokens"`
	OverageAllowed         bool      `json:"overage_allowed"`
	OveragePriceCentsPer1K int       `json:"overage_price_cents_per_1k"`
	BillingPeriodStart     time.Time `json:"billing_period_start"`
	BillingPeriodEnd       time.Time `json:"billing_period_end"`
}

func (s EntitlementSnapshot) Clone() EntitlementSnapshot {
	out := s
	out.Models = append([]string(nil), s.Models...)
	out.Tools = append([]string(nil), s.Tools...)
	return out
}

type EntitlementEvent struct {
	ID            string              `json:"id"`
	Sequence      int                 `json:"sequence"`
	Version       int                 `json:"version"`
	Kind          string              `json:"kind"`
	EffectiveAt   time.Time           `json:"effective_at"`
	RecordedAt    time.Time           `json:"recorded_at"`
	PlanID        string              `json:"plan_id"`
	Snapshot      EntitlementSnapshot `json:"snapshot"`
	SourceEventID string              `json:"source_event_id,omitempty"`
	Reason        string              `json:"reason"`
	Actor         string              `json:"actor"`
	TraceID       string              `json:"trace_id"`
}

type ResolvedEntitlement struct {
	EventID     string              `json:"event_id"`
	Version     int                 `json:"version"`
	Kind        string              `json:"kind"`
	EffectiveAt time.Time           `json:"effective_at"`
	Snapshot    EntitlementSnapshot `json:"snapshot"`
}

type UsageRecord struct {
	ID                 string    `json:"id"`
	At                 time.Time `json:"at"`
	Kind               string    `json:"kind"`
	ReferenceID        string    `json:"reference_id"`
	ModelID            string    `json:"model_id"`
	ContextTokens      int       `json:"context_tokens"`
	TotalTokens        int       `json:"total_tokens"`
	PlanID             string    `json:"plan_id"`
	EntitlementEventID string    `json:"entitlement_event_id"`
}

type AccessRequest struct {
	ID                 string    `json:"id"`
	TraceID            string    `json:"trace_id"`
	RequestedAt        time.Time `json:"requested_at"`
	RecordedAt         time.Time `json:"recorded_at"`
	ResolvedEventID    string    `json:"resolved_event_id"`
	ResolvedVersion    int       `json:"resolved_version"`
	PlanID             string    `json:"plan_id"`
	ModelID            string    `json:"model_id"`
	Prompt             string    `json:"prompt"`
	ContextTokens      int       `json:"context_tokens"`
	TotalTokens        int       `json:"total_tokens"`
	Tools              []string  `json:"tools"`
	Status             string    `json:"status"`
	ReasonCode         string    `json:"reason_code,omitempty"`
	ReasonMessage      string    `json:"reason_message,omitempty"`
	MockResponse       string    `json:"mock_response,omitempty"`
	PermissionRecordID string    `json:"permission_record_id,omitempty"`
}

type Task struct {
	ID              string              `json:"id"`
	TraceID         string              `json:"trace_id"`
	Name            string              `json:"name"`
	ModelID         string              `json:"model_id"`
	Prompt          string              `json:"prompt"`
	ContextTokens   int                 `json:"context_tokens"`
	Tools           []string            `json:"tools"`
	PlannedTokens   int                 `json:"planned_tokens"`
	DurationMS      int64               `json:"duration_ms"`
	RequestedAt     time.Time           `json:"requested_at"`
	StartedAt       time.Time           `json:"started_at"`
	FinishAt        time.Time           `json:"finish_at"`
	CompletedAt     *time.Time          `json:"completed_at,omitempty"`
	Status          string              `json:"status"`
	ResolvedEventID string              `json:"resolved_event_id"`
	ResolvedVersion int                 `json:"resolved_version"`
	StartupSnapshot EntitlementSnapshot `json:"startup_snapshot"`
	MockResponse    string              `json:"mock_response"`
}

type PermissionRecord struct {
	ID               string               `json:"id"`
	Sequence         int                  `json:"sequence"`
	At               time.Time            `json:"at"`
	Action           string               `json:"action"`
	Actor            string               `json:"actor"`
	Reason           string               `json:"reason"`
	TraceID          string               `json:"trace_id"`
	EventID          string               `json:"event_id,omitempty"`
	SourceEventID    string               `json:"source_event_id,omitempty"`
	RequestID        string               `json:"request_id,omitempty"`
	Before           *EntitlementSnapshot `json:"before,omitempty"`
	After            *EntitlementSnapshot `json:"after"`
	RestoredSnapshot *EntitlementSnapshot `json:"restored_snapshot,omitempty"`
	Details          map[string]any       `json:"details,omitempty"`
}

type State struct {
	SchemaVersion     int                `json:"schema_version"`
	Account           Account            `json:"account"`
	Events            []EntitlementEvent `json:"entitlement_events"`
	Usage             []UsageRecord      `json:"usage"`
	Requests          []AccessRequest    `json:"requests"`
	Tasks             []Task             `json:"tasks"`
	Permissions       []PermissionRecord `json:"permission_records"`
	NextEventSeq      int                `json:"next_event_seq"`
	NextUsageSeq      int                `json:"next_usage_seq"`
	NextRequestSeq    int                `json:"next_request_seq"`
	NextTaskSeq       int                `json:"next_task_seq"`
	NextPermissionSeq int                `json:"next_permission_seq"`
}

type UsageSummary struct {
	IncludedTokens   int       `json:"included_tokens"`
	UsedTokens       int       `json:"used_tokens"`
	RemainingTokens  int       `json:"remaining_tokens"`
	PercentUsed      float64   `json:"percent_used"`
	PeriodStart      time.Time `json:"period_start"`
	PeriodEnd        time.Time `json:"period_end"`
	ActiveTasks      int       `json:"active_tasks"`
	ConcurrencyLimit int       `json:"concurrency_limit"`
	AdmittedRequests int       `json:"admitted_requests"`
	DeniedRequests   int       `json:"denied_requests"`
}

type BillingSummary struct {
	InvoiceID      string    `json:"invoice_id"`
	Currency       string    `json:"currency"`
	PeriodStart    time.Time `json:"period_start"`
	PeriodEnd      time.Time `json:"period_end"`
	PlanPriceCents int       `json:"plan_price_cents"`
	UsageCents     int       `json:"usage_cents"`
	TaxCents       int       `json:"tax_cents"`
	TotalCents     int       `json:"total_cents"`
	Status         string    `json:"status"`
	Note           string    `json:"note"`
}

type PlanOption struct {
	Plan             Plan     `json:"plan"`
	Kind             string   `json:"kind"`
	RemovedModels    []string `json:"removed_models"`
	AddedModels      []string `json:"added_models"`
	LostTools        []string `json:"lost_tools"`
	GainedTools      []string `json:"gained_tools"`
	ContextDelta     int      `json:"context_delta"`
	ConcurrencyDelta int      `json:"concurrency_delta"`
	TokensDelta      int      `json:"tokens_delta"`
}

type Capabilities struct {
	ServerTime        time.Time           `json:"server_time"`
	Account           Account             `json:"account"`
	Resolution        ResolvedEntitlement `json:"resolution"`
	CurrentPlan       Plan                `json:"current_plan"`
	Usage             UsageSummary        `json:"usage"`
	Billing           BillingSummary      `json:"billing"`
	Catalog           Catalog             `json:"catalog"`
	Options           []PlanOption        `json:"options"`
	DowngradeOptions  []PlanOption        `json:"downgrade_options"`
	UpgradeOptions    []PlanOption        `json:"upgrade_options"`
	History           []EntitlementEvent  `json:"history"`
	PermissionRecords []PermissionRecord  `json:"permission_records"`
	Tasks             []Task              `json:"tasks"`
	Requests          []AccessRequest     `json:"requests"`
	PreviousEventID   string              `json:"previous_event_id,omitempty"`
}

type ResolutionView struct {
	RequestedAt time.Time         `json:"requested_at"`
	Found       bool              `json:"found"`
	Selected    *EntitlementEvent `json:"selected,omitempty"`
	Previous    *EntitlementEvent `json:"previous,omitempty"`
	Next        *EntitlementEvent `json:"next,omitempty"`
	Usage       *UsageSummary     `json:"usage,omitempty"`
	Reason      string            `json:"reason,omitempty"`
}

type AdmissionReason struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type RequestResult struct {
	Allowed      bool                `json:"allowed"`
	Request      AccessRequest       `json:"request"`
	Resolution   ResolvedEntitlement `json:"resolution"`
	Reason       *AdmissionReason    `json:"reason,omitempty"`
	PermissionID string              `json:"permission_record_id,omitempty"`
}

type TaskResult struct {
	Allowed      bool                `json:"allowed"`
	Task         *Task               `json:"task,omitempty"`
	Resolution   ResolvedEntitlement `json:"resolution"`
	Reason       *AdmissionReason    `json:"reason,omitempty"`
	PermissionID string              `json:"permission_record_id,omitempty"`
}
