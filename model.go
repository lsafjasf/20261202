package main

import "time"

// Feedback 是一位面试官提交的一次评价。
type Feedback struct {
	ID            string         `json:"id"`
	InterviewID   string         `json:"interviewId"`
	Interviewer   string         `json:"interviewer"`
	Role          string         `json:"role"` // interviewer 或 supervisor
	RubricVersion string         `json:"rubricVersion"`
	Scores        map[string]int `json:"scores"`
	Comment       string         `json:"comment"`
	SubmittedAt   time.Time      `json:"submittedAt"`
	// SupersededBy 非空表示该意见已被主管修改覆盖，原文保留可回看。
	SupersededBy string `json:"supersededBy,omitempty"`
}

// DimensionAgg 是某个能力维度在所有面试官间的汇总结果。
type DimensionAgg struct {
	Dimension   string   `json:"dimension"`
	Status      string   `json:"status"` // strength | gap | disagreement | unmergeable
	Reason      string   `json:"reason"`
	Entries     []Source `json:"entries"` // 保留每位面试官的原始评分与评语
	RubricMixed bool     `json:"rubricMixed"`
}

// Source 引用一条原始评价，供回看。
type Source struct {
	FeedbackID    string `json:"feedbackId"`
	Interviewer   string `json:"interviewer"`
	RubricVersion string `json:"rubricVersion"`
	Score         int    `json:"score"`
	Excerpt       string `json:"excerpt"`
}

// Aggregate 是系统对一场面试全部反馈的汇总。
type Aggregate struct {
	Strengths     []DimensionAgg `json:"strengths"`
	Disagreements []DimensionAgg `json:"disagreements"`
	Gaps          []DimensionAgg `json:"gaps"`
	Unmergeable   []DimensionAgg `json:"unmergeable"`
	GeneratedAt   time.Time      `json:"generatedAt"`
}

// Summary 是招聘人员可编辑的汇总结论。
type Summary struct {
	InterviewID string    `json:"interviewId"`
	Conclusion  string    `json:"conclusion"`
	Reviewed    bool      `json:"reviewed"`
	UpdatedBy   string    `json:"updatedBy"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Version     int       `json:"version"`
}

// SummaryVersion 是汇总的一次历史版本，支持回看。
type SummaryVersion struct {
	Version    int       `json:"version"`
	Conclusion string    `json:"conclusion"`
	Reviewed   bool      `json:"reviewed"`
	UpdatedBy  string    `json:"updatedBy"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Note       string    `json:"note"`
}

// Interview 聚合一场面试的全部状态。
type Interview struct {
	ID        string           `json:"id"`
	Candidate string           `json:"candidate"`
	Position  string           `json:"position"`
	Feedbacks []Feedback       `json:"feedbacks"`
	Aggregate *Aggregate       `json:"aggregate,omitempty"`
	Summary   *Summary         `json:"summary,omitempty"`
	Versions  []SummaryVersion `json:"versions,omitempty"`
}

// Store 是顶层持久化结构。
type Store struct {
	Interviews []Interview `json:"interviews"`
}
