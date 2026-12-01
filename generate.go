package main

import (
	"sort"
	"strings"
	"time"
)

var sectionTitles = map[string]string{
	"background": "背景",
	"conclusion": "当前结论",
	"todo":       "待回复事项",
	"gaps":       "信息缺口",
}

var sectionOrder = []string{"background", "conclusion", "todo", "gaps"}

// generateSummary builds a fresh summary for the whole thread.
func generateSummary(t *Thread) *Summary {
	sections := map[string][]Item{
		"background": {},
		"conclusion": {},
		"todo":       {},
	}
	for _, m := range t.Messages {
		if m.CopyOf != "" {
			continue // duplicate copies stay traceable via gaps, not re-summarized
		}
		for i, s := range splitSentences(m.Body) {
			ref := Ref{MessageID: m.ID, Sentence: i}
			switch {
			case containsAny(s, conclusionKeywords):
				sections["conclusion"] = append(sections["conclusion"], Item{Text: s, Refs: []Ref{ref}})
			case containsAny(s, todoKeywords):
				sections["todo"] = append(sections["todo"], Item{Text: s, Refs: []Ref{ref}})
			default:
				sections["background"] = append(sections["background"], Item{Text: s, Refs: []Ref{ref}})
			}
		}
	}
	sum := &Summary{
		ThreadID:     t.ID,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		BasedOnCount: len(t.Messages),
	}
	for _, key := range sectionOrder {
		items := sections[key]
		if key == "gaps" {
			items = detectGaps(t)
		}
		sum.Sections = append(sum.Sections, Section{
			Key:   key,
			Title: sectionTitles[key],
			Items: items,
		})
	}
	return sum
}

// mergeSummary regenerates from the thread but preserves any section that was
// locked in the previous summary. Locked sections keep their user-edited
// items verbatim; unlocked sections are replaced by fresh model output.
func mergeSummary(prev, fresh *Summary) *Summary {
	if prev == nil {
		return fresh
	}
	locked := map[string]Section{}
	for _, sec := range prev.Sections {
		if sec.Locked {
			locked[sec.Key] = sec
		}
	}
	for i, sec := range fresh.Sections {
		if keep, ok := locked[sec.Key]; ok {
			fresh.Sections[i] = keep
		}
	}
	return fresh
}

// normalizeSummary keeps section order/titles canonical after a client edit.
func normalizeSummary(sum *Summary) {
	byKey := map[string]Section{}
	for _, sec := range sum.Sections {
		byKey[sec.Key] = sec
	}
	ordered := make([]Section, 0, len(sectionOrder))
	for _, key := range sectionOrder {
		sec, ok := byKey[key]
		if !ok {
			sec = Section{Key: key}
		}
		sec.Key = key
		sec.Title = sectionTitles[key]
		if sec.Items == nil {
			sec.Items = []Item{}
		}
		ordered = append(ordered, sec)
	}
	sum.Sections = ordered
}

// sortMessagesBySentAt is a helper for display: stable sort by SentAt while
// keeping arrival order for equal/invalid timestamps.
func sortMessagesBySentAt(msgs []Message) {
	sort.SliceStable(msgs, func(i, j int) bool {
		ti, ei := time.Parse(time.RFC3339, msgs[i].SentAt)
		tj, ej := time.Parse(time.RFC3339, msgs[j].SentAt)
		if ei != nil || ej != nil {
			return false
		}
		return ti.Before(tj)
	})
}

// messageSentences exposes sentence splits to the API for trace-back views.
func messageSentences(m Message) []string {
	return splitSentences(strings.ReplaceAll(m.Body, "\r\n", "\n"))
}
