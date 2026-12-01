// Package agenda contains the meeting-agenda domain model and the
// deterministic planning/recalculation rules used by the local mock model.
package agenda

// Attendee is a meeting participant.
type Attendee struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

// Material is a document/sheet/slides/link put up for discussion.
type Material struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"` // doc | sheet | slides | link
	Pages int    `json:"pages"`
}

// Item is one agenda topic/block.
type Item struct {
	ID        string `json:"id"`
	SourceKey string `json:"sourceKey,omitempty"` // goal:opening | material:<id> | goal:closing | goal:extra:<key> | custom
	Kind      string `json:"kind"`                // opening | material | closing | extra | custom
	Title     string `json:"title"`
	Goal      string `json:"goal"` // 每项讨论目标

	// DurationMin is the effective duration used for scheduling.
	DurationMin int `json:"durationMin"`
	// SuggestedDurationMin is the mock model's current suggestion for the
	// item's source, recalculated from goal/attendees/materials.
	SuggestedDurationMin int `json:"suggestedDurationMin,omitempty"`

	// Locked items are never overwritten, reordered or removed by recalc.
	Locked bool `json:"locked"`

	// SourceMissing marks a model-sourced item whose source (material/goal
	// block) no longer exists after the inputs changed.
	SourceMissing bool `json:"sourceMissing,omitempty"`

	// OvertimeMin is max(0, effective duration - suggested duration) for
	// locked items; the UI renders this as an overtime warning.
	OvertimeMin int `json:"overtimeMin,omitempty"`

	// Schedule labels computed from the meeting start time.
	StartLabel string `json:"startLabel,omitempty"`
	EndLabel   string `json:"endLabel,omitempty"`
}

// Agenda is the full working arrangement, either freshly generated or
// loaded from a saved JSON state file.
type Agenda struct {
	ID          string     `json:"id,omitempty"`
	Title       string     `json:"title"`
	GoalID      string     `json:"goalId"`
	GoalLabel   string     `json:"goalLabel"`
	StartAt     string     `json:"startAt"` // datetime-local value, e.g. 2026-12-02T10:00
	Attendees   []Attendee `json:"attendees"`
	Materials   []Material `json:"materials"`
	Items       []Item     `json:"items"`
	TotalMin    int        `json:"totalMin"`
	PlannedMin  int        `json:"plannedMin"`
	OvertimeMin int        `json:"overtimeMin"`
	Warnings    []string   `json:"warnings,omitempty"`

	GeneratedBy string `json:"generatedBy,omitempty"`
	CreatedAt   string `json:"createdAt,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
	SavedAt     string `json:"savedAt,omitempty"`
	Version     int    `json:"version,omitempty"`
}

// GenerateRequest is the input for a fresh mock-model generation.
type GenerateRequest struct {
	GoalID    string     `json:"goalId"`
	Title     string     `json:"title,omitempty"`
	StartAt   string     `json:"startAt,omitempty"`
	Attendees []Attendee `json:"attendees"`
	Materials []Material `json:"materials"`
}

// RecalcRequest carries the current orchestration so locked items and
// user edits are preserved while durations are recomputed.
type RecalcRequest struct {
	GenerateRequest
	ID    string `json:"id,omitempty"`
	Items []Item `json:"items"`
}

// Summary is the list view of a saved agenda.
type Summary struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	GoalID      string `json:"goalId"`
	GoalLabel   string `json:"goalLabel"`
	TotalMin    int    `json:"totalMin"`
	PlannedMin  int    `json:"plannedMin"`
	OvertimeMin int    `json:"overtimeMin"`
	ItemCount   int    `json:"itemCount"`
	SavedAt     string `json:"savedAt"`
	UpdatedAt   string `json:"updatedAt"`
}
