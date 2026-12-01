package main

import "time"

const schemaVersion = 1

type Workspace struct {
	SchemaVersion       int        `json:"schemaVersion"`
	Job                 Job        `json:"job"`
	CandidateExperience string     `json:"candidateExperience"`
	Questions           []Question `json:"questions"`
}

type Job struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Version      int          `json:"version"`
	Competencies []Competency `json:"competencies"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}

type Competency struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Question struct {
	ID               string          `json:"id"`
	JobID            string          `json:"jobId"`
	JobVersion       int             `json:"jobVersion"`
	CompetencyID     string          `json:"competencyId"`
	CompetencyName   string          `json:"competencyName"`
	Text             string          `json:"text"`
	FollowUps        []string        `json:"followUps"`
	AssessmentPoint  string          `json:"assessmentPoint"`
	Favorite         bool            `json:"favorite"`
	Stale            bool            `json:"stale"`
	StaleReason      string          `json:"staleReason,omitempty"`
	Archived         bool            `json:"archived"`
	Deleted          bool            `json:"deleted"`
	ReplacedByID     string          `json:"replacedById,omitempty"`
	VariantGroup     string          `json:"variantGroup"`
	VariantNo        int             `json:"variantNo"`
	RootQuestionID   string          `json:"rootQuestionId,omitempty"`
	SourceQuestionID string          `json:"sourceQuestionId,omitempty"`
	Source           *QuestionSource `json:"source,omitempty"`
	Origin           string          `json:"origin"`
	Fingerprint      string          `json:"fingerprint"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

type QuestionSource struct {
	QuestionID string `json:"questionId"`
	Question   string `json:"question"`
	JobVersion int    `json:"jobVersion"`
	Competency string `json:"competencyId"`
	Relation   string `json:"relation"`
	CapturedAt string `json:"capturedAt"`
}

type Stats struct {
	Total    int `json:"total"`
	Active   int `json:"active"`
	Stale    int `json:"stale"`
	Favorite int `json:"favorite"`
	Archived int `json:"archived"`
}

type State struct {
	Job                 Job        `json:"job"`
	CandidateExperience string     `json:"candidateExperience"`
	Questions           []Question `json:"questions"`
	Stats               Stats      `json:"stats"`
}

type DraftQuestion struct {
	Text            string
	FollowUps       []string
	AssessmentPoint string
}

type GenerateResult struct {
	State       State      `json:"state"`
	Added       []Question `json:"added"`
	Skipped     int        `json:"skipped"`
	SkipReasons []string   `json:"skipReasons"`
	Message     string     `json:"message"`
}

type ReplaceResult struct {
	State    State    `json:"state"`
	Question Question `json:"question"`
	Message  string   `json:"message"`
}

func (q Question) visible() bool {
	return !q.Deleted
}

func (q Question) active() bool {
	return !q.Deleted && !q.Archived
}
