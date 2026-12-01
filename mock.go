package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

type ExtractedAction struct {
	Title   string `json:"title"`
	Owner   string `json:"owner"`
	DueDate string `json:"dueDate"`
}

type ExtractedDecision struct {
	Title       string            `json:"title"`
	Summary     string            `json:"summary"`
	Owner       string            `json:"owner"`
	SourceQuote string            `json:"sourceQuote"`
	Actions     []ExtractedAction `json:"actions"`
}

type Extraction struct {
	Model     string              `json:"model"`
	Summary   string              `json:"summary"`
	Decisions []ExtractedDecision `json:"decisions"`
}

var (
	ownerPattern = regexp.MustCompile(`负责人\s*[：:]\s*([^\s，,；;|｜]+)`)
	duePattern   = regexp.MustCompile(`(?:截止|完成日期|deadline)\s*[：:]\s*([0-9]{4}-[0-9]{2}-[0-9]{2}|[0-9]{1,2}月[0-9]{1,2}日)`)
)

func MockExtract(text string, now time.Time) Extraction {
	lines := splitTranscript(text)
	out := Extraction{
		Model:     "local-rules-mock-v1",
		Decisions: []ExtractedDecision{},
	}
	if len(lines) == 0 {
		return out
	}

	var current *ExtractedDecision
	for _, line := range lines {
		label, body := splitLabel(line)
		switch {
		case strings.Contains(label, "决定"), strings.Contains(label, "决议"):
			if body == "" {
				continue
			}
			out.Decisions = append(out.Decisions, ExtractedDecision{
				Title: body, Summary: "由会议纪要自动整理", Actions: []ExtractedAction{},
			})
			current = &out.Decisions[len(out.Decisions)-1]
		case strings.Contains(label, "行动"), strings.Contains(label, "待办"), strings.Contains(label, "跟进"), strings.Contains(label, "后续"):
			if body == "" {
				continue
			}
			if current == nil {
				fallbackTitle := "会议跟进事项"
				if len(lines[0]) > 0 {
					fallbackTitle = truncateRunes(lines[0], 36)
				}
				out.Decisions = append(out.Decisions, ExtractedDecision{
					Title: fallbackTitle, Summary: "由会议纪要自动整理", Actions: []ExtractedAction{},
				})
				current = &out.Decisions[len(out.Decisions)-1]
			}
			title, owner, due := parseActionLine(body, now)
			current.Actions = append(current.Actions, ExtractedAction{
				Title: title, Owner: owner, DueDate: due,
			})
		case current != nil && body != "" && !strings.Contains(label, "背景"):
			if current.Summary == "由会议纪要自动整理" {
				current.Summary = truncateRunes(body, 80)
			}
		}
	}

	if len(out.Decisions) == 0 {
		out.Decisions = append(out.Decisions, ExtractedDecision{
			Title:   truncateRunes(lines[0], 36),
			Summary: truncateRunes(strings.Join(lines, "；"), 100),
			Actions: []ExtractedAction{},
		})
	}
	totalActions := 0
	for _, d := range out.Decisions {
		totalActions += len(d.Actions)
	}
	out.Summary = fmt.Sprintf("识别出 %d 项决定、%d 项行动建议；所有结果均由本地规则 Mock 生成。",
		len(out.Decisions), totalActions)
	return out
}

func splitTranscript(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	blocks := strings.Split(text, "\n")
	lines := make([]string, 0, len(blocks))
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		block = strings.TrimLeft(block, "-*•·0123456789.、)） ")
		if block != "" {
			lines = append(lines, block)
		}
	}
	return lines
}

func splitLabel(line string) (string, string) {
	for _, sep := range []string{"：", ":"} {
		if idx := strings.Index(line, sep); idx > 0 && idx < 24 {
			return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+len(sep):])
		}
	}
	return "", line
}

func parseActionLine(body string, now time.Time) (string, string, string) {
	owner := "待指派"
	if match := ownerPattern.FindStringSubmatch(body); len(match) > 1 {
		owner = strings.TrimSpace(match[1])
		body = strings.TrimSpace(ownerPattern.ReplaceAllString(body, ""))
	}
	due := now.AddDate(0, 0, 7).Format("2006-01-02")
	if match := duePattern.FindStringSubmatch(body); len(match) > 1 {
		due = parseDue(match[1], now)
		body = strings.TrimSpace(duePattern.ReplaceAllString(body, ""))
	}
	body = strings.Trim(body, "，,；;|｜ ")
	if body == "" {
		body = "跟进会议中的未决事项"
	}
	return body, owner, due
}

func parseDue(value string, now time.Time) string {
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return parsed.Format("2006-01-02")
	}
	var month, day int
	if _, err := fmt.Sscanf(value, "%d月%d日", &month, &day); err == nil {
		due := time.Date(now.Year(), time.Month(month), day, 0, 0, 0, 0, now.Location())
		if due.Before(now.AddDate(0, 0, -180)) {
			due = due.AddDate(1, 0, 0)
		}
		return due.Format("2006-01-02")
	}
	return now.AddDate(0, 0, 7).Format("2006-01-02")
}

func truncateRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

func ImportExtraction(st *State, now time.Time, extraction Extraction, actor string) ([]string, error) {
	if len(extraction.Decisions) == 0 {
		return nil, fmt.Errorf("%w: 没有可导入的决定", ErrConflict)
	}
	var seeds []string
	for _, item := range extraction.Decisions {
		actions := make([]NewActionInput, 0, len(item.Actions))
		for _, action := range item.Actions {
			actions = append(actions, NewActionInput{
				Title: action.Title, Owner: action.Owner, DueDate: action.DueDate,
			})
		}
		input := NewDecisionInput{
			Title: item.Title, Summary: item.Summary, Owner: item.Owner,
			Meeting:     now.Format("01 月 02 日") + " · Mock 纪要导入",
			SourceQuote: item.SourceQuote, Actions: actions,
		}
		added, err := CreateDecision(st, now, input, actor)
		if err != nil {
			return nil, err
		}
		seeds = append(seeds, added...)
	}
	return seeds, nil
}
