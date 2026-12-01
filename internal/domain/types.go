package domain

import "time"

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Clause struct {
	ID              string      `json:"id"`
	Title           string      `json:"title"`
	Chapter         string      `json:"chapter"`
	Article         string      `json:"article"`
	Page            int         `json:"page"`
	Summary         string      `json:"summary"`
	Text            string      `json:"text"`
	EmploymentTypes []string    `json:"employment_types"`
	WorkLocations   []string    `json:"work_locations"`
	TriggerKeywords []string    `json:"trigger_keywords"`
	Exceptions      []string    `json:"exceptions"`
	FactsToConfirm  []FactGuide `json:"facts_to_confirm"`
}

type FactGuide struct {
	Question string `json:"question"`
	Reason   string `json:"reason"`
}

type Policy struct {
	Title           string   `json:"title"`
	Version         string   `json:"version"`
	EffectiveFrom   string   `json:"effective_from"`
	EmploymentTypes []Option `json:"employment_types"`
	WorkLocations   []Option `json:"work_locations"`
	Clauses         []Clause `json:"clauses"`
	Digest          string   `json:"-"`
}

type Input struct {
	EmploymentType string `json:"employment_type"`
	WorkLocation   string `json:"work_location"`
	Situation      string `json:"situation"`
}

type FactToConfirm struct {
	Question string `json:"question"`
	Reason   string `json:"reason"`
}

type Assessment struct {
	ClauseID       string          `json:"clause_id"`
	ClauseTitle    string          `json:"clause_title"`
	Chapter        string          `json:"chapter"`
	Article        string          `json:"article"`
	Page           int             `json:"page"`
	Location       string          `json:"location"`
	Summary        string          `json:"summary"`
	Applicability  string          `json:"applicability"`
	Rationale      string          `json:"rationale"`
	Exceptions     []string        `json:"exceptions"`
	FactsToConfirm []FactToConfirm `json:"facts_to_confirm"`
}

type Revision struct {
	Number         int          `json:"number"`
	CreatedAt      time.Time    `json:"created_at"`
	Reason         string       `json:"reason"`
	SourceRevision int          `json:"source_revision,omitempty"`
	Context        Input        `json:"context"`
	PolicyVersion  string       `json:"policy_version"`
	PolicyDigest   string       `json:"policy_digest"`
	Model          string       `json:"model"`
	Assessments    []Assessment `json:"assessments"`
}

type Confirmation struct {
	ID            string    `json:"id"`
	Revision      int       `json:"revision"`
	ClauseID      string    `json:"clause_id"`
	Decision      string    `json:"decision"`
	Note          string    `json:"note"`
	Manager       string    `json:"manager"`
	ConfirmedAt   time.Time `json:"confirmed_at"`
	PolicyVersion string    `json:"policy_version"`
	PolicyDigest  string    `json:"policy_digest"`
}

type Check struct {
	ID              string         `json:"id"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	CurrentRevision int            `json:"current_revision"`
	Revisions       []Revision     `json:"revisions"`
	Confirmations   []Confirmation `json:"confirmations"`
}

type CheckSummary struct {
	ID              string    `json:"id"`
	EmploymentType  string    `json:"employment_type"`
	WorkLocation    string    `json:"work_location"`
	Situation       string    `json:"situation"`
	PolicyVersion   string    `json:"policy_version"`
	CurrentRevision int       `json:"current_revision"`
	UpdatedAt       time.Time `json:"updated_at"`
}

const (
	ApplicabilityLikely      = "likely"
	ApplicabilityPossible    = "possible"
	ApplicabilityConditional = "conditional"

	DecisionApplicable    = "applicable"
	DecisionNotApplicable = "not_applicable"
	DecisionNeedsMoreInfo = "needs_more_info"
)
