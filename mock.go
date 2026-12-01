package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// This file is the local mock "model". It scores a thread from three
// signals: deadline, sender importance, and todo keywords in the content,
// and always explains itself with human-readable reasons.

var vipSenders = map[string]string{
	"boss@corp.com":     "直属上级",
	"ceo@corp.com":      "CEO",
	"pm@corp.com":       "项目经理",
	"alerts@bank.com":   "银行告警",
	"security@corp.com": "安全团队",
}

var todoKeywords = []string{
	"action required", "please review", "please approve", "asap", "urgent",
	"follow up", "sign off", "rsvp", "待办", "请处理", "请审批", "请回复",
	"尽快", "务必", "截止",
}

var datePattern = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)

var cnDeadlineWords = map[string]time.Duration{
	"今天": 0, "今日": 0, "明天": 24 * time.Hour, "后天": 48 * time.Hour,
	"本周": 4 * 24 * time.Hour, "下周": 9 * 24 * time.Hour,
}

var enDeadlineWords = map[string]time.Duration{
	"today": 0, "tomorrow": 24 * time.Hour, "eod": 0, "eow": 4 * 24 * time.Hour,
	"this week": 4 * 24 * time.Hour, "next week": 9 * 24 * time.Hour,
}

type scoreResult struct {
	priority Priority
	reasons  []string
}

// scoreThread evaluates the whole thread (all merged messages) and returns a
// priority plus reasons. Called on ingest and on incremental re-rank.
func scoreThread(t *Thread, now time.Time) scoreResult {
	score := 0
	var reasons []string

	var text strings.Builder
	latest := now
	for _, m := range t.Messages {
		text.WriteString(m.Subject)
		text.WriteString("\n")
		text.WriteString(m.Body)
		text.WriteString("\n")
		if m.Date.After(latest) || latest.Equal(now) {
			latest = m.Date
		}
	}
	body := text.String()
	lower := strings.ToLower(body)

	// Signal 1: deadline proximity.
	if dl, ok := findDeadline(body, lower, latest); ok {
		hours := time.Until(dl).Hours()
		switch {
		case hours <= 24:
			score += 3
			reasons = append(reasons, fmt.Sprintf("截止时间临近（%s，不足24小时）", dl.Format("2006-01-02 15:04")))
		case hours <= 72:
			score += 2
			reasons = append(reasons, fmt.Sprintf("截止时间较近（%s，3天内）", dl.Format("2006-01-02 15:04")))
		default:
			score += 1
			reasons = append(reasons, fmt.Sprintf("存在截止时间（%s）", dl.Format("2006-01-02 15:04")))
		}
	}

	// Signal 2: sender importance.
	vipFound := false
	for _, m := range t.Messages {
		from := strings.ToLower(m.From)
		for vip, label := range vipSenders {
			if strings.Contains(from, vip) {
				score += 2
				reasons = append(reasons, fmt.Sprintf("发件人为重要联系人（%s）", label))
				vipFound = true
				break
			}
		}
		if vipFound {
			break
		}
	}
	if !vipFound && len(t.Messages) > 0 &&
		strings.HasSuffix(strings.ToLower(t.Messages[0].From), "@corp.com") {
		score += 1
		reasons = append(reasons, "发件人来自公司内部域名")
	}

	// Signal 3: todo keywords in content.
	hits := 0
	for _, kw := range todoKeywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			hits++
		}
	}
	if hits > 0 {
		score += hits
		reasons = append(reasons, fmt.Sprintf("内容包含 %d 个待办关键词", hits))
	}

	var p Priority
	switch {
	case score >= 5:
		p = PriorityHigh
	case score >= 2:
		p = PriorityMedium
	default:
		p = PriorityLow
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "无截止时间、重要发件人或待办关键词")
	}
	return scoreResult{priority: p, reasons: reasons}
}

// findDeadline extracts the nearest deadline mentioned in the text.
func findDeadline(body, lower string, ref time.Time) (time.Time, bool) {
	var best time.Time
	found := false
	consider := func(dl time.Time) {
		if !found || dl.Before(best) {
			best, found = dl, true
		}
	}
	for _, m := range datePattern.FindAllStringSubmatch(body, -1) {
		if d, err := time.Parse("2006-01-02", m[1]); err == nil {
			consider(d.Add(18 * time.Hour))
		}
	}
	for word, delta := range cnDeadlineWords {
		if strings.Contains(body, word) {
			consider(endOfDay(ref.Add(delta)))
		}
	}
	for word, delta := range enDeadlineWords {
		if strings.Contains(lower, word) {
			consider(endOfDay(ref.Add(delta)))
		}
	}
	return best, found
}

func endOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 18, 0, 0, 0, t.Location())
}
