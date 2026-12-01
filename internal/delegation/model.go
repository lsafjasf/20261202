package delegation

// State is the complete, JSON-persisted application state.
type State struct {
	Revision          int64        `json:"revision"`
	ConflictPrevented int          `json:"conflictPrevented"`
	Managers          []Manager    `json:"managers"`
	Members           []Member     `json:"members"`
	Tasks             []Task       `json:"tasks"`
	Delegations       []Delegation `json:"delegations"`
	Events            []Event      `json:"events"`
}

type Manager struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Initials string `json:"initials"`
	Title    string `json:"title"`
	Color    string `json:"color"`
}

type Member struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Initials         string   `json:"initials"`
	Title            string   `json:"title"`
	Department       string   `json:"department"`
	Responsibilities []string `json:"responsibilities"`
	Skills           []string `json:"skills"`
	Capacity         int      `json:"capacity"`
	ActiveTasks      int      `json:"activeTasks"`
	RecentTasks      int      `json:"recentTasks"`
	Color            string   `json:"color"`
	Status           string   `json:"status"`
	Version          int      `json:"version"`
}

type Task struct {
	ID             string   `json:"id"`
	Code           string   `json:"code"`
	Title          string   `json:"title"`
	Summary        string   `json:"summary"`
	Project        string   `json:"project"`
	Priority       string   `json:"priority"`
	Deadline       string   `json:"deadline"`
	RequiredRole   string   `json:"requiredRole"`
	Skills         []string `json:"skills"`
	EstimateHours  int      `json:"estimateHours"`
	OwnerID        string   `json:"ownerId"`
	Status         string   `json:"status"`
	Source         string   `json:"source"`
	OverloadReason string   `json:"overloadReason"`
	Version        int      `json:"version"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
}

type Candidate struct {
	MemberID                string   `json:"memberId"`
	Name                    string   `json:"name"`
	Initials                string   `json:"initials"`
	Title                   string   `json:"title"`
	Department              string   `json:"department"`
	Color                   string   `json:"color"`
	Rank                    int      `json:"rank"`
	Score                   int      `json:"score"`
	RoleMatch               bool     `json:"roleMatch"`
	MatchedResponsibilities []string `json:"matchedResponsibilities"`
	MatchedSkills           []string `json:"matchedSkills"`
	SkillCoverage           int      `json:"skillCoverage"`
	ActiveTasks             int      `json:"activeTasks"`
	Capacity                int      `json:"capacity"`
	RecentTasks             int      `json:"recentTasks"`
	Reasons                 []string `json:"reasons"`
}

type Suggestion struct {
	Task          Task        `json:"task"`
	StateRevision int64       `json:"stateRevision"`
	GeneratedAt   string      `json:"generatedAt"`
	Candidates    []Candidate `json:"candidates"`
	Model         string      `json:"model"`
}

type Delegation struct {
	ID                 string `json:"id"`
	TaskID             string `json:"taskId"`
	TaskCode           string `json:"taskCode"`
	TaskTitle          string `json:"taskTitle"`
	Action             string `json:"action"`
	ActorID            string `json:"actorId"`
	ActorName          string `json:"actorName"`
	ActorTitle         string `json:"actorTitle"`
	FromOwnerID        string `json:"fromOwnerId"`
	FromOwnerName      string `json:"fromOwnerName"`
	ToOwnerID          string `json:"toOwnerId"`
	ToOwnerName        string `json:"toOwnerName"`
	Note               string `json:"note"`
	TaskVersionBefore  int    `json:"taskVersionBefore"`
	TaskVersionAfter   int    `json:"taskVersionAfter"`
	StateRevisionAfter int64  `json:"stateRevisionAfter"`
	CreatedAt          string `json:"createdAt"`
	Status             string `json:"status"`
	UndoOf             string `json:"undoOf,omitempty"`
	UndoneByID         string `json:"undoneById,omitempty"`
	UndoneByName       string `json:"undoneByName,omitempty"`
	UndoneAt           string `json:"undoneAt,omitempty"`
}

type Event struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	TaskID    string `json:"taskId,omitempty"`
	MemberID  string `json:"memberId,omitempty"`
	ActorName string `json:"actorName"`
	Summary   string `json:"summary"`
	Revision  int64  `json:"revision"`
	CreatedAt string `json:"createdAt"`
}

type Metrics struct {
	PendingTasks      int `json:"pendingTasks"`
	UrgentTasks       int `json:"urgentTasks"`
	DelegatedToday    int `json:"delegatedToday"`
	CancelledToday    int `json:"cancelledToday"`
	ConflictPrevented int `json:"conflictPrevented"`
	UndoneRecords     int `json:"undoneRecords"`
}
