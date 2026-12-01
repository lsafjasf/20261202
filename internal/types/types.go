package types

// 缺口状态分类。
const (
	StatusAdequate     = "adequate"     // 覆盖充分
	StatusInsufficient = "insufficient" // 人数不足
	StatusMissing      = "missing"      // 完全缺失
)

// SkillRequirement 描述某个岗位对单项技能的等级要求。
type SkillRequirement struct {
	Skill      string `json:"skill"`
	MinLevel   int    `json:"minLevel"`
	Headcount  int    `json:"headcount"`
	Importance string `json:"importance"`
}

// JobRequirement 岗位要求条目。
type JobRequirement struct {
	ID           string             `json:"id"`
	Role         string             `json:"role"`
	Department   string             `json:"department"`
	Requirements []SkillRequirement `json:"requirements"`
}

// MemberSkill 成员单项技能的当前等级。
type MemberSkill struct {
	Skill string `json:"skill"`
	Level int    `json:"level"`
}

// Member 成员技能条目。
type Member struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Role       string        `json:"role"`
	Department string        `json:"department"`
	Skills     []MemberSkill `json:"skills"`
}

// ImportPayload 导入载荷：岗位要求 + 成员技能。
type ImportPayload struct {
	Source       string           `json:"source"`
	Requirements []JobRequirement `json:"requirements"`
	Members      []Member         `json:"members"`
}

// AnalysisScope 负责人可调整的分析范围。
type AnalysisScope struct {
	RoleFilter       string `json:"roleFilter"`
	DepartmentFilter string `json:"departmentFilter"`
}

// ChangeEntry 版本映射中的单条变更。
type ChangeEntry struct {
	Kind     string `json:"kind"`
	Entity   string `json:"entity"`
	EntityID string `json:"entityId"`
	Skill    string `json:"skill"`
	From     int    `json:"from"`
	To       int    `json:"to"`
	Detail   string `json:"detail"`
}

// VersionRecord 一次导入形成的版本及其与上一版本的映射。
type VersionRecord struct {
	Version          int              `json:"version"`
	Source           string           `json:"source"`
	ImportedAt       string           `json:"importedAt"`
	RequirementCount int              `json:"requirementCount"`
	MemberCount      int              `json:"memberCount"`
	Changes          []ChangeEntry    `json:"changes"`
	Requirements     []JobRequirement `json:"requirements"`
	Members          []Member         `json:"members"`
}

// GapItem 单项技能的缺口分析结果。
type GapItem struct {
	Skill          string      `json:"skill"`
	Role           string      `json:"role"`
	Department     string      `json:"department"`
	MinLevel       int         `json:"minLevel"`
	RequiredCount  int         `json:"requiredCount"`
	CoveredCount   int         `json:"coveredCount"`
	ShortageCount  int         `json:"shortageCount"`
	Status         string      `json:"status"`
	CoveredMembers []string    `json:"coveredMembers"`
	ShortMembers   []GapMember `json:"shortMembers"`
}

// GapMember 未达标成员的明细。
type GapMember struct {
	MemberID  string `json:"memberId"`
	Name      string `json:"name"`
	HaveLevel int    `json:"haveLevel"`
	NeedLevel int    `json:"needLevel"`
	Gap       int    `json:"gap"`
}

// TrainingSuggestion 本地 mock 模型产出的培训建议。
type TrainingSuggestion struct {
	ID          string   `json:"id"`
	Skill       string   `json:"skill"`
	Role        string   `json:"role"`
	Department  string   `json:"department"`
	Method      string   `json:"method"`
	Priority    string   `json:"priority"`
	TargetLevel int      `json:"targetLevel"`
	Audience    []string `json:"audience"`
	Rationale   string   `json:"rationale"`
	ModelID     string   `json:"modelId"`
}

// GapAnalysis 一次缺口分析的完整结果。
type GapAnalysis struct {
	GeneratedAt string               `json:"generatedAt"`
	Version     int                  `json:"version"`
	Scope       AnalysisScope        `json:"scope"`
	Summary     map[string]int       `json:"summary"`
	Gaps        []GapItem            `json:"gaps"`
	Suggestions []TrainingSuggestion `json:"suggestions"`
}

// Report 保存的报告（含完整快照与依据）。
type Report struct {
	ID        string        `json:"id"`
	Title     string        `json:"title"`
	CreatedAt string        `json:"createdAt"`
	Version   int           `json:"version"`
	Scope     AnalysisScope `json:"scope"`
	Analysis  GapAnalysis   `json:"analysis"`
	Snapshot  ImportPayload `json:"snapshot"`
	Changes   []ChangeEntry `json:"changes"`
}

// State 持久化到 data/state.json 的全部数据。
type State struct {
	CurrentVersion int             `json:"currentVersion"`
	Versions       []VersionRecord `json:"versions"`
	Reports        []Report        `json:"reports"`
}
