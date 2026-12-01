// Package domain defines the core quarterly-goal decomposition model.
//
// The design centers on three guarantees required by the reviewable loop:
//   - Goal content is versioned (immutable GoalRevision snapshots).
//   - Progress records are append-only and keyed by stable checkpoint IDs,
//     so completed work survives any later revision.
//   - Cross-level changes produce explicit Conflict records; descendant
//     goals are never mutated automatically by an upper-goal change.
package domain

import "time"

// Quarter labels used by the seed and the mock planner.
const (
	Quarter2026Q4 = "2026Q4"
	Quarter2027Q1 = "2027Q1"
)

// Goal levels in the decomposition tree.
const (
	LevelCompany    = "company"
	LevelDepartment = "department"
	LevelTeam       = "team"
	LevelPersonal   = "personal"
)

// Goal lifecycle statuses.
const (
	StatusDraft     = "draft"     // employee is editing
	StatusSubmitted = "submitted" // waiting for supervisor confirmation
	StatusApproved  = "approved"  // supervisor confirmed
	StatusRejected  = "rejected"  // supervisor sent back with reasons
	StatusDeleted   = "deleted"   // soft-deleted (kept for audit)
)

// Conflict lifecycle statuses.
const (
	ConflictOpen    = "open"    // descendant has not responded
	ConflictApplied = "applied" // root-level revision applied by authority
	ConflictAligned = "aligned" // owner accepted propagation and cut a new revision
	ConflictKept    = "kept"    // owner explicitly keeps the old commitment
	ConflictDiscuss = "discuss" // owner requests discussion
	ConflictClosed  = "closed"  // manager closed the conflict manually
)

// Conflict severity.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityBlocking = "blocking" // touches completed progress / old commitment
)

// Field change kinds.
const (
	ChangeChanged = "changed"
	ChangeAdded   = "added"
	ChangeRemoved = "removed"
)

// User is a local mock account (no authentication framework).
type User struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Role       string `json:"role"` // employee | manager | director
	Title      string `json:"title"`
	ManagerID  string `json:"managerId,omitempty"`
	Department string `json:"department,omitempty"`
}

// Checkpoint is a measurable milestone with a deadline. Stable ID lets
// progress records survive goal revisions.
type Checkpoint struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Deadline    string `json:"deadline"` // YYYY-MM-DD
	Deliverable string `json:"deliverable,omitempty"`
	// Removed is true when a revision drops the checkpoint from the current
	// plan. Its progress records are retained forever.
	Removed bool `json:"removed,omitempty"`
}

// VagueSpan marks an ambiguous position inside the raw job-goal input.
// Offsets are rune offsets into the submitted text.
type VagueSpan struct {
	Start      int    `json:"start"`
	End        int    `json:"end"`
	Term       string `json:"term"`
	Sentence   string `json:"sentence"`
	Reason     string `json:"reason"`
	Suggestion string `json:"suggestion"`
}

// Link is an explicit alignment edge from a parent goal item to a child
// goal item. It drives deterministic layer-by-layer conflict propagation.
//
// ChildField is one of: "title", "statement", "metric", "targetValue",
// "baseline", "weight" or "checkpoint:<childCheckpointID>:deadline".
// ParentField uses the same vocabulary on the parent goal. For checkpoint
// deadline links, ParentCheckpointID/ChildCheckpointID are set and the
// field is derived as checkpoint:<id>:deadline.
type Link struct {
	ID               string `json:"id"`
	ParentGoalID     string `json:"parentGoalId"`
	ParentField      string `json:"parentField"`
	ParentCheckpoint string `json:"parentCheckpointId,omitempty"`
	ChildField       string `json:"childField"`
	ChildCheckpoint  string `json:"childCheckpointId,omitempty"`
	Label            string `json:"label"`
}

// Goal is the current state of a quarterly objective.
type Goal struct {
	ID           string       `json:"id"`
	Quarter      string       `json:"quarter"`
	Level        string       `json:"level"`
	OwnerID      string       `json:"ownerId"`
	ParentID     string       `json:"parentId,omitempty"`
	Title        string       `json:"title"`
	Statement    string       `json:"statement"` // raw job-goal input / context
	Metric       string       `json:"metric"`
	Baseline     string       `json:"baseline,omitempty"`
	TargetValue  string       `json:"targetValue"`
	Weight       float64      `json:"weight,omitempty"`
	Checkpoints  []Checkpoint `json:"checkpoints"`
	Links        []Link       `json:"links,omitempty"`
	Status       string       `json:"status"`
	Version      int          `json:"version"` // current revision number, starts at 1
	Origin       string       `json:"origin"`  // manual | mock-suggested | propagated
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
	SubmittedAt  *time.Time   `json:"submittedAt,omitempty"`
	ApprovedAt   *time.Time   `json:"approvedAt,omitempty"`
	RejectReason string       `json:"rejectReason,omitempty"`

	// Derived/read-model fields filled by the service before serialization.
	OpenConflicts   int      `json:"openConflicts,omitempty"`
	DoneCheckpoints []string `json:"doneCheckpointIds,omitempty"`
	ProgressCount   int      `json:"progressCount,omitempty"`
}

// GoalRevision is an immutable snapshot of a goal at one version.
type GoalRevision struct {
	ID         string    `json:"id"` // rev-<goalID>-v<n>
	GoalID     string    `json:"goalId"`
	Version    int       `json:"version"`
	Goal       Goal      `json:"goal"` // full content snapshot (derived counters cleared)
	ChangeNote string    `json:"changeNote,omitempty"`
	ActorID    string    `json:"actorId"`
	ActorName  string    `json:"actorName"`
	CreatedAt  time.Time `json:"createdAt"`
	ChangeKind string    `json:"changeKind"` // created | edited | submitted | approved | revised | aligned
}

// ProgressRecord is an append-only check-in. It never updates or deletes
// due to a goal revision.
type ProgressRecord struct {
	ID           string    `json:"id"`
	GoalID       string    `json:"goalId"`
	CheckpointID string    `json:"checkpointId"`
	Revision     int       `json:"revision"` // goal version when recorded
	Kind         string    `json:"kind"`     // complete | update
	Note         string    `json:"note"`
	ActorID      string    `json:"actorId"`
	CreatedAt    time.Time `json:"createdAt"`
}

// PathNode describes one hop in the propagation chain.
type PathNode struct {
	GoalID    string `json:"goalId"`
	Title     string `json:"title"`
	Level     string `json:"level"`
	OwnerID   string `json:"ownerId"`
	OwnerName string `json:"ownerName"`
	Layer     int    `json:"layer"`
}

// Conflict is one item-level disagreement/impact between a proposed or
// propagated change and a goal's current committed content.
type Conflict struct {
	ID           string     `json:"id"`
	ChangeID     string     `json:"changeId"`
	GoalID       string     `json:"goalId"`
	GoalTitle    string     `json:"goalTitle"`
	Level        string     `json:"level"`
	OwnerID      string     `json:"ownerId"`
	OwnerName    string     `json:"ownerName"`
	Layer        int        `json:"layer"` // distance from the change root
	Path         []PathNode `json:"path"`
	Field        string     `json:"field"`
	Label        string     `json:"label"`
	Kind         string     `json:"kind"`
	OldValue     string     `json:"oldValue"`
	NewValue     string     `json:"newValue"`
	Severity     string     `json:"severity"`
	Reason       string     `json:"reason"`
	HasProgress  bool       `json:"hasProgress"`
	DoneCount    int        `json:"doneCount"`
	TotalCount   int        `json:"totalCount"`
	CheckpointID string     `json:"checkpointId,omitempty"`
	Status       string     `json:"status"`
	Resolution   string     `json:"resolution,omitempty"`
	ResolvedBy   string     `json:"resolvedBy,omitempty"`
	ResolvedAt   *time.Time `json:"resolvedAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// FieldChange is one diff item on the root goal of a change.
type FieldChange struct {
	Field        string `json:"field"`
	Label        string `json:"label"`
	Kind         string `json:"kind"`
	OldValue     string `json:"oldValue"`
	NewValue     string `json:"newValue"`
	CheckpointID string `json:"checkpointId,omitempty"`
	Severity     string `json:"severity"`
	HasProgress  bool   `json:"hasProgress"`
	DoneCount    int    `json:"doneCount"`
	TotalCount   int    `json:"totalCount"`
	Reason       string `json:"reason,omitempty"`
}

// LayerReport groups conflict drafts by propagation depth.
type LayerReport struct {
	Layer     int        `json:"layer"`
	GoalID    string     `json:"goalId"`
	GoalTitle string     `json:"goalTitle"`
	Level     string     `json:"level"`
	OwnerID   string     `json:"ownerId"`
	OwnerName string     `json:"ownerName"`
	Conflicts []Conflict `json:"conflicts"`
}

// ChangeReport is the dry-run result of editing a goal: root item diffs
// plus the full layer-by-layer propagation impact.
type ChangeReport struct {
	Mode        string        `json:"mode"` // review-edit | upper-change
	RootGoalID  string        `json:"rootGoalId"`
	RootTitle   string        `json:"rootTitle"`
	FromVersion int           `json:"fromVersion"`
	ToVersion   int           `json:"toVersion"`
	Changes     []FieldChange `json:"changes"`
	Layers      []LayerReport `json:"layers"`
	Conflicts   []Conflict    `json:"conflicts"` // flattened, with draft IDs empty
	Summary     ReportSummary `json:"summary"`
}

// ReportSummary counts items for the UI header.
type ReportSummary struct {
	ChangedFields     int `json:"changedFields"`
	AffectedGoals     int `json:"affectedGoals"`
	ConflictItems     int `json:"conflictItems"`
	BlockingItems     int `json:"blockingItems"`
	ProgressProtected int `json:"progressProtected"`
	Layers            int `json:"layers"`
}

// ChangeEvent is an auditable timeline entry.
type ChangeEvent struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	ActorID    string    `json:"actorId"`
	ActorName  string    `json:"actorName"`
	GoalID     string    `json:"goalId,omitempty"`
	GoalTitle  string    `json:"goalTitle,omitempty"`
	ChangeID   string    `json:"changeId,omitempty"`
	RevisionID string    `json:"revisionId,omitempty"`
	Summary    string    `json:"summary"`
	Detail     string    `json:"detail,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// DB is the root JSON document persisted to data/store.json.
type DB struct {
	Users     []User           `json:"users"`
	Goals     []Goal           `json:"goals"`
	Revisions []GoalRevision   `json:"revisions"`
	Progress  []ProgressRecord `json:"progress"`
	Conflicts []Conflict       `json:"conflicts"`
	Events    []ChangeEvent    `json:"events"`
	Seq       map[string]int   `json:"seq"`
	SeededAt  time.Time        `json:"seededAt"`
}

// SuggestionRequest is the mock-model input.
type SuggestionRequest struct {
	Text    string `json:"text"`
	Quarter string `json:"quarter"`
}

// SuggestedCheckpoint is a model-produced milestone.
type SuggestedCheckpoint struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Deadline    string `json:"deadline"`
	Deliverable string `json:"deliverable"`
}

// SuggestedGoal is one model-produced measurable quarterly goal.
type SuggestedGoal struct {
	ClientID    string                `json:"clientId"`
	Title       string                `json:"title"`
	Statement   string                `json:"statement"`
	Metric      string                `json:"metric"`
	Baseline    string                `json:"baseline"`
	TargetValue string                `json:"targetValue"`
	Weight      float64               `json:"weight"`
	SourceHint  string                `json:"sourceHint"`
	Checkpoints []SuggestedCheckpoint `json:"checkpoints"`
}

// Suggestion is the mock model response.
type Suggestion struct {
	Model       string          `json:"model"`
	Quarter     string          `json:"quarter"`
	GeneratedAt time.Time       `json:"generatedAt"`
	Goals       []SuggestedGoal `json:"goals"`
	VagueSpans  []VagueSpan     `json:"vagueSpans"`
	Notes       []string        `json:"notes"`
}

// GoalPatch is the editable payload accepted by create/update/revise.
// Checkpoints are matched by ID; missing IDs are treated as new.
type GoalPatch struct {
	Title       string       `json:"title"`
	Statement   string       `json:"statement"`
	Metric      string       `json:"metric"`
	Baseline    string       `json:"baseline"`
	TargetValue string       `json:"targetValue"`
	Weight      float64      `json:"weight"`
	Quarter     string       `json:"quarter"`
	Checkpoints []Checkpoint `json:"checkpoints"`
	Links       []Link       `json:"links"`
}

// ResolveRequest is the conflict resolution payload.
type ResolveRequest struct {
	Decision string `json:"decision"` // align | keep | discuss | close
	Note     string `json:"note"`
	ActorID  string `json:"actorId"`
}

// CheckinRequest records progress on a checkpoint.
type CheckinRequest struct {
	CheckpointID string `json:"checkpointId"`
	Kind         string `json:"kind"` // complete | update
	Note         string `json:"note"`
	ActorID      string `json:"actorId"`
}

// ReviewRequest carries supervisor review actions.
type ReviewRequest struct {
	Note    string `json:"note"`
	Reason  string `json:"reason"`
	ActorID string `json:"actorId"`
	Approve bool   `json:"approve"`
}
