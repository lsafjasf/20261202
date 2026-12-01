package quality

import (
	"strconv"
	"strings"

	"csvquality/internal/model"
)

// intsJoin renders []int as "1、2、3" for human-facing messages.
func intsJoin(values []int, sep string) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, sep)
}

// CountRuleIssues returns the number of currently live issues (active or
// ignored) produced by a rule.
func CountRuleIssues(ds *model.Dataset, ruleID string) int {
	n := 0
	for _, iss := range ds.Issues {
		if iss.RuleID == ruleID && iss.State != model.IssueResolved {
			n++
		}
	}
	return n
}

// CountKindIssues returns live issue counts grouped by kind and state.
func CountKindIssues(ds *model.Dataset) map[string]int {
	counts := map[string]int{}
	for _, iss := range ds.Issues {
		if iss.State == model.IssueResolved {
			continue
		}
		counts[iss.Kind]++
	}
	return counts
}

// refreshIssueSnapshots updates locational display snapshots of cached
// issues after a mapping/rename without re-executing the checker. Stable
// keys and ignore state are untouched.
func refreshIssueSnapshots(ds *model.Dataset, ruleID string) {
	if ds.Mapping == nil {
		return
	}
	entryByField := map[string]model.MappingEntry{}
	for _, e := range ds.Mapping.Entries {
		if e.FieldID != "" {
			if _, ok := entryByField[e.FieldID]; !ok {
				entryByField[e.FieldID] = e
			}
		}
	}
	fieldByID := map[string]*model.Field{}
	for _, f := range ds.Fields {
		fieldByID[f.ID] = f
	}
	for _, iss := range ds.Issues {
		if iss.RuleID != ruleID || iss.FieldID == "" {
			continue
		}
		if e, ok := entryByField[iss.FieldID]; ok {
			iss.ColumnIndex = e.ColumnIndex
			iss.ColumnName = e.ColumnName
		}
		if f, ok := fieldByID[iss.FieldID]; ok {
			iss.FieldName = f.Name
		}
	}
}
