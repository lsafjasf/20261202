package notes

import "time"

const SchemaVersion = 1

type State struct {
	SchemaVersion int            `json:"schemaVersion"`
	Course        Course         `json:"course"`
	Imports       []ImportRecord `json:"imports"`
	Concepts      []*Concept     `json:"concepts"`
	Materials     []Material     `json:"materials"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

type Course struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ImportRecord struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	SessionDate   string    `json:"sessionDate"`
	ChapterHint   string    `json:"chapterHint,omitempty"`
	RawText       string    `json:"rawText"`
	Model         string    `json:"model"`
	ModelVersion  string    `json:"modelVersion"`
	CreatedAt     time.Time `json:"createdAt"`
	ConceptIDs    []string  `json:"conceptIds"`
	ConflictCount int       `json:"conflictCount"`
}

type Concept struct {
	ID              string           `json:"id"`
	Title           string           `json:"title"`
	NormalizedTitle string           `json:"normalizedTitle"`
	Chapter         string           `json:"chapter"`
	Summary         string           `json:"summary"`
	SummaryOrigin   string           `json:"summaryOrigin"`
	SummaryEditedAt *time.Time       `json:"summaryEditedAt,omitempty"`
	SummaryHistory  []SummaryEdit    `json:"summaryHistory"`
	Version         int              `json:"version"`
	Versions        []ConceptVersion `json:"versions"`
	Examples        []ContentItem    `json:"examples"`
	ReviewQuestions []ContentItem    `json:"reviewQuestions"`
	Checklist       []ChecklistItem  `json:"checklist"`
	Sources         []Source         `json:"sources"`
	MaterialLinks   []MaterialLink   `json:"materialLinks"`
	Conflicts       []Conflict       `json:"conflicts"`
	Highlighted     bool             `json:"highlighted"`
	HighlightAudit  []HighlightAudit `json:"highlightAudit"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

type ConceptVersion struct {
	Version         int       `json:"version"`
	ImportID        string    `json:"importId"`
	Summary         string    `json:"summary"`
	Chapter         string    `json:"chapter"`
	Examples        []string  `json:"examples"`
	ReviewQuestions []string  `json:"reviewQuestions"`
	CreatedAt       time.Time `json:"createdAt"`
}

type SummaryEdit struct {
	Previous string    `json:"previous"`
	Next     string    `json:"next"`
	EditedAt time.Time `json:"editedAt"`
}

type ContentItem struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	ImportID  string    `json:"importId"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
}

type ChecklistItem struct {
	ID             string     `json:"id"`
	Text           string     `json:"text"`
	Done           bool       `json:"done"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
	SourceImportID string     `json:"sourceImportId,omitempty"`
}

type Source struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	ImportID    string    `json:"importId"`
	Title       string    `json:"title"`
	SessionDate string    `json:"sessionDate"`
	Chapter     string    `json:"chapter,omitempty"`
	Excerpt     string    `json:"excerpt"`
	Version     int       `json:"version"`
	CreatedAt   time.Time `json:"createdAt"`
}

type MaterialLink struct {
	MaterialID string     `json:"materialId"`
	Active     bool       `json:"active"`
	LinkedAt   time.Time  `json:"linkedAt"`
	UnlinkedAt *time.Time `json:"unlinkedAt,omitempty"`
}

type Material struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Kind      string    `json:"kind"`
	URL       string    `json:"url,omitempty"`
	Citation  string    `json:"citation,omitempty"`
	Chapter   string    `json:"chapter,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type Conflict struct {
	ID             string     `json:"id"`
	Field          string     `json:"field"`
	ExistingValue  string     `json:"existingValue"`
	IncomingValue  string     `json:"incomingValue"`
	ExistingLabel  string     `json:"existingLabel"`
	IncomingLabel  string     `json:"incomingLabel"`
	ImportID       string     `json:"importId"`
	Version        int        `json:"version"`
	CreatedAt      time.Time  `json:"createdAt"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
}

type HighlightAudit struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type ReviewEntry struct {
	ID           string `json:"id"`
	ConceptID    string `json:"conceptId"`
	ConceptTitle string `json:"conceptTitle"`
	Chapter      string `json:"chapter"`
	Text         string `json:"text"`
	Done         bool   `json:"done"`
}

type StateView struct {
	SchemaVersion   int            `json:"schemaVersion"`
	Course          Course         `json:"course"`
	Imports         []ImportRecord `json:"imports"`
	Concepts        []*Concept     `json:"concepts"`
	Materials       []Material     `json:"materials"`
	ReviewChecklist []ReviewEntry  `json:"reviewChecklist"`
	Stats           Stats          `json:"stats"`
	UpdatedAt       time.Time      `json:"updatedAt"`
	SavedAt         time.Time      `json:"savedAt"`
}

type Stats struct {
	Imports       int `json:"imports"`
	Concepts      int `json:"concepts"`
	Highlights    int `json:"highlights"`
	OpenConflicts int `json:"openConflicts"`
	Sources       int `json:"sources"`
	ReviewTotal   int `json:"reviewTotal"`
	ReviewDone    int `json:"reviewDone"`
}
