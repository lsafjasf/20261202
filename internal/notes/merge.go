package notes

import (
	"fmt"
	"strings"
	"time"
)

func mergeDraft(state *State, draft Draft, record *ImportRecord, now time.Time) ([]string, int) {
	newIDs := []string{}
	conflictCount := 0

	for _, incoming := range draft.Concepts {
		key := normalizeKey(incoming.Title)
		if key == "" {
			continue
		}
		concept := findConceptByKey(state, key)
		if concept == nil {
			concept = createConcept(incoming, record, now)
			state.Concepts = append(state.Concepts, concept)
			newIDs = append(newIDs, concept.ID)
		} else {
			conflictCount += mergeConcept(concept, incoming, record, now)
		}
		record.ConceptIDs = appendUniqueID(record.ConceptIDs, concept.ID)
	}
	return newIDs, conflictCount
}

func createConcept(incoming DraftConcept, record *ImportRecord, now time.Time) *Concept {
	chapter := strings.TrimSpace(incoming.Chapter)
	if chapter == "" {
		chapter = "未分章"
	}
	concept := &Concept{
		ID:              newID("concept"),
		Title:           cleanTitle(incoming.Title),
		NormalizedTitle: normalizeKey(incoming.Title),
		Chapter:         chapter,
		Summary:         strings.TrimSpace(incoming.Summary),
		SummaryOrigin:   "model",
		Version:         1,
		Versions:        []ConceptVersion{},
		Examples:        []ContentItem{},
		ReviewQuestions: []ContentItem{},
		Checklist:       []ChecklistItem{},
		Sources:         []Source{},
		MaterialLinks:   []MaterialLink{},
		Conflicts:       []Conflict{},
		HighlightAudit:  []HighlightAudit{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	for _, text := range incoming.Examples {
		text = strings.TrimSpace(text)
		if text == "" || hasContent(concept.Examples, text) {
			continue
		}
		concept.Examples = append(concept.Examples, ContentItem{
			ID:        newID("example"),
			Text:      text,
			ImportID:  record.ID,
			Version:   1,
			CreatedAt: now,
		})
	}
	for _, text := range incoming.ReviewQuestions {
		text = strings.TrimSpace(text)
		if text == "" || hasContent(concept.ReviewQuestions, text) {
			continue
		}
		concept.ReviewQuestions = append(concept.ReviewQuestions, ContentItem{
			ID:        newID("question"),
			Text:      text,
			ImportID:  record.ID,
			Version:   1,
			CreatedAt: now,
		})
	}
	for _, text := range incoming.Checklist {
		text = strings.TrimSpace(text)
		if text == "" || hasChecklist(concept.Checklist, text) {
			continue
		}
		concept.Checklist = append(concept.Checklist, ChecklistItem{
			ID:             newID("check"),
			Text:           text,
			SourceImportID: record.ID,
		})
	}
	concept.Versions = append(concept.Versions, makeVersion(concept, incoming, record, now))
	concept.Sources = append(concept.Sources, makeSource(concept, incoming, record, now))
	return concept
}

func mergeConcept(concept *Concept, incoming DraftConcept, record *ImportRecord, now time.Time) int {
	conflicts := 0
	previousVersion := concept.Version
	concept.Version++

	incomingSummary := strings.TrimSpace(incoming.Summary)
	if incomingSummary != "" && incomingSummary != concept.Summary {
		existingLabel := fmt.Sprintf("已有版本 v%d", previousVersion)
		if concept.SummaryOrigin == "manual" {
			existingLabel = "人工编辑摘要（已保留）"
		}
		concept.Conflicts = append(concept.Conflicts, Conflict{
			ID:            newID("conflict"),
			Field:         "summary",
			ExistingValue: concept.Summary,
			IncomingValue: incomingSummary,
			ExistingLabel: existingLabel,
			IncomingLabel: "本次导入 · " + record.Title,
			ImportID:      record.ID,
			Version:       concept.Version,
			CreatedAt:     now,
		})
		conflicts++
		if concept.SummaryOrigin != "manual" {
			concept.Summary = incomingSummary
			concept.SummaryOrigin = "model"
		}
	}

	incomingChapter := strings.TrimSpace(incoming.Chapter)
	if incomingChapter != "" && concept.Chapter != "" && incomingChapter != concept.Chapter {
		concept.Conflicts = append(concept.Conflicts, Conflict{
			ID:            newID("conflict"),
			Field:         "chapter",
			ExistingValue: concept.Chapter,
			IncomingValue: incomingChapter,
			ExistingLabel: "已有章节（已保留）",
			IncomingLabel: "本次导入 · " + record.Title,
			ImportID:      record.ID,
			Version:       concept.Version,
			CreatedAt:     now,
		})
		conflicts++
	} else if concept.Chapter == "" && incomingChapter != "" {
		concept.Chapter = incomingChapter
	}

	for _, text := range incoming.Examples {
		text = strings.TrimSpace(text)
		if text == "" || hasContent(concept.Examples, text) {
			continue
		}
		concept.Examples = append(concept.Examples, ContentItem{
			ID:        newID("example"),
			Text:      text,
			ImportID:  record.ID,
			Version:   concept.Version,
			CreatedAt: now,
		})
	}
	for _, text := range incoming.ReviewQuestions {
		text = strings.TrimSpace(text)
		if text == "" || hasContent(concept.ReviewQuestions, text) {
			continue
		}
		concept.ReviewQuestions = append(concept.ReviewQuestions, ContentItem{
			ID:        newID("question"),
			Text:      text,
			ImportID:  record.ID,
			Version:   concept.Version,
			CreatedAt: now,
		})
	}
	for _, text := range incoming.Checklist {
		text = strings.TrimSpace(text)
		if text == "" || hasChecklist(concept.Checklist, text) {
			continue
		}
		concept.Checklist = append(concept.Checklist, ChecklistItem{
			ID:             newID("check"),
			Text:           text,
			SourceImportID: record.ID,
		})
	}

	concept.Versions = append(concept.Versions, makeVersion(concept, incoming, record, now))
	concept.Sources = append(concept.Sources, makeSource(concept, incoming, record, now))
	concept.UpdatedAt = now
	return conflicts
}

func makeVersion(concept *Concept, incoming DraftConcept, record *ImportRecord, now time.Time) ConceptVersion {
	chapter := strings.TrimSpace(incoming.Chapter)
	if chapter == "" {
		chapter = concept.Chapter
	}
	return ConceptVersion{
		Version:         concept.Version,
		ImportID:        record.ID,
		Summary:         strings.TrimSpace(incoming.Summary),
		Chapter:         chapter,
		Examples:        append([]string{}, incoming.Examples...),
		ReviewQuestions: append([]string{}, incoming.ReviewQuestions...),
		CreatedAt:       now,
	}
}

func makeSource(concept *Concept, incoming DraftConcept, record *ImportRecord, now time.Time) Source {
	value := strings.TrimSpace(incoming.Excerpt)
	if value == "" {
		value = excerpt(concept.Title+"："+incoming.Summary, 260)
	}
	chapter := strings.TrimSpace(incoming.Chapter)
	if chapter == "" {
		chapter = concept.Chapter
	}
	return Source{
		ID:          newID("source"),
		Kind:        "class_note",
		ImportID:    record.ID,
		Title:       record.Title,
		SessionDate: record.SessionDate,
		Chapter:     chapter,
		Excerpt:     value,
		Version:     concept.Version,
		CreatedAt:   now,
	}
}

func findConceptByKey(state *State, key string) *Concept {
	for _, concept := range state.Concepts {
		if concept.NormalizedTitle == key {
			return concept
		}
		if normalizeKey(concept.Title) == key {
			return concept
		}
	}
	return nil
}

func hasContent(items []ContentItem, text string) bool {
	key := normalizeKey(text)
	for _, item := range items {
		if normalizeKey(item.Text) == key {
			return true
		}
	}
	return false
}

func hasChecklist(items []ChecklistItem, text string) bool {
	key := normalizeKey(text)
	for _, item := range items {
		if normalizeKey(item.Text) == key {
			return true
		}
	}
	return false
}

func appendUniqueID(ids []string, id string) []string {
	for _, existing := range ids {
		if existing == id {
			return ids
		}
	}
	return append(ids, id)
}
