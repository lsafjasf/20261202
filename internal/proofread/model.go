package proofread

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	ModelName    = "local-mock-v1"
	ModelVersion = "2026.12"
)

type Model interface {
	Info() ModelInfo
	Analyze(text string) []Finding
}

type LocalMockModel struct{}

func NewLocalMockModel() *LocalMockModel {
	return &LocalMockModel{}
}

func (m *LocalMockModel) Info() ModelInfo {
	return ModelInfo{
		Name:        ModelName,
		Version:     ModelVersion,
		Description: "本地规则模拟模型，不发起网络请求；结果由确定性规则与置信度合成。",
		Local:       true,
	}
}

func (m *LocalMockModel) Analyze(text string) []Finding {
	rs := []rune(text)
	sentences := SplitSentences(rs)
	ctx := &analysis{
		text:      string(rs),
		rs:        rs,
		sentences: sentences,
		seen:      map[string]bool{},
	}
	ctx.checkSpelling()
	ctx.checkPunctuation()
	ctx.checkRepeatedWords()
	ctx.checkConsistency()

	sort.SliceStable(ctx.findings, func(i, j int) bool {
		if ctx.findings[i].Priority != ctx.findings[j].Priority {
			return ctx.findings[i].Priority > ctx.findings[j].Priority
		}
		if ctx.findings[i].Start != ctx.findings[j].Start {
			return ctx.findings[i].Start < ctx.findings[j].Start
		}
		return ctx.findings[i].RuleID < ctx.findings[j].RuleID
	})
	return ctx.findings
}

type Sentence struct {
	Index int
	Start int
	End   int
	Text  string
}

func SplitSentences(rs []rune) []Sentence {
	var out []Sentence
	start := 0
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		end := false
		if r == '\n' {
			end = true
		} else if strings.ContainsRune("。！？!?", r) {
			end = true
			for i+1 < len(rs) && strings.ContainsRune("”’」』）)", rs[i+1]) {
				i++
			}
		}
		if !end {
			continue
		}
		raw := strings.TrimSpace(string(rs[start : i+1]))
		if raw != "" && hasContent(rs[start:i+1]) {
			leading := 0
			for start+leading < i+1 && unicode.IsSpace(rs[start+leading]) {
				leading++
			}
			out = append(out, Sentence{
				Index: len(out),
				Start: start + leading,
				End:   i + 1,
				Text:  strings.TrimSpace(string(rs[start : i+1])),
			})
		}
		start = i + 1
	}
	if start < len(rs) {
		raw := strings.TrimSpace(string(rs[start:]))
		if raw != "" && hasContent(rs[start:]) {
			leading := 0
			for start+leading < len(rs) && unicode.IsSpace(rs[start+leading]) {
				leading++
			}
			out = append(out, Sentence{
				Index: len(out),
				Start: start + leading,
				End:   len(rs),
				Text:  raw,
			})
		}
	}
	return out
}

func hasContent(rs []rune) bool {
	for _, r := range rs {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

type analysis struct {
	text      string
	rs        []rune
	sentences []Sentence
	findings  []Finding
	seen      map[string]bool
}

func (a *analysis) add(ruleID string, start, end int, message, suggestion string, confidence float64) {
	meta, ok := RuleByID(ruleID)
	if !ok {
		return
	}
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if start > len(a.rs) {
		start = len(a.rs)
	}
	if end > len(a.rs) {
		end = len(a.rs)
	}
	key := fmt.Sprintf("%s|%d|%d", ruleID, start, end)
	if a.seen[key] {
		return
	}
	a.seen[key] = true

	original := string(a.rs[start:end])
	a.findings = append(a.findings, Finding{
		ID:          fmt.Sprintf("fnd_%s_%d", strings.ReplaceAll(ruleID, ".", "_"), len(a.findings)+1),
		RuleID:      meta.ID,
		RuleName:    meta.Name,
		RuleVersion: meta.Version,
		Category:    meta.Category,
		Priority:    meta.Priority,
		Severity:    meta.Severity,
		Message:     message,
		Start:       start,
		End:         end,
		Original:    original,
		Suggestion:  suggestion,
		Confidence:  confidence,
		Model:       ModelName,
		DetectedAt:  Now(),
	})
}

func (a *analysis) sentenceContaining(pos int) *Sentence {
	for i := range a.sentences {
		s := &a.sentences[i]
		if pos >= s.Start && pos < s.End {
			return s
		}
	}
	for i := range a.sentences {
		s := &a.sentences[i]
		if pos == s.End {
			return s
		}
	}
	return nil
}

func (a *analysis) lineColumn(pos int) (int, int) {
	line, col := 1, 1
	for i := 0; i < pos && i < len(a.rs); i++ {
		if a.rs[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

func runeLen(s string) int {
	return utf8.RuneCountInString(s)
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func isHan(r rune) bool {
	return unicode.Is(unicode.Han, r)
}

func isAlnum(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
