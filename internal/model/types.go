package model

import "time"

// Status values for the training progress of a student.
const (
	StatusNormal      = "normal"      // 进度正常
	StatusLagging     = "lagging"     // 进度滞后
	StatusInterrupted = "interrupted" // 进度中断
)

// Assignment status values.
const (
	AssnPending   = "pending"   // 未提交
	AssnSubmitted = "submitted" // 已提交
	AssnLate      = "late"      // 补交
)

// Follow-up task status values.
const (
	TaskOpen     = "open"     // 未完成
	TaskDone     = "done"     // 已完成
	TaskCanceled = "canceled" // 已取消
)

// Course describes a training course and its stages.
type Course struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Version   int     `json:"version"`
	Stages    []Stage `json:"stages"`
	UpdatedAt string  `json:"updatedAt"`
}

// Stage is a unit of a course. Weight is used when computing progress.
type Stage struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Order   int     `json:"order"`
	Weight  float64 `json:"weight"`
	DueDays int     `json:"dueDays"` // expected number of days from enrollment to finish
}

// Assignment is a piece of homework belonging to a stage.
type Assignment struct {
	ID          string `json:"id"`
	StageID     string `json:"stageId"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	SubmittedAt string `json:"submittedAt,omitempty"`
	Late        bool   `json:"late"`
}

// Student holds the imported training progress of one student.
type Student struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	CourseID       string             `json:"courseId"`
	Owner          string             `json:"owner"`
	EnrolledAt     string             `json:"enrolledAt"`
	Paused         bool               `json:"paused"`
	PausedAt       string             `json:"pausedAt,omitempty"`
	ResumedAt      string             `json:"resumedAt,omitempty"`
	StageProgress  map[string]float64 `json:"stageProgress"`
	Assignments    []Assignment       `json:"assignments"`
	LastActivityAt string             `json:"lastActivityAt"`
	Status         string             `json:"status"`
	ContactAdvice  string             `json:"contactAdvice"`
	Progress       float64            `json:"progress"`
	RecomputeLog   []string           `json:"recomputeLog"`
}

// FollowUpTask is a supervision task assigned to an owner.
type FollowUpTask struct {
	ID        string      `json:"id"`
	StudentID string      `json:"studentId"`
	Owner     string      `json:"owner"`
	Title     string      `json:"title"`
	Note      string      `json:"note"`
	Status    string      `json:"status"`
	CreatedAt string      `json:"createdAt"`
	DoneAt    string      `json:"doneAt,omitempty"`
	History   []TaskEvent `json:"history"`
}

// TaskEvent records the lifecycle of a follow-up task, including ownership
// changes so the original follow-up trail is always preserved.
type TaskEvent struct {
	At     string `json:"at"`
	Action string `json:"action"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// OwnerChange records a responsible-person change for a student.
type OwnerChange struct {
	StudentID string `json:"studentId"`
	From      string `json:"from"`
	To        string `json:"to"`
	At        string `json:"at"`
	Reason    string `json:"reason"`
}

// AuditEvent is an append-only audit entry.
type AuditEvent struct {
	At        string `json:"at"`
	Action    string `json:"action"`
	StudentID string `json:"studentId,omitempty"`
	Detail    string `json:"detail"`
}

// State is the root object persisted to the JSON file.
type State struct {
	Courses      []Course       `json:"courses"`
	Students     []Student      `json:"students"`
	Tasks        []FollowUpTask `json:"tasks"`
	OwnerChanges []OwnerChange  `json:"ownerChanges"`
	Audit        []AuditEvent   `json:"audit"`
	Users        []string       `json:"users"`
	UpdatedAt    string         `json:"updatedAt"`
}

func Now() string {
	return time.Now().Format(time.RFC3339)
}
