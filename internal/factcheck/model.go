package factcheck

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	CategoryCompany = "company"
	CategoryProduct = "product"
	CategoryTime    = "time"
	CategoryNumber  = "number"
	CategoryQuote   = "quote"
)

const (
	StatusUnverified  = "unverified"
	StatusConfirmed   = "confirmed"
	StatusInvalidated = "invalidated"
)

const (
	LevelHigh   = "high"
	LevelMedium = "medium"
	LevelLow    = "low"
)

type Span struct {
	Start     int `json:"start"`
	End       int `json:"end"`
	Paragraph int `json:"paragraph"`
	Line      int `json:"line"`
	Column    int `json:"column"`
}

type Draft struct {
	Category   string  `json:"category"`
	Value      string  `json:"value"`
	Span       Span    `json:"span"`
	Context    string  `json:"context"`
	Confidence float64 `json:"confidence"`
	Model      string  `json:"model"`
}

type Model interface {
	Extract(ctx context.Context, text string) ([]Draft, error)
}

type LocalMock struct{}

func NewLocalMock() *LocalMock {
	return &LocalMock{}
}

type match struct {
	category string
	value    string
	start    int
	end      int
	score    float64
}

var (
	quotedTextRe = regexp.MustCompile(`[“「『]([^”」』\n]{2,180})[”」』]|"([^"\n]{2,180})"`)
	dateTimeRe   = regexp.MustCompile(`(?:\d{4}年)?(?:\d{1,2}月)?\d{1,2}日(?:上午|下午|晚上|晚间)?(?:\d{1,2}时(?:\d{1,2}分)?)?|\d{4}年(?:\d{1,2}月)?(?:\d{1,2}日)?|\d{4}[-/]\d{1,2}[-/]\d{1,2}(?:[T ]\d{1,2}:\d{2})?|(?:今天|今日|昨天|昨日|明天|本周|上周|下周|本月|上月|下月|今年|明年|去年|第[一二三四1-4]季度|Q[1-4](?:\s*\d{4})?)`)
	numberRe     = regexp.MustCompile(`(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d+)?\s*(?:%|％|亿美元|万美元|亿元|万元|(?:亿|万)(?:台|套|名|人|家|个|项|款|公里|千米|小时|分钟|秒)?|元|美元|欧元|倍|台|套|名|人|家|个|项|款|公里|千米|小时|分钟|秒|克|千克|厘米|毫米)`)
	companyTail  = regexp.MustCompile(`股份有限公司|有限责任公司|有限公司|集团|公司|科技|智能|控股|Corporation|Corp\.|Incorporated|Inc\.|Ltd\.|LLC`)
	announceVerb = regexp.MustCompile(`发布|推出|上线|亮相|开放|升级|带来|打造|启用|首发`)
)

var categoryWords = map[string]string{
	CategoryCompany: "公司",
	CategoryProduct: "产品",
	CategoryTime:    "时间",
	CategoryNumber:  "数字",
	CategoryQuote:   "引用",
}

func CategoryLabel(category string) string {
	if label, ok := categoryWords[category]; ok {
		return label
	}
	return "事实"
}

func (m *LocalMock) Extract(ctx context.Context, text string) ([]Draft, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	runes := []rune(text)
	runesToByte := make([]int, len(runes)+1)
	for i := range runes {
		runesToByte[i+1] = runesToByte[i] + utf8.RuneLen(runes[i])
	}
	toRune := func(byteOffset int) int {
		i := sort.SearchInts(runesToByte, byteOffset)
		if i > len(runes) {
			return len(runes)
		}
		return i
	}

	var drafts []Draft
	occupied := make([]bool, len(runes))
	quoteMatches := quotedTextRe.FindAllStringSubmatchIndex(text, -1)
	for _, loc := range quoteMatches {
		group := 1
		if loc[2] < 0 {
			group = 2
		}
		value := text[loc[group*2]:loc[group*2+1]]
		if !looksLikeQuote(value) {
			continue
		}
		start, end := toRune(loc[group*2]), toRune(loc[group*2+1])
		markOccupied(occupied, start, end)
		drafts = append(drafts, newDraft(CategoryQuote, value, text, start, end, 0.92))
	}

	for _, loc := range dateTimeRe.FindAllStringIndex(text, -1) {
		start, end := toRune(loc[0]), toRune(loc[1])
		if overlaps(occupied, start, end) {
			continue
		}
		markOccupied(occupied, start, end)
		drafts = append(drafts, newDraft(CategoryTime, text[loc[0]:loc[1]], text, start, end, 0.94))
	}

	for _, loc := range numberRe.FindAllStringIndex(text, -1) {
		start, end := toRune(loc[0]), toRune(loc[1])
		if overlaps(occupied, start, end) {
			continue
		}
		markOccupied(occupied, start, end)
		drafts = append(drafts, newDraft(CategoryNumber, strings.TrimSpace(text[loc[0]:loc[1]]), text, start, end, 0.9))
	}

	for _, candidate := range findCompanies(text, runes, occupied) {
		markOccupied(occupied, candidate.start, candidate.end)
		drafts = append(drafts, newDraft(CategoryCompany, candidate.value, text, candidate.start, candidate.end, candidate.score))
	}
	for _, candidate := range findProducts(text, runes, occupied) {
		markOccupied(occupied, candidate.start, candidate.end)
		drafts = append(drafts, newDraft(CategoryProduct, candidate.value, text, candidate.start, candidate.end, candidate.score))
	}

	sort.SliceStable(drafts, func(i, j int) bool {
		if drafts[i].Span.Start == drafts[j].Span.Start {
			return drafts[i].Category < drafts[j].Category
		}
		return drafts[i].Span.Start < drafts[j].Span.Start
	})
	return drafts, nil
}

func newDraft(category, value, text string, start, end int, score float64) Draft {
	paragraph, line, column := position(text, start, end)
	return Draft{
		Category:   category,
		Value:      strings.TrimSpace(value),
		Span:       Span{Start: start, End: end, Paragraph: paragraph, Line: line, Column: column},
		Context:    surroundingText(text, start, end, 28),
		Confidence: score,
		Model:      "local-mock-v1",
	}
}

func position(text string, start, end int) (paragraph, line, column int) {
	runes := []rune(text)
	if start > len(runes) {
		start = len(runes)
	}
	if end > len(runes) {
		end = len(runes)
	}
	paragraph, line, lineStart := 1, 1, 0
	inNewline := false
	for i := 0; i < start; i++ {
		switch runes[i] {
		case '\n':
			if !inNewline {
				paragraph++
			}
			line++
			lineStart = i + 1
			inNewline = true
		default:
			inNewline = false
		}
	}
	column = start - lineStart + 1
	if end < start {
		end = start
	}
	return paragraph, line, column
}

func surroundingText(text string, start, end, radius int) string {
	runes := []rune(text)
	left, right := start-radius, end+radius
	if left < 0 {
		left = 0
	}
	if right > len(runes) {
		right = len(runes)
	}
	before, after := string(runes[left:start]), string(runes[end:right])
	before = strings.TrimLeft(before, "，。；：！？、 \n")
	after = strings.TrimRight(after, "，。；：！？、 \n")
	return "…" + strings.TrimSpace(before+string(runes[start:end])+after) + "…"
}

func markOccupied(occupied []bool, start, end int) {
	for i := start; i < end && i < len(occupied); i++ {
		occupied[i] = true
	}
}

func overlaps(occupied []bool, start, end int) bool {
	for i := start; i < end && i < len(occupied); i++ {
		if occupied[i] {
			return true
		}
	}
	return false
}

func looksLikeQuote(value string) bool {
	value = strings.TrimSpace(value)
	count := utf8.RuneCountInString(value)
	if count >= 14 {
		return true
	}
	return strings.ContainsAny(value, "，。！？；：")
}

func findCompanies(text string, runes []rune, occupied []bool) []match {
	var result []match
	seen := make(map[string]bool)
	for _, loc := range companyTail.FindAllStringIndex(text, -1) {
		tail := text[loc[0]:loc[1]]
		tailStartRune := utf8.RuneCountInString(text[:loc[0]])
		tailEndRune := tailStartRune + utf8.RuneCountInString(tail)
		start := tailStartRune
		for start > 0 && tailStartRune-start < 24 {
			ch := runes[start-1]
			if !isNameRune(ch) {
				break
			}
			start--
		}
		if isLatinTail(tail) {
			start = max(0, tailStartRune-3)
		}
		valueRunes := runes[start:tailEndRune]
		value := strings.TrimSpace(string(valueRunes))
		value = trimNamePrefix(value)
		if utf8.RuneCountInString(value) < 2 || seen[value] {
			continue
		}
		if isGenericCompany(value, tail) {
			continue
		}
		if overlaps(occupied, start, tailEndRune) {
			continue
		}
		start = tailEndRune - utf8.RuneCountInString(value)
		if start < 0 {
			start = 0
		}
		seen[value] = true
		result = append(result, match{category: CategoryCompany, value: value, start: start, end: tailEndRune, score: 0.86})
	}
	return result
}

func findProducts(text string, runes []rune, occupied []bool) []match {
	var result []match
	seen := make(map[string]bool)
	for _, loc := range announceVerb.FindAllStringIndex(text, -1) {
		startByte := loc[1]
		if startByte >= len(text) {
			continue
		}
		snippetEnd := startByte
		for snippetEnd < len(text) {
			ch, size := utf8.DecodeRuneInString(text[snippetEnd:])
			if strings.ContainsRune("，。；！？\n", ch) || snippetEnd-startByte > 120 {
				break
			}
			snippetEnd += size
		}
		raw := text[startByte:snippetEnd]
		rawTrimmed := strings.TrimSpace(raw)
		rawOffset := strings.Index(raw, rawTrimmed)
		if rawOffset < 0 {
			continue
		}
		valueStartByte := startByte + rawOffset
		rawTrimmed = strings.TrimLeft(rawTrimmed, "了全新一代旗下其名为一款正式重磅")
		trimmedOffset := strings.Index(raw, rawTrimmed)
		if rawTrimmed == "" || trimmedOffset < 0 {
			continue
		}
		valueStartByte = startByte + trimmedOffset
		value := ""
		if strings.HasPrefix(rawTrimmed, "“") || strings.HasPrefix(rawTrimmed, "「") || strings.HasPrefix(rawTrimmed, "『") {
			closing := strings.IndexAny(rawTrimmed[utf8.RuneLen([]rune(rawTrimmed)[0]):], "”」』")
			if closing < 0 {
				continue
			}
			openSize := utf8.RuneLen([]rune(rawTrimmed)[0])
			value = strings.TrimSpace(rawTrimmed[openSize : openSize+closing])
			if value == "" || (!containsProductCue(value) && !hasModelNumber(value) && utf8.RuneCountInString(value) > 12) {
				continue
			}
			valueStartByte += openSize
		} else {
			value = productPrefix(rawTrimmed)
			offset := strings.Index(rawTrimmed, value)
			if offset >= 0 {
				valueStartByte += offset
			}
		}
		if value == "" {
			continue
		}
		valueRuneCount := utf8.RuneCountInString(value)
		start := utf8.RuneCountInString(text[:valueStartByte])
		for start < len(runes) && strings.ContainsRune(" \n：:，,", runes[start]) {
			start++
		}
		end := start + valueRuneCount
		if end > len(runes) || overlaps(occupied, start, end) || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, match{category: CategoryProduct, value: value, start: start, end: end, score: 0.82})
	}
	return result
}

func hasModelNumber(value string) bool {
	hasLetter, hasDigit := false, false
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
			hasLetter = true
		}
		if ch >= '0' && ch <= '9' {
			hasDigit = true
		}
	}
	return hasLetter && hasDigit
}

func productPrefix(snippet string) string {
	runes := []rune(snippet)
	limit := len(runes)
	if limit > 28 {
		limit = 28
	}
	value := strings.TrimSpace(string(runes[:limit]))
	for _, cut := range []string{"，", "。", "；", "：", "!", "?", "的", "将", "于", "并"} {
		if idx := strings.Index(value, cut); idx > 1 {
			value = value[:idx]
			break
		}
	}
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "“”「」『』\"'")
	if value == "" || utf8.RuneCountInString(value) < 2 {
		return ""
	}
	if !containsProductCue(value) {
		return ""
	}
	return value
}

func containsProductCue(value string) bool {
	cues := []string{"眼镜", "手机", "机器人", "平台", "系统", "芯片", "模型", "服务", "设备", "产品", "系列", "版本", "助手", "应用", "终端", "引擎", "解决方案"}
	for _, cue := range cues {
		if strings.Contains(value, cue) {
			return true
		}
	}
	hasLetter, hasDigit := false, false
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
			hasLetter = true
		}
		if ch >= '0' && ch <= '9' {
			hasDigit = true
		}
	}
	return hasLetter && hasDigit
}

func isNameRune(ch rune) bool {
	if ch >= '0' && ch <= '9' {
		return true
	}
	if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
		return true
	}
	if ch == '·' || ch == '-' || ch == '&' {
		return true
	}
	if strings.ContainsRune("的了和与及或并而在由从向为将已曾于对把被让是这那其该今日年月", ch) {
		return false
	}
	return ch >= 0x4E00 && ch <= 0x9FFF
}

func trimNamePrefix(value string) string {
	value = strings.TrimSpace(value)
	for _, prefix := range []string{"北京时间", "今日", "近日", "昨天", "昨日", "总部位于", "来自"} {
		value = strings.TrimPrefix(value, prefix)
	}
	return strings.TrimSpace(value)
}

func isLatinTail(tail string) bool {
	for _, ch := range tail {
		if ch > 127 {
			return false
		}
	}
	return true
}

func isGenericCompany(value, tail string) bool {
	switch value {
	case "公司", "集团", "科技", "智能", "控股", "有限公司", "股份有限公司", "有限责任公司":
		return true
	}
	if utf8.RuneCountInString(value) <= utf8.RuneCountInString(tail) {
		if strings.ContainsAny(tail, "科技智能控股") {
			return true
		}
	}
	if strings.ContainsAny(tail, "科技智能控股") {
		hasLatin, hasDigit, hasHan := false, false, false
		for _, ch := range value {
			switch {
			case (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z'):
				hasLatin = true
			case ch >= '0' && ch <= '9':
				hasDigit = true
			case ch >= 0x4E00 && ch <= 0x9FFF:
				hasHan = true
			}
		}
		if hasLatin && hasDigit && hasHan {
			return true
		}
	}
	return false
}

func nowUTC() time.Time {
	return time.Now().UTC().Truncate(time.Second)
}
