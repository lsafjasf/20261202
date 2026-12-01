package store

// SkillRequirement 是岗位对单项技能的要求与基础权重。
type SkillRequirement struct {
	Name     string `json:"name"`
	Weight   int    `json:"weight"`
	MustHave bool   `json:"must_have"`
}

// JobSnapshot 保存岗位某一版本的要求快照，用于版本变更后的旧新评分对比。
type JobSnapshot struct {
	Version      int                `json:"version"`
	Note         string             `json:"note,omitempty"`
	Requirements []SkillRequirement `json:"requirements"`
	UpdatedAt    string             `json:"updated_at"`
}

// Job 是岗位说明，History 保留历次版本，当前要求以 Version + Requirements 为准。
type Job struct {
	ID           string             `json:"id"`
	Title        string             `json:"title"`
	Description  string             `json:"description"`
	Version      int                `json:"version"`
	Requirements []SkillRequirement `json:"requirements"`
	History      []JobSnapshot      `json:"history"`
}

// Case 是简历中的项目/经历案例，Tags 用于支撑技能匹配依据。
type Case struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Source      string   `json:"source"`
	Tags        []string `json:"tags"`
}

// Candidate 是候选人简历的结构化数据。
type Candidate struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Title  string   `json:"title"`
	Resume string   `json:"resume"`
	Skills []string `json:"skills"`
	Cases  []Case   `json:"cases"`
}

// ManualConclusion 是招聘人员对该候选人-岗位线程的人工结论。
// 该结论保存在线程级别，任何重新计算都不会修改或覆盖它。
type ManualConclusion struct {
	Decision string `json:"decision"` // fit | not_fit
	Note     string `json:"note"`
	By       string `json:"by"`
	At       string `json:"at"`
}

// MatchRecord 是同一候选人与同一岗位的匹配线程，保存全部评分快照与人工数据。
type MatchRecord struct {
	ID          string            `json:"id"`
	CandidateID string            `json:"candidate_id"`
	JobID       string            `json:"job_id"`
	Manual      *ManualConclusion `json:"manual,omitempty"`
	ManualMarks map[string]bool   `json:"manual_marks,omitempty"`
	Snapshots   []MatchSnapshot   `json:"snapshots"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
}

// MatchFile 是 matches.json 的根结构。
type MatchFile struct {
	Records []MatchRecord `json:"records"`
}
