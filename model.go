package main

// 观点立场
const (
	StanceSupport = "support"
	StanceOppose  = "oppose"
	StanceNeutral = "neutral"
)

// 记录状态
const (
	StatusActive     = "active"     // 当前有效
	StatusSuperseded = "superseded" // 已被后续会议废止或修订
)

type Option struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Viewpoint 每条观点保留提出人；Source 记录该观点首次出现的记录版本。
type Viewpoint struct {
	ID       string `json:"id"`
	Proposer string `json:"proposer"`
	Stance   string `json:"stance"`
	Content  string `json:"content"`
	Source   string `json:"source"`
}

type Action struct {
	ID     string `json:"id"`
	Owner  string `json:"owner"`
	Task   string `json:"task"`
	Due    string `json:"due"`
	Status string `json:"status"` // open / done
}

type HistoryEntry struct {
	At      string `json:"at"`
	Type    string `json:"type"` // created / edited / revised / superseded
	Actor   string `json:"actor"`
	Note    string `json:"note"`
	Version int    `json:"version"`
}

// Record 一份决策记录的一个版本。同一议题的多个版本通过 ParentID 串联。
type Record struct {
	ID         string         `json:"id"`
	Topic      string         `json:"topic"`
	Title      string         `json:"title"`
	Version    int            `json:"version"`
	Status     string         `json:"status"`
	Decision   string         `json:"decision"`
	DecidedBy  string         `json:"decided_by"`
	Options    []Option       `json:"options"`
	Viewpoints []Viewpoint    `json:"viewpoints"`
	Actions    []Action       `json:"actions"`
	ParentID   string         `json:"parent_id,omitempty"`
	History    []HistoryEntry `json:"history"`
	CreatedAt  string         `json:"created_at"`
	UpdatedAt  string         `json:"updated_at"`
}

// MergedTopic 同一议题跨版本合并视图：决定沿革 + 全量观点（含异议，不丢失）。
type MergedTopic struct {
	Topic      string      `json:"topic"`
	Versions   []Record    `json:"versions"`   // 按版本升序
	Viewpoints []Viewpoint `json:"viewpoints"` // 跨版本去重后的观点全集
	Dissents   []Viewpoint `json:"dissents"`   // 其中的异议观点
}
