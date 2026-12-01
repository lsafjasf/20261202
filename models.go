package main

import "time"

type BlockerInput struct {
	Title  string `json:"title"`
	Owner  string `json:"owner,omitempty"`
	Status string `json:"status,omitempty"`
	Note   string `json:"note,omitempty"`
}

type Submission struct {
	ID         string         `json:"id"`
	Person     string         `json:"person"`
	Timezone   string         `json:"timezone"`
	Date       string         `json:"date"`
	Yesterday  []string       `json:"yesterday"`
	Today      []string       `json:"today"`
	Blockers   []BlockerInput `json:"blockers"`
	ReportedAt time.Time      `json:"reportedAt"`
	CreatedAt  time.Time      `json:"createdAt"`
	Source     string         `json:"source"`
}

type SourceRef struct {
	Person       string `json:"person"`
	Timezone     string `json:"timezone"`
	Date         string `json:"date"`
	SubmissionID string `json:"submissionId"`
}

type BlockerEvent struct {
	At     time.Time `json:"at"`
	Status string    `json:"status"`
	Owner  string    `json:"owner"`
	Note   string    `json:"note,omitempty"`
	Person string    `json:"person"`
}

type SummaryPoint struct {
	ID       string         `json:"id"`
	Text     string         `json:"text"`
	Owners   []string       `json:"owners"`
	Sources  []SourceRef    `json:"sources"`
	Status   string         `json:"status,omitempty"`
	Timeline []BlockerEvent `json:"timeline,omitempty"`
}

type TopicSection struct {
	ID      string         `json:"id"`
	Topic   string         `json:"topic"`
	Summary string         `json:"summary"`
	Owners  []string       `json:"owners"`
	Points  []SummaryPoint `json:"points"`
}

type Summary struct {
	ID          string         `json:"id"`
	Date        string         `json:"date"`
	Title       string         `json:"title"`
	Intro       string         `json:"intro"`
	Sections    []TopicSection `json:"sections"`
	Sources     []SourceRef    `json:"sources"`
	MergedCount int            `json:"mergedCount"`
	Status      string         `json:"status"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	GeneratedAt time.Time      `json:"generatedAt"`
}

type Draft struct {
	ID        string    `json:"id"`
	SummaryID string    `json:"summaryId"`
	Title     string    `json:"title"`
	Summary   Summary   `json:"summary"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type StoreData struct {
	Submissions []Submission `json:"submissions"`
	Summaries   []Summary    `json:"summaries"`
	Drafts      []Draft      `json:"drafts"`
}

type GenerateRequest struct {
	Date string `json:"date"`
}

type DisplaySummary struct {
	Summary
	SubmissionCount int `json:"submissionCount"`
	PeopleCount     int `json:"peopleCount"`
	TimezoneCount   int `json:"timezoneCount"`
	MergedCount     int `json:"mergedCount"`
}

type Bootstrap struct {
	Date        string          `json:"date"`
	Summary     *DisplaySummary `json:"summary"`
	Submissions []Submission    `json:"submissions"`
	Drafts      []Draft         `json:"drafts"`
	Stats       BootstrapStats  `json:"stats"`
}

type BootstrapStats struct {
	Submissions  int `json:"submissions"`
	People       int `json:"people"`
	Timezones    int `json:"timezones"`
	OpenBlockers int `json:"openBlockers"`
}
