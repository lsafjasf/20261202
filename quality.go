package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type broadPattern struct {
	term       string
	suggestion string
}

var broadPatterns = []broadPattern{
	{"熟悉", "补充可验证的年限、项目规模或技术深度，例如“3 年以上 Go 服务开发经验”。"},
	{"了解", "说明需要理解的具体边界或能完成的任务，避免只写“了解”。"},
	{"掌握", "补充可观察的使用场景，例如“能独立设计并调优 MySQL 索引”。"},
	{"精通", "用代表性项目或可验证的技术深度替代“精通”。"},
	{"具备", "直接写出需要具备的行为或成果，并给出验收标准。"},
	{"良好", "把“良好”改成可观察的行为，例如“能在跨团队评审中清晰表达方案取舍”。"},
	{"优秀", "说明优秀的具体表现或结果指标，避免主观形容词。"},
	{"较强", "用具体能力或产出替代“较强”。"},
	{"若干", "写明人数、范围或时间要求。"},
	{"相关", "列出具体技术、业务或岗位范围，避免“相关”。"},
	{"各类", "列出真正需要的类别，避免“各类”。"},
	{"全面", "说明需要覆盖的具体模块和边界。"},
	{"所有", "明确范围或场景，避免绝对化表述。"},
	{"优先", "说明优先条件如何影响筛选，或改为明确的加分项。"},
	{"一定", "给出具体年限、规模或成果标准。"},
	{"适当", "给出可判断的边界和决策标准。"},
	{"必要时", "说明触发条件和预期行动。"},
	{"等", "补齐省略项；如果不重要，直接删除“等”。"},
	{"familiar with", "Specify years, project scope, or a concrete level of proficiency."},
	{"knowledge of", "Describe the tasks or decisions this knowledge must support."},
	{"understanding of", "Name the concrete systems and outcomes involved."},
	{"experience with", "Add duration, scale, or evidence of ownership."},
	{"excellent", "Replace with observable behavior or a measurable outcome."},
	{"strong", "Describe the evidence that demonstrates this strength."},
	{"proactive", "Describe the expected behavior in a specific situation."},
	{"self-starter", "Describe the expected ownership and decision-making scope."},
	{"various", "List the specific technologies or domains required."},
	{"related", "Name the exact adjacent skills or domains."},
	{"as needed", "Define when the need arises and who decides."},
}

func analyzeQuality(sections []*Section) []QualityFlag {
	flags := make([]QualityFlag, 0)
	for _, section := range sections {
		if section.Type != "responsibility" && section.Type != "skill" {
			continue
		}
		matched := broadMatches(section.Text)
		if len(matched) == 0 {
			continue
		}
		suggestions := make([]string, 0, len(matched))
		for _, term := range matched {
			suggestions = append(suggestions, suggestionFor(term))
		}
		flags = append(flags, QualityFlag{
			ID:          flagID(flagBroad, section.ID, strings.Join(matched, "|")),
			Kind:        flagBroad,
			Severity:    "warning",
			SectionIDs:  []string{section.ID},
			Message:     fmt.Sprintf("“%s”可能过于宽泛，难以判断候选人是否达标。", strings.Join(matched, "”“")),
			Suggestion:  firstUnique(suggestions),
			MatchedText: matched,
		})
	}
	for i := 0; i < len(sections); i++ {
		if !requirementSection(sections[i]) {
			continue
		}
		for j := i + 1; j < len(sections); j++ {
			if !requirementSection(sections[j]) || sections[i].Type != sections[j].Type {
				continue
			}
			score := textSimilarity(sections[i].Text, sections[j].Text)
			if score < 0.28 {
				continue
			}
			flags = append(flags, QualityFlag{
				ID:         flagID(flagDuplicate, sections[i].ID, sections[j].ID),
				Kind:       flagDuplicate,
				Severity:   "warning",
				SectionIDs: []string{sections[i].ID, sections[j].ID},
				Message: fmt.Sprintf("%s与%s可能重复（相似度 %d%%）。",
					sectionLabel(sections, i), sectionLabel(sections, j), int(math.Round(score*100))),
				Suggestion: "合并这两条要求；如果保留两条，请分别说明不同场景、职责边界或验收结果。",
			})
		}
	}
	sort.SliceStable(flags, func(i, j int) bool {
		if flags[i].Kind == flags[j].Kind {
			return flags[i].ID < flags[j].ID
		}
		return flags[i].Kind < flags[j].Kind
	})
	return flags
}

func requirementSection(section *Section) bool {
	return section.Type == "responsibility" || section.Type == "skill"
}

func broadMatches(text string) []string {
	lower := strings.ToLower(text)
	matches := make([]string, 0, 3)
	for _, pattern := range broadPatterns {
		if strings.Contains(lower, strings.ToLower(pattern.term)) {
			matches = append(matches, pattern.term)
		}
	}
	return matches
}

func suggestionFor(term string) string {
	for _, pattern := range broadPatterns {
		if pattern.term == term {
			return pattern.suggestion
		}
	}
	return "补充可验证的范围、年限或结果标准。"
}

func firstUnique(values []string) string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return strings.Join(result, " ")
}

func sectionLabel(sections []*Section, index int) string {
	section := sections[index]
	position := 0
	for i := 0; i <= index; i++ {
		if sections[i].Type == section.Type {
			position++
		}
	}
	switch section.Type {
	case "responsibility":
		return fmt.Sprintf("职责 %d ", position)
	case "skill":
		return fmt.Sprintf("要求 %d ", position)
	}
	return "条款 "
}

func flagID(kind string, parts ...string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(kind + "|" + strings.Join(parts, "|")))
	return fmt.Sprintf("flag-%s-%x", kind, h.Sum32())
}

var similarityPunctuation = regexp.MustCompile(`[\s\p{P}\p{S}]+`)
var similarityStopWords = regexp.MustCompile(`负责|参与|熟悉|掌握|了解|精通|具备|良好的|优秀|较强|相关|团队|能力|经验|(?i:\b(?:working knowledge of|knowledge of|understanding of|experience with|demonstrated|contribute to|hands-on|strong|own|design|develop|development|maintain|maintenance|build|improve|improving|optimization|systems?|services?|platforms?|performance|stability|related technologies|and related|with|and|the|for|to|of|a|an)\b)`)

func textSimilarity(left, right string) float64 {
	a := normalizeForSimilarity(left)
	b := normalizeForSimilarity(right)
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}
	ar, br := []rune(a), []rune(b)
	if len(ar) >= 4 && len(br) >= 4 && (strings.Contains(a, b) || strings.Contains(b, a)) {
		return 0.92
	}
	leftGrams := bigrams(ar)
	rightGrams := bigrams(br)
	intersection := 0
	union := make(map[string]bool, len(leftGrams)+len(rightGrams))
	for gram := range leftGrams {
		union[gram] = true
		if rightGrams[gram] {
			intersection++
		}
	}
	for gram := range rightGrams {
		union[gram] = true
	}
	if len(union) == 0 {
		return 0
	}
	jaccard := float64(intersection) / float64(len(union))
	dice := 2 * float64(intersection) / float64(len(leftGrams)+len(rightGrams))
	if dice > jaccard {
		return dice
	}
	return jaccard
}

func normalizeForSimilarity(value string) string {
	value = strings.ToLower(value)
	value = similarityStopWords.ReplaceAllString(value, "")
	value = similarityPunctuation.ReplaceAllString(value, "")
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)
}

func bigrams(value []rune) map[string]bool {
	result := make(map[string]bool, len(value))
	if len(value) == 1 {
		result[string(value)] = true
		return result
	}
	for i := 0; i+1 < len(value); i++ {
		result[string(value[i:i+2])] = true
	}
	return result
}
