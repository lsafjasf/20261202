package api

import (
	"net/http"
	"time"

	"csvquality/internal/model"
	"csvquality/internal/quality"
	"csvquality/internal/seed"
)

func buildDemoState() *model.State { return seed.BuildDemo() }

// issueCounts is the summary shown on the result cards.
type issueCounts struct {
	Total    int            `json:"total"`
	Active   int            `json:"active"`
	Ignored  int            `json:"ignored"`
	Resolved int            `json:"resolved"`
	ByKind   map[string]int `json:"byKind"`
}

func countIssues(ds *model.Dataset) issueCounts {
	c := issueCounts{ByKind: map[string]int{}}
	for _, iss := range ds.Issues {
		switch iss.State {
		case model.IssueActive:
			c.Active++
			c.Total++
			c.ByKind[iss.Kind]++
		case model.IssueIgnored:
			c.Ignored++
			c.Total++
			c.ByKind[iss.Kind]++
		case model.IssueResolved:
			c.Resolved++
		}
	}
	for _, k := range []string{model.KindMissing, model.KindDuplicate, model.KindFormat, model.KindOutlier} {
		if _, ok := c.ByKind[k]; !ok {
			c.ByKind[k] = 0
		}
	}
	return c
}

// datasetSummary is the list-row projection.
type datasetSummary struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	Filename       string      `json:"filename"`
	RowCount       int         `json:"rowCount"`
	ColumnCount    int         `json:"columnCount"`
	RuleCount      int         `json:"ruleCount"`
	CreatedAt      time.Time   `json:"createdAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
	LastRunAt      *time.Time  `json:"lastRunAt,omitempty"`
	Counts         issueCounts `json:"counts"`
	MappingVersion int         `json:"mappingVersion"`
}

func summarizeDataset(ds *model.Dataset) datasetSummary {
	s := datasetSummary{
		ID:        ds.ID,
		Name:      ds.Name,
		RuleCount: len(ds.Rules),
		CreatedAt: ds.CreatedAt,
		UpdatedAt: ds.UpdatedAt,
		Counts:    countIssues(ds),
	}
	if ds.Revision != nil {
		s.Filename = ds.Revision.Filename
		s.RowCount = ds.Revision.RowCount
		s.ColumnCount = len(ds.Revision.Header)
	}
	if ds.Mapping != nil {
		s.MappingVersion = ds.Mapping.Version
	}
	if len(ds.Runs) > 0 {
		t := ds.Runs[len(ds.Runs)-1].At
		s.LastRunAt = &t
	}
	return s
}

// revisionView includes a small preview for the mapping screen.
type revisionView struct {
	ID         string      `json:"id"`
	Filename   string      `json:"filename"`
	UploadedAt time.Time   `json:"uploadedAt"`
	Header     []string    `json:"header"`
	RowCount   int         `json:"rowCount"`
	SHA256     string      `json:"sha256"`
	Preview    []model.Row `json:"preview"`
}

// datasetDetail is the full workspace projection used by the UI tabs.
type datasetDetail struct {
	ID         string                         `json:"id"`
	Name       string                         `json:"name"`
	CreatedAt  time.Time                      `json:"createdAt"`
	UpdatedAt  time.Time                      `json:"updatedAt"`
	RevisionID string                         `json:"revisionId"`
	Revision   *revisionView                  `json:"revision"`
	Fields     []*model.Field                 `json:"fields"`
	Mapping    *model.Mapping                 `json:"mapping"`
	Rules      []*model.Rule                  `json:"rules"`
	Runs       []model.RunRecord              `json:"runs"`
	RunStates  map[string]*model.RuleRunState `json:"runStates"`
	Plan       []quality.PlanEntry            `json:"plan"`
	Counts     issueCounts                    `json:"counts"`
	ModelName  string                         `json:"modelName"`
}

func detailView(ds *model.Dataset, modelName string) datasetDetail {
	d := datasetDetail{
		ID:         ds.ID,
		Name:       ds.Name,
		CreatedAt:  ds.CreatedAt,
		UpdatedAt:  ds.UpdatedAt,
		RevisionID: ds.RevisionID,
		Fields:     ds.Fields,
		Mapping:    ds.Mapping,
		Rules:      ds.Rules,
		Runs:       ds.Runs,
		RunStates:  ds.RunStates,
		Plan:       quality.Plan(ds),
		Counts:     countIssues(ds),
		ModelName:  modelName,
	}
	if ds.Revision != nil {
		preview := ds.Revision.Rows
		if len(preview) > 8 {
			preview = preview[:8]
		}
		d.Revision = &revisionView{
			ID:         ds.Revision.ID,
			Filename:   ds.Revision.Filename,
			UploadedAt: ds.Revision.UploadedAt,
			Header:     ds.Revision.Header,
			RowCount:   ds.Revision.RowCount,
			SHA256:     ds.Revision.SHA256,
			Preview:    preview,
		}
	}
	return d
}

// actorFrom resolves the audit actor from a request body value or header.
func actorFrom(r *http.Request, bodyActor string) string {
	if bodyActor != "" {
		return bodyActor
	}
	if a := r.Header.Get("X-Actor"); a != "" {
		return a
	}
	return "本地用户"
}
