package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const mockModelName = "local-mock-v1"

var (
	dateCNPattern    = regexp.MustCompile(`(?:(\d{4})\s*年\s*)?(\d{1,2})\s*月\s*(\d{1,2})\s*日?`)
	dateISOPattern   = regexp.MustCompile(`(?:(\d{4})[-/.])?(\d{1,2})[-/.](\d{1,2})`)
	weekdayPattern   = regexp.MustCompile(`(下)?周([一二三四五六日天])`)
	highPriorityWord = []string{"紧急", "尽快", "阻塞", "P0", "上线", "风险", "投诉"}
	actionWords      = []string{"补齐", "确认", "回复", "完成", "更新", "拉齐", "提交", "评审", "上线", "处理", "跟进"}
)

type extracted struct {
	Title      string
	DueAt      string
	Background string
	Priority   string
	Sources    []SourceRef
	Evidence   []Evidence
}

func stableTaskID(sourceIDs []string) string {
	ids := uniqueSorted(sourceIDs)
	sum := sha256.Sum256([]byte(strings.Join(ids, "\x1f")))
	return "tsk_" + hex.EncodeToString(sum[:8])
}

func uniqueSorted(items []string) []string {
	seen := make(map[string]bool, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		result = append(result, item)
	}
	sort.Strings(result)
	return result
}

func buildDraft(messages []Message, now time.Time) extracted {
	sorted := append([]Message(nil), messages...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].OccurredAt == sorted[j].OccurredAt {
			return sorted[i].ID < sorted[j].ID
		}
		return sorted[i].OccurredAt < sorted[j].OccurredAt
	})

	result := extracted{
		Priority: "normal",
		Sources:  make([]SourceRef, 0, len(sorted)),
		Evidence: make([]Evidence, 0, len(sorted)),
	}
	dueCandidates := make([]time.Time, 0, len(sorted))
	background := make([]string, 0, len(sorted))

	for _, message := range sorted {
		due, dueSource := inferDue(message, now)
		if !due.IsZero() {
			dueCandidates = append(dueCandidates, due)
		}
		if hasAny(strings.ToLower(message.Title+" "+message.Body), highPriorityWord) {
			result.Priority = "high"
		}
		quote, label := selectEvidence(message, dueSource)
		result.Sources = append(result.Sources, sourceFromMessage(message, quote))
		result.Evidence = append(result.Evidence, Evidence{
			MessageID: message.ID,
			Quote:     quote,
			Label:     label,
		})
		background = append(background, backgroundLine(message))
	}

	sort.Slice(dueCandidates, func(i, j int) bool { return dueCandidates[i].Before(dueCandidates[j]) })
	if len(dueCandidates) > 0 {
		result.DueAt = dueCandidates[0].Format("2006-01-02")
	} else {
		result.DueAt = now.AddDate(0, 0, 3).Format("2006-01-02")
	}
	result.Title = draftTitle(sorted)
	result.Background = strings.Join(background, "\n\n") +
		"\n\n建议下一步：确认负责人和交付范围，并依据原文中的时间要求推进。"
	return result
}

func draftTitle(messages []Message) string {
	if len(messages) == 0 {
		return "待整理任务"
	}
	primary := messages[0]
	for _, message := range messages {
		if message.Kind == "email" && primary.Kind != "email" {
			primary = message
			break
		}
	}
	title := cleanTitle(primary.Title)
	for _, word := range actionWords {
		if !strings.Contains(primary.Body, word) || strings.Contains(title, word) {
			continue
		}
		if primary.Kind == "chat" && title != "" {
			title = word + title
		}
		break
	}
	if title == "" {
		title = firstSentence(primary.Body, 24)
	}
	if len(messages) > 1 {
		title += fmt.Sprintf(" 等 %d 项", len(messages))
	}
	if utf8.RuneCountInString(title) > 42 {
		title = truncateRunes(title, 41) + "…"
	}
	return title
}

func cleanTitle(title string) string {
	title = strings.TrimSpace(title)
	for _, prefix := range []string{"Re:", "RE:", "Fwd:", "FW:", "回复："} {
		title = strings.TrimSpace(strings.TrimPrefix(title, prefix))
	}
	return title
}

func sourceFromMessage(message Message, quote string) SourceRef {
	return SourceRef{
		MessageID:  message.ID,
		Kind:       message.Kind,
		Title:      message.Title,
		Sender:     message.Sender,
		OccurredAt: message.OccurredAt,
		Quote:      quote,
		URL:        "#message/" + message.ID,
	}
}

func backgroundLine(message Message) string {
	kind := "聊天记录"
	if message.Kind == "email" {
		kind = "邮件"
	}
	text := strings.TrimSpace(strings.ReplaceAll(message.Body, "\n", " "))
	text = truncateRunes(text, 150)
	return fmt.Sprintf("%s（%s）提出：%s", message.Sender, kind, text)
}

func selectEvidence(message Message, dueSource string) (string, string) {
	sentences := splitSentences(message.Body)
	for _, sentence := range sentences {
		if hasAny(sentence, []string{"前", "截止", "评审", "回复", "完成", "尽快", "今天", "明天"}) {
			label := "行动依据"
			if dueSource != "" {
				label = "时间与行动依据"
			}
			return truncateRunes(sentence, 120), label
		}
	}
	return truncateRunes(strings.TrimSpace(message.Body), 120), "原始上下文"
}

func splitSentences(text string) []string {
	replacer := strings.NewReplacer("\n", "。", "！", "。", "？", "。", ";", "。", "；", "。")
	parts := strings.Split(replacer.Replace(text), "。")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part+"。")
		}
	}
	return result
}

func firstSentence(text string, limit int) string {
	parts := splitSentences(text)
	if len(parts) == 0 {
		return truncateRunes(text, limit)
	}
	return truncateRunes(parts[0], limit)
}

func hasAny(text string, words []string) bool {
	for _, word := range words {
		if strings.Contains(strings.ToLower(text), strings.ToLower(word)) {
			return true
		}
	}
	return false
}

func truncateRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit])
}

func inferDue(message Message, now time.Time) (time.Time, string) {
	text := message.Title + " " + message.Body
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	candidates := make([]struct {
		date  time.Time
		label string
	}, 0)
	add := func(date time.Time, label string) {
		candidates = append(candidates, struct {
			date  time.Time
			label string
		}{date, label})
	}
	hasExplicitDate := false

	for _, match := range dateCNPattern.FindAllStringSubmatch(text, -1) {
		hasExplicitDate = true
		year := today.Year()
		if match[1] != "" {
			fmt.Sscanf(match[1], "%d", &year)
		}
		due := time.Date(year, time.Month(atoi(match[2])), atoi(match[3]), 0, 0, 0, 0, now.Location())
		if match[1] == "" && due.Before(today.AddDate(0, 0, -30)) {
			due = due.AddDate(1, 0, 0)
		}
		add(due, match[0])
	}
	for _, match := range dateISOPattern.FindAllStringSubmatch(text, -1) {
		hasExplicitDate = true
		year := today.Year()
		if match[1] != "" {
			fmt.Sscanf(match[1], "%d", &year)
		}
		due := time.Date(year, time.Month(atoi(match[2])), atoi(match[3]), 0, 0, 0, 0, now.Location())
		if match[1] == "" && due.Before(today.AddDate(0, 0, -30)) {
			due = due.AddDate(1, 0, 0)
		}
		add(due, match[0])
	}
	hasRelativeDate := false
	relative := []struct {
		words  []string
		offset int
		label  string
	}{
		{[]string{"今天", "下班前"}, 0, "今天"},
		{[]string{"明天"}, 1, "明天"},
		{[]string{"后天"}, 2, "后天"},
	}
	for _, item := range relative {
		if hasAny(text, item.words) {
			hasRelativeDate = true
			add(today.AddDate(0, 0, item.offset), item.label)
		}
	}
	if strings.Contains(text, "月底") {
		hasRelativeDate = true
		add(time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, now.Location()), "月底")
	}
	if !hasExplicitDate && !hasRelativeDate {
		for _, match := range weekdayPattern.FindAllStringSubmatch(text, -1) {
			target := map[string]time.Weekday{
				"一": time.Monday, "二": time.Tuesday, "三": time.Wednesday,
				"四": time.Thursday, "五": time.Friday, "六": time.Saturday,
				"日": time.Sunday, "天": time.Sunday,
			}[match[2]]
			diff := (int(target) - int(today.Weekday()) + 7) % 7
			if match[1] == "下" {
				diff += 7
			}
			add(today.AddDate(0, 0, diff), match[0])
		}
	}
	if len(candidates) == 0 {
		return time.Time{}, ""
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].date.Before(candidates[j].date) })
	return candidates[0].date, candidates[0].label
}

func atoi(value string) int {
	result := 0
	for _, char := range value {
		if char < '0' || char > '9' {
			continue
		}
		result = result*10 + int(char-'0')
	}
	return result
}
