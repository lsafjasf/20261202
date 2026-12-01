package onboarding

import "time"

type Category string

const (
	CategoryAccount   Category = "account"
	CategoryTraining  Category = "training"
	CategoryDocuments Category = "documents"
	CategoryContact   Category = "contact"
)

type TaskStatus string

const (
	StatusPending   TaskStatus = "pending"
	StatusCompleted TaskStatus = "completed"
)

type Position struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Department   string `json:"department"`
	Summary      string `json:"summary"`
	Manager      string `json:"manager"`
	Buddy        string `json:"buddy"`
	Mentor       string `json:"mentor"`
	MentorRole   string `json:"mentorRole"`
	SpecialTitle string `json:"specialTitle"`
}

type TeamMember struct {
	Name     string `json:"name"`
	Role     string `json:"role"`
	Initials string `json:"initials"`
}

type TaskTemplate struct {
	Key         string
	Title       string
	Description string
	Category    Category
	Owner       string
	OwnerRole   string
	OffsetDays  int
	DependsOn   []string
}

type OwnerEvent struct {
	At     string `json:"at"`
	From   string `json:"from,omitempty"`
	To     string `json:"to"`
	Reason string `json:"reason"`
	Actor  string `json:"actor"`
}

type Task struct {
	ID            string       `json:"id"`
	TemplateKey   string       `json:"templateKey,omitempty"`
	Title         string       `json:"title"`
	Description   string       `json:"description"`
	Category      Category     `json:"category"`
	Owner         string       `json:"owner"`
	OwnerRole     string       `json:"ownerRole"`
	DueDate       string       `json:"dueDate"`
	OffsetDays    int          `json:"offsetDays"`
	Status        TaskStatus   `json:"status"`
	CompletedAt   string       `json:"completedAt,omitempty"`
	DependsOn     []string     `json:"dependsOn,omitempty"`
	Manual        bool         `json:"manual"`
	OwnerHistory  []OwnerEvent `json:"ownerHistory"`
	CreatedAt     string       `json:"createdAt"`
	UpdatedAt     string       `json:"updatedAt"`
	Legacy        bool         `json:"legacy,omitempty"`
	LegacyReason  string       `json:"legacyReason,omitempty"`
	CustomDueDate bool         `json:"customDueDate,omitempty"`
}

type AffectedTask struct {
	TaskID   string `json:"taskId"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Action   string `json:"action"`
	Detail   string `json:"detail"`
}

type ChangeLog struct {
	ID            string         `json:"id"`
	Type          string         `json:"type"`
	Title         string         `json:"title"`
	Summary       string         `json:"summary"`
	Actor         string         `json:"actor"`
	Reason        string         `json:"reason,omitempty"`
	At            string         `json:"at"`
	FromPosition  string         `json:"fromPosition,omitempty"`
	ToPosition    string         `json:"toPosition,omitempty"`
	FromStartDate string         `json:"fromStartDate,omitempty"`
	ToStartDate   string         `json:"toStartDate,omitempty"`
	Affected      []AffectedTask `json:"affected,omitempty"`
	Preserved     int            `json:"preserved"`
}

type Checklist struct {
	ID              string      `json:"id"`
	EmployeeName    string      `json:"employeeName"`
	Position        string      `json:"position"`
	PositionName    string      `json:"positionName"`
	Department      string      `json:"department"`
	StartDate       string      `json:"startDate"`
	CreatedAt       string      `json:"createdAt"`
	UpdatedAt       string      `json:"updatedAt"`
	ModelSummary    string      `json:"modelSummary"`
	ModelTips       []string    `json:"modelTips"`
	Tasks           []Task      `json:"tasks"`
	ChangeLogs      []ChangeLog `json:"changeLogs"`
	LatestImpactLog string      `json:"latestImpactLog,omitempty"`
}

type State struct {
	Version    int         `json:"version"`
	Checklists []Checklist `json:"checklists"`
}

type ChecklistSummary struct {
	ID           string `json:"id"`
	EmployeeName string `json:"employeeName"`
	PositionName string `json:"positionName"`
	Department   string `json:"department"`
	StartDate    string `json:"startDate"`
	Total        int    `json:"total"`
	Completed    int    `json:"completed"`
	Overdue      int    `json:"overdue"`
	UpdatedAt    string `json:"updatedAt"`
}

type CreateChecklistInput struct {
	EmployeeName string `json:"employeeName"`
	Position     string `json:"position"`
	StartDate    string `json:"startDate"`
	Actor        string `json:"actor"`
}

type UpdateChecklistInput struct {
	Position  string `json:"position"`
	StartDate string `json:"startDate"`
	Actor     string `json:"actor"`
	Reason    string `json:"reason"`
}

type UpdateTaskInput struct {
	Action string `json:"action"`
	Status string `json:"status,omitempty"`
	Owner  string `json:"owner,omitempty"`
	Note   string `json:"note,omitempty"`
	Actor  string `json:"actor,omitempty"`
}

type AddTaskInput struct {
	Title    string   `json:"title"`
	Category Category `json:"category"`
	Owner    string   `json:"owner"`
	DueDate  string   `json:"dueDate"`
	Note     string   `json:"note,omitempty"`
	Actor    string   `json:"actor,omitempty"`
}

type Impact struct {
	Affected        []AffectedTask `json:"affected"`
	Preserved       int            `json:"preserved"`
	Added           int            `json:"added"`
	Removed         int            `json:"removed"`
	Rescheduled     int            `json:"rescheduled"`
	OwnerChanged    int            `json:"ownerChanged"`
	Summary         string         `json:"summary"`
	PositionChanged bool           `json:"positionChanged"`
	DateChanged     bool           `json:"dateChanged"`
}

func nowISO() string {
	return time.Now().Format(time.RFC3339)
}
