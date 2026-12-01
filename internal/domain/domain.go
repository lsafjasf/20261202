package domain

import "time"

// FactSet 是从文章摘要中抽取的事实约束快照。
// 每次抽取规则版本变化都会重新抽取并生成新版本。
type FactSet struct {
	Version     int       `json:"version"`
	RuleVersion int       `json:"ruleVersion"`
	Entities    []string  `json:"entities"`
	Numbers     []string  `json:"numbers"`
	Keywords    []string  `json:"keywords"`
	ExtractedAt time.Time `json:"extractedAt"`
}

// ScoreSnapshot 是某一评分规则版本下对标题文本的评分快照。
type ScoreSnapshot struct {
	RuleVersion  int       `json:"ruleVersion"`
	FactVersion  int       `json:"factVersion"`
	Attraction   float64   `json:"attraction"`
	Completeness float64   `json:"completeness"`
	LengthFit    float64   `json:"lengthFit"`
	Total        float64   `json:"total"`
	Length       int       `json:"length"`
	ScoredAt     time.Time `json:"scoredAt"`
}

// TitleVersion 是一条候选标题的一个不可变版本，改写与回切都会追加新版本。
type TitleVersion struct {
	Version       int           `json:"version"`
	Text          string        `json:"text"`
	Note          string        `json:"note"`
	FactVersion   int           `json:"factVersion"`
	FactSnapshot  FactSet       `json:"factSnapshot"`
	ScoreSnapshot ScoreSnapshot `json:"scoreSnapshot"`
	CreatedAt     time.Time     `json:"createdAt"`
}

// Candidate 是一条候选标题，包含其全部历史版本。
type Candidate struct {
	ID        string         `json:"id"`
	ActiveV   int            `json:"activeVersion"`
	Versions  []TitleVersion `json:"versions"`
	CreatedAt time.Time      `json:"createdAt"`
}

// Comparison 记录一次两条候选的并列比较及选择理由。
type Comparison struct {
	ID         string    `json:"id"`
	CandidateA string    `json:"candidateAId"`
	VersionA   int       `json:"versionA"`
	CandidateB string    `json:"candidateBId"`
	VersionB   int       `json:"versionB"`
	WinnerID   string    `json:"winnerId"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"createdAt"`
}

// FinalChoice 是最终标题选择记录；重新选择会追加新记录，旧记录保留以便审计与回切。
type FinalChoice struct {
	ID           string    `json:"id"`
	CandidateID  string    `json:"candidateId"`
	TitleVersion int       `json:"titleVersion"`
	TitleText    string    `json:"titleText"`
	FactVersion  int       `json:"factVersion"`
	ScoreRule    int       `json:"scoreRuleVersion"`
	Basis        string    `json:"basis"`
	ComparisonID string    `json:"comparisonId,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Project 是一次标题生成任务的完整聚合根。
type Project struct {
	ID           string        `json:"id"`
	Summary      string        `json:"summary"`
	Facts        []FactSet     `json:"facts"`
	ActiveFactV  int           `json:"activeFactVersion"`
	Candidates   []Candidate   `json:"candidates"`
	Comparisons  []Comparison  `json:"comparisons"`
	FinalChoices []FinalChoice `json:"finalChoices"`
	ActiveChoice string        `json:"activeChoiceId"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

// DB 是 JSON 文件的顶层结构。
type DB struct {
	ScoringRuleVersion int                 `json:"scoringRuleVersion"`
	FactRuleVersion    int                 `json:"factRuleVersion"`
	Projects           map[string]*Project `json:"projects"`
}
