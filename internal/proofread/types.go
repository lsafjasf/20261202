package proofread

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	CategorySpelling    = "spelling"
	CategoryPunctuation = "punctuation"
	CategoryRepeat      = "repeat"
	CategoryConsistency = "consistency"

	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"

	StatusOpen     = "open"
	StatusAccepted = "accepted"
	StatusIgnored  = "ignored"
)

type CategoryInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Color       string `json:"color"`
}

var Categories = []CategoryInfo{
	{ID: CategorySpelling, Label: "拼写", Description: "错别字、英文拼写与易混词", Color: "coral"},
	{ID: CategoryPunctuation, Label: "标点", Description: "全半角、重复标点与句末标点", Color: "amber"},
	{ID: CategoryRepeat, Label: "重复", Description: "相邻重复词与叠写", Color: "violet"},
	{ID: CategoryConsistency, Label: "一致性", Description: "术语、数字与日期格式前后不一致", Color: "teal"},
}

type RuleMeta struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Priority    int    `json:"priority"`
	Severity    string `json:"severity"`
	Description string `json:"description"`
}

var RuleCatalog = []RuleMeta{
	{
		ID: "consistency.term", Version: "2.1", Name: "术语统一",
		Category: CategoryConsistency, Priority: 95, Severity: SeverityWarning,
		Description: "同一概念在全文使用不同称谓时，按首选术语给出统一建议",
	},
	{
		ID: "spell.common_typo", Version: "3.4", Name: "常见错别字",
		Category: CategorySpelling, Priority: 90, Severity: SeverityCritical,
		Description: "命中本地错别字词表，含中英文常见拼写错误",
	},
	{
		ID: "repeat.adjacent", Version: "1.8", Name: "相邻重复",
		Category: CategoryRepeat, Priority: 80, Severity: SeverityWarning,
		Description: "检测同一词被连续书写两次，如「我们我们」",
	},
	{
		ID: "punct.duplicate", Version: "1.5", Name: "重复标点",
		Category: CategoryPunctuation, Priority: 70, Severity: SeverityWarning,
		Description: "检测连续重复的书句号、逗号等标点",
	},
	{
		ID: "punct.ascii", Version: "2.0", Name: "全半角标点",
		Category: CategoryPunctuation, Priority: 60, Severity: SeverityWarning,
		Description: "中文语境中误用半角逗号、句号、冒号等标点",
	},
	{
		ID: "consistency.number_format", Version: "1.3", Name: "数字格式统一",
		Category: CategoryConsistency, Priority: 55, Severity: SeverityInfo,
		Description: "百分比等数字表达混用中文与阿拉伯数字格式",
	},
	{
		ID: "consistency.date_format", Version: "1.1", Name: "日期格式统一",
		Category: CategoryConsistency, Priority: 54, Severity: SeverityInfo,
		Description: "日期混用中文年月日与短横线格式",
	},
	{
		ID: "punct.space", Version: "1.2", Name: "标点前空格",
		Category: CategoryPunctuation, Priority: 30, Severity: SeverityInfo,
		Description: "去掉中文标点前的多余空格",
	},
	{
		ID: "punct.missing_terminal", Version: "1.0", Name: "句末标点",
		Category: CategoryPunctuation, Priority: 25, Severity: SeverityInfo,
		Description: "完整句子缺少句末终止标点",
	},
}

var rulesByID = func() map[string]RuleMeta {
	m := make(map[string]RuleMeta, len(RuleCatalog))
	for _, rule := range RuleCatalog {
		m[rule.ID] = rule
	}
	return m
}()

func RuleByID(id string) (RuleMeta, bool) {
	rule, ok := rulesByID[id]
	return rule, ok
}

type Finding struct {
	ID          string  `json:"id"`
	RuleID      string  `json:"ruleId"`
	RuleName    string  `json:"ruleName"`
	RuleVersion string  `json:"ruleVersion"`
	Category    string  `json:"category"`
	Priority    int     `json:"priority"`
	Severity    string  `json:"severity"`
	Message     string  `json:"message"`
	Start       int     `json:"start"`
	End         int     `json:"end"`
	Original    string  `json:"original"`
	Suggestion  string  `json:"suggestion"`
	Confidence  float64 `json:"confidence"`
	Model       string  `json:"model"`
	DetectedAt  string  `json:"detectedAt"`
}

type HistoryEvent struct {
	ID      string `json:"id"`
	At      string `json:"at"`
	Actor   string `json:"actor"`
	Action  string `json:"action"`
	Summary string `json:"summary"`
	Note    string `json:"note,omitempty"`
	RuleID  string `json:"ruleId,omitempty"`
}

type Issue struct {
	ID            string         `json:"id"`
	SentenceIndex int            `json:"sentenceIndex"`
	Sentence      string         `json:"sentence"`
	SentenceStart int            `json:"sentenceStart"`
	SentenceEnd   int            `json:"sentenceEnd"`
	Start         int            `json:"start"`
	End           int            `json:"end"`
	Line          int            `json:"line"`
	Column        int            `json:"column"`
	Category      string         `json:"category"`
	Categories    []string       `json:"categories"`
	Severity      string         `json:"severity"`
	Priority      int            `json:"priority"`
	Title         string         `json:"title"`
	Message       string         `json:"message"`
	Original      string         `json:"original"`
	Suggestion    string         `json:"suggestion"`
	Status        string         `json:"status"`
	Note          string         `json:"note,omitempty"`
	Rules         []Finding      `json:"rules"`
	History       []HistoryEvent `json:"history"`
	CreatedAt     string         `json:"createdAt"`
	UpdatedAt     string         `json:"updatedAt"`
}

type Document struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	Version   int    `json:"version"`
	UpdatedAt string `json:"updatedAt"`
}

type CheckRun struct {
	ID               string `json:"id"`
	Model            string `json:"model"`
	StartedAt        string `json:"startedAt"`
	FinishedAt       string `json:"finishedAt"`
	DurationMS       int64  `json:"durationMs"`
	RuleCount        int    `json:"ruleCount"`
	RawFindingCount  int    `json:"rawFindingCount"`
	MergedIssueCount int    `json:"mergedIssueCount"`
}

type Stats struct {
	Total      int            `json:"total"`
	Open       int            `json:"open"`
	Accepted   int            `json:"accepted"`
	Ignored    int            `json:"ignored"`
	Critical   int            `json:"critical"`
	Warning    int            `json:"warning"`
	Info       int            `json:"info"`
	ByCategory map[string]int `json:"byCategory"`
}

type Report struct {
	Document   Document       `json:"document"`
	Issues     []Issue        `json:"issues"`
	CheckRun   *CheckRun      `json:"checkRun,omitempty"`
	Stats      Stats          `json:"stats"`
	Categories []CategoryInfo `json:"categories"`
	Rules      []RuleMeta     `json:"rules"`
	Model      ModelInfo      `json:"model"`
}

type ModelInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Local       bool   `json:"local"`
}

var SeverityRank = map[string]int{
	SeverityCritical: 3,
	SeverityWarning:  2,
	SeverityInfo:     1,
}

func SortIssues(issues []Issue) {
	sort.SliceStable(issues, func(i, j int) bool {
		si := SeverityRank[issues[i].Severity]
		sj := SeverityRank[issues[j].Severity]
		if si != sj {
			return si > sj
		}
		if issues[i].Priority != issues[j].Priority {
			return issues[i].Priority > issues[j].Priority
		}
		if issues[i].Start != issues[j].Start {
			return issues[i].Start < issues[j].Start
		}
		return issues[i].ID < issues[j].ID
	})
}

func BuildStats(issues []Issue) Stats {
	stats := Stats{ByCategory: map[string]int{}}
	for _, issue := range issues {
		stats.Total++
		categories := issue.Categories
		if len(categories) == 0 {
			categories = []string{issue.Category}
		}
		seen := map[string]bool{}
		for _, category := range categories {
			if !seen[category] {
				stats.ByCategory[category]++
				seen[category] = true
			}
		}
		switch issue.Status {
		case StatusAccepted:
			stats.Accepted++
		case StatusIgnored:
			stats.Ignored++
		default:
			stats.Open++
		}
		switch issue.Severity {
		case SeverityCritical:
			stats.Critical++
		case SeverityWarning:
			stats.Warning++
		default:
			stats.Info++
		}
	}
	return stats
}

func IssueID(sentence string, occurrence int) string {
	normalized := strings.Join(strings.Fields(sentence), "")
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", normalized, occurrence)))
	return "iss_" + hex.EncodeToString(sum[:8])
}

func Now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
