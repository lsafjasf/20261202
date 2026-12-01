package model

// Task statuses.
const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
)

// Risk statuses.
const (
	RiskOpen   = "open"
	RiskClosed = "closed"
)

// Report statuses.
const (
	ReportDraft = "draft"
	ReportSent  = "sent"
)

// Report section keys.
const (
	SectionAchievements = "achievements"
	SectionIssues       = "issues"
	SectionPlans        = "plans"
)

// Recalculation reasons.
const (
	ReasonMonthCross       = "month_cross"
	ReasonStatusRegression = "status_regression"
	ReasonManual           = "manual"
)

// Source record types.
const (
	SourceTask    = "task"
	SourceMeeting = "meeting"
	SourceRisk    = "risk"
)

// StatusRank orders task statuses so a backwards move can be detected.
func StatusRank(status string) int {
	switch status {
	case StatusDone:
		return 2
	case StatusInProgress:
		return 1
	default:
		return 0
	}
}

// ValidTaskStatus reports whether status is a known task status.
func ValidTaskStatus(status string) bool {
	return status == StatusTodo || status == StatusInProgress || status == StatusDone
}

// StatusLabel returns the Chinese label used by the mock generator and UI.
func StatusLabel(status string) string {
	switch status {
	case StatusDone:
		return "已完成"
	case StatusInProgress:
		return "进行中"
	case StatusTodo:
		return "待办"
	default:
		return status
	}
}

type StatusEvent struct {
	From      string `json:"from"`
	To        string `json:"to"`
	At        string `json:"at"`
	Regressed bool   `json:"regressed"`
}

type Task struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Owner       string        `json:"owner"`
	Status      string        `json:"status"`
	DueDate     string        `json:"dueDate"`
	UpdatedAt   string        `json:"updatedAt"`
	History     []StatusEvent `json:"history,omitempty"`
}

type Meeting struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Date      string   `json:"date"`
	Attendees []string `json:"attendees"`
	Summary   string   `json:"summary"`
	Decisions []string `json:"decisions"`
}

type Risk struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Level       string `json:"level"`
	Description string `json:"description"`
	Mitigation  string `json:"mitigation"`
	Status      string `json:"status"`
	UpdatedAt   string `json:"updatedAt"`
}

// SourceSnapshot captures the source record state at generation time so
// later edits to the source can be compared against the draft.
type SourceSnapshot struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type SourceRef struct {
	Type     string         `json:"type"`
	ID       string         `json:"id"`
	Snapshot SourceSnapshot `json:"snapshot"`
}

type DraftItem struct {
	ID         string      `json:"id"`
	Text       string      `json:"text"`
	SourceRefs []SourceRef `json:"sourceRefs"`
}

type Section struct {
	Key       string      `json:"key"`
	Title     string      `json:"title"`
	Locked    bool        `json:"locked"`
	Items     []DraftItem `json:"items"`
	UpdatedAt string      `json:"updatedAt"`
}

type ReportSources struct {
	TaskIDs    []string `json:"taskIds"`
	MeetingIDs []string `json:"meetingIds"`
	RiskIDs    []string `json:"riskIds"`
}

func (r ReportSources) All() []SourceRef {
	refs := make([]SourceRef, 0, len(r.TaskIDs)+len(r.MeetingIDs)+len(r.RiskIDs))
	for _, id := range r.TaskIDs {
		refs = append(refs, SourceRef{Type: SourceTask, ID: id})
	}
	for _, id := range r.MeetingIDs {
		refs = append(refs, SourceRef{Type: SourceMeeting, ID: id})
	}
	for _, id := range r.RiskIDs {
		refs = append(refs, SourceRef{Type: SourceRisk, ID: id})
	}
	return refs
}

type RecalcEvent struct {
	At       string   `json:"at"`
	Reason   string   `json:"reason"`
	Sections []string `json:"sections"`
	Detail   string   `json:"detail"`
}

// ReportVersion is an immutable snapshot taken when a report is sent.
type ReportVersion struct {
	Version  int                `json:"version"`
	Status   string             `json:"status"`
	At       string             `json:"at"`
	Reason   string             `json:"reason,omitempty"`
	Sections map[string]Section `json:"sections"`
}

type Report struct {
	ID        string             `json:"id"`
	Title     string             `json:"title"`
	WeekStart string             `json:"weekStart"`
	WeekEnd   string             `json:"weekEnd"`
	Status    string             `json:"status"`
	Version   int                `json:"version"`
	Sources   ReportSources      `json:"sources"`
	Sections  map[string]Section `json:"sections"`
	RecalcLog []RecalcEvent      `json:"recalcLog"`
	Versions  []ReportVersion    `json:"versions"`
	CreatedAt string             `json:"createdAt"`
	UpdatedAt string             `json:"updatedAt"`
	SentAt    string             `json:"sentAt,omitempty"`
}
