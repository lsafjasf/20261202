// Package model defines the persistent domain types for the CSV data
// quality workbench. All state is stored as JSON files under the data
// directory; no external database is used.
package model

import "time"

// Checker kinds. They are also the stable issue categories shown in the UI.
const (
	KindMissing   = "missing"   // 缺失值
	KindDuplicate = "duplicate" // 重复记录
	KindFormat    = "format"    // 格式异常
	KindOutlier   = "outlier"   // 疑似异常数值
)

// Issue lifecycle states.
const (
	IssueActive   = "active"   // currently detected, not ignored
	IssueIgnored  = "ignored"  // currently detected, explicitly ignored with reason
	IssueResolved = "resolved" // no longer produced by the latest run
)

// Field data types used by mapping and type-migration checks.
const (
	TypeString  = "string"
	TypeInteger = "integer"
	TypeNumber  = "number"
	TypeBoolean = "boolean"
	TypeDate    = "date"
	TypeEmail   = "email"
	TypePhone   = "phone"
)

// State is the single document persisted to data/state.json.
type State struct {
	DataVersion  int64               `json:"dataVersion"`
	Seq          int64               `json:"seq"`
	Datasets     map[string]*Dataset `json:"datasets"`
	DatasetOrder []string            `json:"datasetOrder"`
	Audit        []AuditEvent        `json:"audit"`
	ModelCalls   []ModelCall         `json:"modelCalls"`
}

// NewState returns an empty initialized state.
func NewState() *State {
	return &State{
		Datasets:   map[string]*Dataset{},
		Audit:      []AuditEvent{},
		ModelCalls: []ModelCall{},
	}
}

// AddAudit appends an append-only audit event and assigns its sequence number.
func (st *State) AddAudit(ev AuditEvent) AuditEvent {
	st.Seq++
	ev.Seq = st.Seq
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	st.Audit = append(st.Audit, ev)
	return ev
}

// Dataset is one imported CSV workspace. Columns of every imported revision
// are bound to stable Field IDs through the current Mapping.
type Dataset struct {
	ID         string                   `json:"id"`
	Name       string                   `json:"name"`
	CreatedAt  time.Time                `json:"createdAt"`
	UpdatedAt  time.Time                `json:"updatedAt"`
	RevisionID string                   `json:"revisionId"`
	Revision   *Revision                `json:"revision"`
	Fields     []*Field                 `json:"fields"`
	Mapping    *Mapping                 `json:"mapping"`
	Rules      []*Rule                  `json:"rules"`
	Issues     map[string]*Issue        `json:"issues"`
	RunStates  map[string]*RuleRunState `json:"runStates"`
	Runs       []RunRecord              `json:"runs"`
}

// Revision is one uploaded CSV version. Row IDs are positional
// (r000001 ...) so a renamed/reordered re-upload with the same row order
// keeps stable issue identity.
type Revision struct {
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	UploadedAt time.Time `json:"uploadedAt"`
	Header     []string  `json:"header"`
	Rows       []Row     `json:"rows"`
	RowCount   int       `json:"rowCount"`
	SHA256     string    `json:"sha256"`
}

// Row is one data row. Cells align with Revision.Header by column index.
type Row struct {
	RowID  string   `json:"rowId"`
	LineNo int      `json:"lineNo"`
	Cells  []string `json:"cells"`
}

// Field is the stable schema identifier. A CSV column rename or type
// migration rebinds a column to the same Field ID; rules and ignore
// reasons reference this ID and therefore survive the change.
type Field struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	AutoCreated bool      `json:"autoCreated"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Mapping binds CSV columns of the current revision to stable fields.
type Mapping struct {
	Version     int            `json:"version"`
	RevisionID  string         `json:"revisionId"`
	CommittedAt time.Time      `json:"committedAt"`
	Entries     []MappingEntry `json:"entries"`
}

// MappingEntry is one column binding. FieldID may be empty for an unmapped
// column (such columns are skipped by field-scoped rules).
type MappingEntry struct {
	ColumnIndex int    `json:"columnIndex"`
	ColumnName  string `json:"columnName"`
	FieldID     string `json:"fieldId"`
}

// Rule is a versioned quality rule. Editing configuration bumps Version;
// the incremental engine only re-executes rules whose signature changed.
type Rule struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	Version   int        `json:"version"`
	Enabled   bool       `json:"enabled"`
	Builtin   bool       `json:"builtin"`
	FieldIDs  []string   `json:"fieldIds"`
	Config    RuleConfig `json:"config"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	LastRunAt *time.Time `json:"lastRunAt,omitempty"`
}

// RuleConfig holds kind-specific settings.
type RuleConfig struct {
	// missing
	MissingTokens []string `json:"missingTokens,omitempty"`
	// duplicate
	KeyFieldIDs   []string `json:"keyFieldIds,omitempty"`
	CaseSensitive bool     `json:"caseSensitive,omitempty"`
	TrimSpace     bool     `json:"trimSpace,omitempty"`
	// format
	FormatType string `json:"formatType,omitempty"`
	Pattern    string `json:"pattern,omitempty"`
	DateLayout string `json:"dateLayout,omitempty"`
	// outlier
	Method      string  `json:"method,omitempty"`
	Sensitivity float64 `json:"sensitivity,omitempty"`
}

// Issue is one locatable finding. Key is the stable identity used to
// preserve ignore state across incremental reruns.
type Issue struct {
	Key         string         `json:"key"`
	DatasetID   string         `json:"datasetId"`
	RuleID      string         `json:"ruleId"`
	RuleVersion int            `json:"ruleVersion"`
	Kind        string         `json:"kind"`
	Severity    string         `json:"severity"`
	FieldID     string         `json:"fieldId"`
	FieldName   string         `json:"fieldName"`
	ColumnIndex int            `json:"columnIndex"`
	ColumnName  string         `json:"columnName"`
	RowID       string         `json:"rowId"`
	RowIndex    int            `json:"rowIndex"`
	LineNo      int            `json:"lineNo"`
	Value       string         `json:"value"`
	Title       string         `json:"title"`
	Message     string         `json:"message"`
	Expected    string         `json:"expected,omitempty"`
	Detail      map[string]any `json:"detail,omitempty"`
	State       string         `json:"state"`
	Ignored     *IgnoreInfo    `json:"ignored,omitempty"`
	FirstSeenAt time.Time      `json:"firstSeenAt"`
	LastSeenAt  time.Time      `json:"lastSeenAt"`
}

// IgnoreInfo is the auditable ignore decision attached to an issue.
type IgnoreInfo struct {
	Reason string    `json:"reason"`
	Actor  string    `json:"actor"`
	Scope  string    `json:"scope"`
	At     time.Time `json:"at"`
}

// RuleRunState is the fingerprint of the last execution of one rule.
type RuleRunState struct {
	RuleID         string    `json:"ruleId"`
	RuleVersion    int       `json:"ruleVersion"`
	ConfigHash     string    `json:"configHash"`
	MappingVersion int       `json:"mappingVersion"`
	RevisionID     string    `json:"revisionId"`
	TypeSig        string    `json:"typeSig"`
	BindSig        string    `json:"bindSig"`
	DataSig        string    `json:"dataSig"`
	Status         string    `json:"status"` // ran | reused
	DirtyReason    string    `json:"dirtyReason,omitempty"`
	RanAt          time.Time `json:"ranAt"`
	DurationMS     int64     `json:"durationMs"`
	ScannedCells   int       `json:"scannedCells"`
	IssueCount     int       `json:"issueCount"`
	IssueKeys      []string  `json:"issueKeys"`
}

// RunRecord is one incremental run summary stored on the dataset.
type RunRecord struct {
	ID          string         `json:"id"`
	At          time.Time      `json:"at"`
	Trigger     string         `json:"trigger"`
	Force       bool           `json:"force"`
	Reran       int            `json:"reranRules"`
	Reused      int            `json:"reusedRules"`
	Skipped     int            `json:"skippedRules"`
	TotalIssues int            `json:"totalIssues"`
	Rules       []RuleRunEntry `json:"rules"`
}

// RuleRunEntry is the per-rule outcome inside a RunRecord.
type RuleRunEntry struct {
	RuleID       string `json:"ruleId"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Status       string `json:"status"` // ran | reused | skipped | error
	Reason       string `json:"reason"`
	IssueCount   int    `json:"issueCount"`
	DurationMS   int64  `json:"durationMs"`
	ScannedCells int    `json:"scannedCells"`
	Error        string `json:"error,omitempty"`
}

// AuditEvent is one append-only audit trail entry.
type AuditEvent struct {
	Seq        int64          `json:"seq"`
	At         time.Time      `json:"at"`
	DatasetID  string         `json:"datasetId,omitempty"`
	Actor      string         `json:"actor"`
	Action     string         `json:"action"`
	TargetType string         `json:"targetType"`
	TargetID   string         `json:"targetId,omitempty"`
	Summary    string         `json:"summary"`
	Reason     string         `json:"reason,omitempty"`
	Detail     map[string]any `json:"detail,omitempty"`
}

// ModelCall records one local-mock model invocation for auditability.
type ModelCall struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Model     string    `json:"model"`
	Op        string    `json:"op"`
	DatasetID string    `json:"datasetId,omitempty"`
	Prompt    string    `json:"prompt"`
	Output    string    `json:"output"`
	TokensIn  int       `json:"tokensIn"`
	TokensOut int       `json:"tokensOut"`
	LatencyMS int64     `json:"latencyMs"`
}
