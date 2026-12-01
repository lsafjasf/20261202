package main

import "time"

const (
	kindMock       = "mock"
	kindManual     = "manual"
	kindMerge      = "merge"
	kindLocalize   = "localization"
	kindAlign      = "alignment"
	kindConflict   = "conflict"
	kindLegacy     = "legacy"
	flagBroad      = "broad"
	flagDuplicate  = "duplicate"
	conflictStale  = "stale_save"
	conflictLocked = "locked_clause"
	conflictManual = "manual_clause"
	conflictMerge  = "merge_choice"
)

type JobInput struct {
	Title            string   `json:"title"`
	Responsibilities []string `json:"responsibilities"`
	Skills           []string `json:"skills"`
	TeamBackground   string   `json:"teamBackground"`
	Locale           string   `json:"locale,omitempty"`
}

type Job struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	Responsibilities []string   `json:"responsibilities"`
	Skills           []string   `json:"skills"`
	TeamBackground   string     `json:"teamBackground"`
	Versions         []*Version `json:"versions"`
	CreatedAt        string     `json:"createdAt"`
	UpdatedAt        string     `json:"updatedAt"`
}

type Version struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Locale    string           `json:"locale"`
	Origin    string           `json:"origin"`
	Revision  int              `json:"revision"`
	BasedOn   string           `json:"basedOn,omitempty"`
	CreatedAt string           `json:"createdAt"`
	UpdatedAt string           `json:"updatedAt"`
	Sections  []*Section       `json:"sections"`
	Quality   []QualityFlag    `json:"quality"`
	Conflicts []ConflictRecord `json:"conflicts"`
}

type Section struct {
	ID         string       `json:"id"`
	Type       string       `json:"type"`
	Heading    string       `json:"heading"`
	Text       string       `json:"text"`
	Locked     bool         `json:"locked"`
	Source     Source       `json:"source"`
	Provenance []Provenance `json:"provenance"`
}

type Source struct {
	Kind  string `json:"kind"`
	Ref   string `json:"ref,omitempty"`
	Label string `json:"label"`
}

type Provenance struct {
	VersionID   string `json:"versionId,omitempty"`
	VersionName string `json:"versionName,omitempty"`
	ClauseID    string `json:"clauseId,omitempty"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	At          string `json:"at"`
}

type QualityFlag struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Severity    string   `json:"severity"`
	SectionIDs  []string `json:"sectionIds"`
	Message     string   `json:"message"`
	Suggestion  string   `json:"suggestion"`
	MatchedText []string `json:"matchedText,omitempty"`
}

type ConflictRecord struct {
	ID             string       `json:"id"`
	Kind           string       `json:"kind"`
	SectionID      string       `json:"sectionId,omitempty"`
	Message        string       `json:"message"`
	ResolutionHint string       `json:"resolutionHint"`
	Left           ConflictSide `json:"left"`
	Right          ConflictSide `json:"right"`
	Suggestion     string       `json:"suggestion,omitempty"`
}

type ConflictSide struct {
	VersionID   string `json:"versionId"`
	VersionName string `json:"versionName"`
	SectionID   string `json:"sectionId,omitempty"`
	Heading     string `json:"heading,omitempty"`
	Text        string `json:"text"`
	SourceKind  string `json:"sourceKind,omitempty"`
	Locked      bool   `json:"locked"`
}

type ClauseDiff struct {
	SectionID  string     `json:"sectionId"`
	Heading    string     `json:"heading"`
	Status     string     `json:"status"`
	Left       *Section   `json:"left,omitempty"`
	Right      *Section   `json:"right,omitempty"`
	LeftDiff   []DiffSpan `json:"leftDiff,omitempty"`
	RightDiff  []DiffSpan `json:"rightDiff,omitempty"`
	Conflict   bool       `json:"conflict"`
	Resolution string     `json:"resolution,omitempty"`
}

type DiffSpan struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Comparison struct {
	JobID     string           `json:"jobId"`
	Left      VersionSummary   `json:"left"`
	Right     VersionSummary   `json:"right"`
	Clauses   []ClauseDiff     `json:"clauses"`
	Conflicts []ConflictRecord `json:"conflicts"`
}

type VersionSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Locale    string `json:"locale"`
	Origin    string `json:"origin"`
	Revision  int    `json:"revision"`
	CreatedAt string `json:"createdAt"`
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
