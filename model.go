package main

import (
	"encoding/json"
	"fmt"
	"time"
)

const (
	DimFacts        = "facts"
	DimCitations    = "citations"
	DimCompleteness = "completeness"
	DimExpression   = "expression"
)

const (
	SideA    = "A"
	SideB    = "B"
	SideTie  = "tie"
	SideSkip = "unable"
)

var dimensionOrder = []string{DimFacts, DimCitations, DimCompleteness, DimExpression}

var dimensionMeta = map[string]struct {
	Label       string
	Description string
}{
	DimFacts:        {"事实准确", "事实、数字和结论是否可靠"},
	DimCitations:    {"引用可靠", "引用是否相关、可核验且支持结论"},
	DimCompleteness: {"信息完整", "是否覆盖问题关键要求与边界"},
	DimExpression:   {"表达质量", "结构、清晰度与可读性"},
}

type Model struct {
	ID    string `json:"id"`
	Alias string `json:"alias"`
}

type Citation struct {
	Title  string `json:"title"`
	Source string `json:"source"`
	URL    string `json:"url"`
	Quote  string `json:"quote"`
}

type Input struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Domain       string   `json:"domain"`
	Prompt       string   `json:"prompt"`
	Context      string   `json:"context"`
	Requirements []string `json:"requirements"`
}

type MockResponse struct {
	ID        string     `json:"id"`
	InputID   string     `json:"input_id"`
	ModelID   string     `json:"model_id"`
	Text      string     `json:"text"`
	Citations []Citation `json:"citations"`
}

type Dataset struct {
	Version   string         `json:"version"`
	Models    []Model        `json:"models"`
	Inputs    []Input        `json:"inputs"`
	Responses []MockResponse `json:"responses"`
}

type TaskInput struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Domain       string   `json:"domain"`
	Prompt       string   `json:"prompt"`
	Context      string   `json:"context"`
	Requirements []string `json:"requirements"`
}

type TaskResponse struct {
	Text      string     `json:"text"`
	Citations []Citation `json:"citations"`
}

type Task struct {
	TaskID       string         `json:"task_id"`
	Input        TaskInput      `json:"input"`
	Left         TaskResponse   `json:"left"`
	Right        TaskResponse   `json:"right"`
	Attempt      int            `json:"attempt"`
	PriorReviews int            `json:"prior_reviews"`
	Dataset      string         `json:"dataset_version"`
	Dimensions   []DimensionDTO `json:"dimensions"`
}

type DimensionDTO struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

type TaskRef struct {
	InputID         string
	LeftResponseID  string
	RightResponseID string
}

func (t TaskRef) SeriesPart() string {
	first, second := t.LeftResponseID, t.RightResponseID
	if first > second {
		first, second = second, first
	}
	return fmt.Sprintf("%s|%s|%s", t.InputID, first, second)
}

type SubmitRequest struct {
	TaskID      string            `json:"task_id"`
	EvaluatorID string            `json:"evaluator_id"`
	RequestID   string            `json:"request_id"`
	Preference  string            `json:"preference"`
	Dimensions  map[string]string `json:"dimensions"`
	Reason      string            `json:"reason"`
	ReasonTags  []string          `json:"reason_tags"`
}

type ConsistencyCheck struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Passed  bool   `json:"passed"`
	Detail  string `json:"detail"`
	Warning bool   `json:"warning,omitempty"`
}

type Consistency struct {
	Status  string             `json:"status"`
	Summary string             `json:"summary"`
	Checks  []ConsistencyCheck `json:"checks"`
}

type Evaluation struct {
	ID              string            `json:"id"`
	RequestID       string            `json:"request_id"`
	SeriesKey       string            `json:"series_key"`
	Version         int               `json:"version"`
	SupersedesID    string            `json:"supersedes_id,omitempty"`
	EvaluatorID     string            `json:"evaluator_id"`
	InputID         string            `json:"input_id"`
	LeftResponseID  string            `json:"left_response_id"`
	RightResponseID string            `json:"right_response_id"`
	Preference      string            `json:"preference"`
	Dimensions      map[string]string `json:"dimensions"`
	Reason          string            `json:"reason"`
	ReasonTags      []string          `json:"reason_tags"`
	Consistency     Consistency       `json:"consistency"`
	DatasetVersion  string            `json:"dataset_version"`
	CreatedAt       time.Time         `json:"created_at"`
}

type SubmitResult struct {
	Evaluation    Evaluation `json:"evaluation"`
	Created       bool       `json:"created"`
	Version       int        `json:"version"`
	Canonical     bool       `json:"canonical"`
	RetainedTotal int        `json:"retained_total"`
	Message       string     `json:"message"`
}

type SummaryThreshold struct {
	TotalSamples    int `json:"total_samples"`
	ModelDecisions  int `json:"model_decisions"`
	DimensionVotes  int `json:"dimension_votes"`
	RequiredSamples int `json:"required_samples"`
}

type ModelSummary struct {
	Alias         string         `json:"alias"`
	Decisions     int            `json:"decisions"`
	Wins          int            `json:"wins"`
	Losses        int            `json:"losses"`
	Ties          int            `json:"ties"`
	WinRate       *float64       `json:"win_rate,omitempty"`
	Status        string         `json:"status"`
	DimensionWins map[string]int `json:"dimension_wins"`
}

type DimensionSummary struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Decisions  int      `json:"decisions"`
	AReplies   int      `json:"a_replies"`
	BReplies   int      `json:"b_replies"`
	Ties       int      `json:"ties"`
	Status     string   `json:"status"`
	Leader     string   `json:"leader,omitempty"`
	LeaderRate *float64 `json:"leader_rate,omitempty"`
}

type Summary struct {
	Status         string             `json:"status"`
	Conclusion     string             `json:"conclusion"`
	SampleSize     int                `json:"sample_size"`
	RetainedTotal  int                `json:"retained_total"`
	Deduplicated   int                `json:"deduplicated"`
	Threshold      SummaryThreshold   `json:"threshold"`
	Leader         *ModelSummary      `json:"leader,omitempty"`
	Models         []ModelSummary     `json:"models"`
	Dimensions     []DimensionSummary `json:"dimensions"`
	DatasetVersion string             `json:"dataset_version"`
	GeneratedAt    time.Time          `json:"generated_at"`
}

func (c Consistency) JSON() json.RawMessage {
	data, _ := json.Marshal(c)
	return data
}
