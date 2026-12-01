// Package mockmodel 用本地规则模拟模型调用，
// 将自然语言行动项解析为结构化字段，不依赖任何外部服务。
package mockmodel

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ParsedAction struct {
	Title       string `json:"title"`
	DurationMin int    `json:"durationMin"`
	Due         string `json:"due,omitempty"`
	DependsOn   []int  `json:"dependsOn"`
	Blocked     bool   `json:"blocked"`
}

type CallLog struct {
	At        time.Time      `json:"at"`
	Input     string         `json:"input"`
	Parsed    []ParsedAction `json:"parsed"`
	LatencyMS int            `json:"latencyMs"`
}

type Model struct {
	mu   sync.Mutex
	logs []CallLog
}

func New() *Model { return &Model{} }

var (
	duePattern    = regexp.MustCompile(`(?:截止|deadline|due)[^0-9]{0,6}(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})`)
	hourPattern   = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:个小时|小时|h)`)
	minPattern    = regexp.MustCompile(`(\d+)\s*(?:分钟|分|min)`)
	blockPattern  = regexp.MustCompile(`阻塞|blocked|卡住`)
	dependPattern = regexp.MustCompile(`(?:依赖|depend(?:s|ing)? on|after)\s*[「"]?([^，。;；」"]+)`)
	refPattern    = regexp.MustCompile(`#([0-9A-Za-z一-龥_-]+)`)
)

// Parse 按行解析；每行一条行动项，#编号 用于表达依赖。
func (m *Model) Parse(lines []string) []ParsedAction {
	start := time.Now()
	parsed := make([]ParsedAction, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		action := ParsedAction{Title: stripMarkup(line), DurationMin: 60}

		if match := duePattern.FindStringSubmatch(line); match != nil {
			action.Due = normalizeDate(match[1], match[2], match[3])
		}
		if match := hourPattern.FindStringSubmatch(line); match != nil {
			hours, _ := strconv.ParseFloat(match[1], 64)
			action.DurationMin = int(hours*60 + 0.5)
		}
		if match := minPattern.FindStringSubmatch(line); match != nil {
			minutes, _ := strconv.Atoi(match[1])
			if minutes > action.DurationMin || action.DurationMin == 60 {
				action.DurationMin = minutes
			}
		}
		action.Blocked = blockPattern.MatchString(line)

		if match := dependPattern.FindStringSubmatch(line); match != nil {
			for _, ref := range refPattern.FindAllStringSubmatch(match[1], -1) {
				if seq, err := strconv.Atoi(ref[1]); err == nil {
					action.DependsOn = append(action.DependsOn, seq)
				}
			}
		}
		parsed = append(parsed, action)
	}

	m.mu.Lock()
	m.logs = append(m.logs, CallLog{
		At:        time.Now(),
		Input:     strings.Join(lines, "\n"),
		Parsed:    parsed,
		LatencyMS: int(time.Since(start).Milliseconds()) + 1,
	})
	m.mu.Unlock()
	return parsed
}

func (m *Model) Logs() []CallLog {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]CallLog, len(m.logs))
	copy(out, m.logs)
	return out
}

func normalizeDate(year, month, day string) string {
	month = pad(month)
	day = pad(day)
	return year + "-" + month + "-" + day
}

func pad(value string) string {
	if len(value) == 1 {
		return "0" + value
	}
	return value
}

func stripMarkup(line string) string {
	cleaned := regexp.MustCompile(`\s+`).ReplaceAllString(line, " ")
	return strings.TrimSpace(cleaned)
}
