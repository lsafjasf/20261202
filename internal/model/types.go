package model

import "time"

// 受理队列（团队职责）。
type Team struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Duty      string   `json:"duty"`
	Capacity  int      `json:"capacity"`
	Keywords  []string `json:"keywords"`
	Materials []string `json:"materials"`
}

// 状态流转：submitted -> triaged -> confirmed -> closed。
const (
	StatusSubmitted = "submitted"
	StatusTriaged   = "triaged"
	StatusConfirmed = "confirmed"
	StatusClosed    = "closed"
)

func StatusText(s string) string {
	switch s {
	case StatusSubmitted:
		return "待分流"
	case StatusTriaged:
		return "已分流"
	case StatusConfirmed:
		return "已确认"
	case StatusClosed:
		return "已关闭"
	default:
		return s
	}
}

// 占用队列的状态：已分流与已确认计入容量。
func OccupiesQueue(status string) bool {
	return status == StatusTriaged || status == StatusConfirmed
}

type HistoryEntry struct {
	At        time.Time `json:"at"`
	Action    string    `json:"action"`
	Operator  string    `json:"operator"`
	FromTeam  string    `json:"fromTeam,omitempty"`
	ToTeam    string    `json:"toTeam,omitempty"`
	FromOwner string    `json:"fromOwner,omitempty"`
	ToOwner   string    `json:"toOwner,omitempty"`
	Note      string    `json:"note,omitempty"`
	Reason    string    `json:"reason,omitempty"`
}

type Material struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Content string    `json:"content"`
	AddedBy string    `json:"addedBy"`
	AddedAt time.Time `json:"addedAt"`
}

type Lock struct {
	Holder   string    `json:"holder"`
	Acquired time.Time `json:"acquired"`
	Expires  time.Time `json:"expires"`
}

func (l *Lock) Valid(now time.Time) bool {
	return l != nil && now.Before(l.Expires)
}

type Request struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Content   string         `json:"content"`
	Submitter string         `json:"submitter"`
	Status    string         `json:"status"`
	TeamID    string         `json:"teamId,omitempty"`
	Suggested *Suggestion    `json:"suggested,omitempty"`
	Owner     string         `json:"owner,omitempty"`
	Materials []Material     `json:"materials"`
	History   []HistoryEntry `json:"history"`
	Lock      *Lock          `json:"lock,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

type Suggestion struct {
	TeamID     string   `json:"teamId"`
	Owner      string   `json:"owner"`
	Confidence float64  `json:"confidence"`
	Reasons    []string `json:"reasons"`
	Materials  []string `json:"materials"`
}

type Data struct {
	Teams       []Team    `json:"teams"`
	Requests    []Request `json:"requests"`
	NextID      int64     `json:"nextId"`
	PersistedAt time.Time `json:"persistedAt"`
}
