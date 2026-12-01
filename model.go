package main

import "time"

// KeyPoint 是题目的一个得分要点，关联提示与复习段落。
type KeyPoint struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`     // 要点描述
	Keywords []string `json:"keywords"` // 命中任一关键词即视为覆盖
	Hint     string   `json:"hint"`     // 未覆盖时给出的提示（前端可展开）
	Section  string   `json:"section"`  // 推荐复习段落
}

// Question 题目。
type Question struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Prompt          string     `json:"prompt"`
	ReferenceAnswer string     `json:"referenceAnswer"`
	WrongPhrases    []string   `json:"wrongPhrases"` // 常见错误表述，用于定位错误位置
	KeyPoints       []KeyPoint `json:"keyPoints"`
	HideAnswer      bool       `json:"hideAnswer"` // 教师可隐藏参考答案
}

// RulePoint 评分规则中单个要点的权重。
type RulePoint struct {
	KeyPointID string `json:"keyPointId"`
	Weight     int    `json:"weight"`
}

// ScoringRule 评分规则，Version 随教师调整递增。
type ScoringRule struct {
	QuestionID string      `json:"questionId"`
	Version    int         `json:"version"`
	Points     []RulePoint `json:"points"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// ErrorItem 反馈中的一处错误定位。
type ErrorItem struct {
	Location string `json:"location"` // 在答案中的位置描述
	Message  string `json:"message"`
}

// Feedback 一次评分产生的反馈，追加保存、从不覆盖。
type Feedback struct {
	ID             string      `json:"id"`
	SubmissionID   string      `json:"submissionId"`
	RuleVersion    int         `json:"ruleVersion"`
	Score          int         `json:"score"`
	MaxScore       int         `json:"maxScore"`
	Errors         []ErrorItem `json:"errors"`
	Hints          []string    `json:"hints"`
	ReviewSections []string    `json:"reviewSections"`
	Rejudged       bool        `json:"rejudged"` // true 表示规则调整后的重判结果
	CreatedAt      time.Time   `json:"createdAt"`
}

// Submission 一次作答。同一答案多次提交会生成多条记录。
type Submission struct {
	ID                 string    `json:"id"`
	QuestionID         string    `json:"questionId"`
	StudentID          string    `json:"studentId"`
	Answer             string    `json:"answer"`
	Attempt            int       `json:"attempt"`
	FeedbackID         string    `json:"feedbackId"`         // 历史成绩（首次评分）
	RejudgedFeedbackID string    `json:"rejudgedFeedbackId"` // 规则调整后的重判结果，可为空
	CreatedAt          time.Time `json:"createdAt"`
}

// Store 内存数据 + JSON 文件持久化。
type Store struct {
	Questions   []Question             `json:"questions"`
	Rules       map[string]ScoringRule `json:"rules"` // key: questionID
	Submissions []Submission           `json:"submissions"`
	Feedbacks   []Feedback             `json:"feedbacks"`
}
