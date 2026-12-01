package store

// SkillAssessment 是单项岗位技能要求的匹配评估结果。
type SkillAssessment struct {
	Skill       string   `json:"skill"`
	Weight      int      `json:"weight"`
	MustHave    bool     `json:"must_have"`
	Status      string   `json:"status"` // matched | weak | gap
	Confidence  float64  `json:"confidence"`
	MatchedTags []string `json:"matched_tags"`
	CaseIDs     []string `json:"case_ids"`
	Reason      string   `json:"reason"`
}

// MatchSnapshot 是一次计算得到的不可变评分快照。
// 岗位版本或权重变化时新增快照，旧快照保留，页面并列展示旧/新评分。
type MatchSnapshot struct {
	ID                string            `json:"id"`
	Reason            string            `json:"reason"` // initial | weight_change | job_version_change
	JobVersion        int               `json:"job_version"`
	Weights           map[string]int    `json:"weights"`
	Assessments       []SkillAssessment `json:"assessments"`
	MatchedSkills     []string          `json:"matched_skills"`
	Gaps              []string          `json:"gaps"`
	Questions         []string          `json:"questions"`
	RawScore          float64           `json:"raw_score"`
	AdjustedScore     float64           `json:"adjusted_score"`
	Level             string            `json:"level"` // high | medium | low
	CreatedAt         string            `json:"created_at"`
	ManualLocked      bool              `json:"manual_locked"`       // 生成时线程已有人工否定结论
	ManualLockMessage string            `json:"manual_lock_message"` // 提示人工否定不被覆盖
}

// SkillScoreView 是快照对比视图中的单项技能评分。
type SkillScoreView struct {
	Skill     string  `json:"skill"`
	OldScore  float64 `json:"old_score"`
	NewScore  float64 `json:"new_score"`
	Delta     float64 `json:"delta"`
	OldStatus string  `json:"old_status"`
	NewStatus string  `json:"new_status"`
}

// ScoreComparison 是相邻两次快照的旧/新评分对比。
type ScoreComparison struct {
	OldSnapshotID string           `json:"old_snapshot_id"`
	NewSnapshotID string           `json:"new_snapshot_id"`
	Reason        string           `json:"reason"`
	JobVersion    int              `json:"job_version"`
	OldScore      float64          `json:"old_score"`
	NewScore      float64          `json:"new_score"`
	Delta         float64          `json:"delta"`
	SkillScores   []SkillScoreView `json:"skill_scores"`
}

// ConflictJob 描述与当前线程评分冲突的另一岗位线程摘要。
type ConflictJob struct {
	JobID    string  `json:"job_id"`
	JobTitle string  `json:"job_title"`
	Score    float64 `json:"score"`
	Level    string  `json:"level"`
}

// MatchView 是匹配线程的接口视图，包含对比与冲突信息。
type MatchView struct {
	MatchRecord
	CandidateName string            `json:"candidate_name"`
	JobTitle      string            `json:"job_title"`
	Latest        *MatchSnapshot    `json:"latest"`
	Comparisons   []ScoreComparison `json:"comparisons"`
	ManualLocked  bool              `json:"manual_locked"`
	Conflicts     []ConflictJob     `json:"conflicts,omitempty"`
}
