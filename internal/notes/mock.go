package notes

import (
	"regexp"
	"strings"
)

const (
	MockModelName    = "local-classroom-mock"
	MockModelVersion = "1.0"
)

type Draft struct {
	Concepts []DraftConcept
}

type DraftConcept struct {
	Title           string
	Chapter         string
	Summary         string
	Examples        []string
	ReviewQuestions []string
	Checklist       []string
	Excerpt         string
}

type MockModel struct{}

var (
	chapterPattern   = regexp.MustCompile(`^\s*第\s*[0-9一二三四五六七八九十百]+\s*[章节]\s*[：:、·\-]?\s*(.*)$`)
	chapterLabel     = regexp.MustCompile(`^\s*(?:章节|章)\s*[：:]\s*(.+)$`)
	conceptMarker    = regexp.MustCompile(`^\s*(?:[-*•]\s*)?(?:概念|知识点|核心概念|课堂概念)\s*[：:]\s*(.+)$`)
	exampleMarker    = regexp.MustCompile(`^\s*(?:[-*•]\s*)?(?:示例|例子|案例|例题)\s*[：:]\s*(.*)$`)
	questionMarker   = regexp.MustCompile(`^\s*(?:[-*•]\s*)?(?:待复习问题|待复习|复习问题|问题|思考题|思考)\s*[：:]\s*(.*)$`)
	checklistMarker  = regexp.MustCompile(`^\s*(?:[-*•]\s*)?(?:复习清单|清单)\s*[：:]\s*(.*)$`)
	summaryMarker    = regexp.MustCompile(`^\s*(?:[-*•]\s*)?(?:摘要|定义|说明|课堂笔记)\s*[：:]\s*(.*)$`)
	bracketedConcept = regexp.MustCompile(`^\s*【([^】]{1,48})】\s*(.*)$`)
	numberedHeading  = regexp.MustCompile(`^\s*(?:[一二三四五六七八九十]+、|\d+[.、)])\s*(.+)$`)
	bulletPrefix     = regexp.MustCompile(`^\s*(?:[-*•]|\d+[.、)])\s+`)
)

func (MockModel) Analyze(text string) Draft {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	state := parserState{mode: modeSummary}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, ">"))
		line = strings.ReplaceAll(line, "**", "")
		line = strings.ReplaceAll(line, "__", "")
		state.parseLine(line)
	}

	state.finish()
	return state.draft
}

const (
	modeSummary   = "summary"
	modeExamples  = "examples"
	modeQuestions = "questions"
	modeChecklist = "checklist"
)

type parserState struct {
	draft   Draft
	current *DraftConcept
	chapter string
	mode    string
	preface []string
	seen    map[string]int
}

func (p *parserState) parseLine(line string) {
	if p.seen == nil {
		p.seen = make(map[string]int)
	}

	if title, ok := chapterTitle(line); ok {
		p.chapter = title
		return
	}

	if strings.HasPrefix(line, "#") {
		level, title := markdownHeading(line)
		if title != "" {
			if mode, ok := sectionMode(title); ok {
				p.mode = mode
				return
			}
			if chapter, ok := chapterTitle(title); ok {
				p.chapter = chapter
				return
			}
			if level <= 2 || looksLikeHeading(title) {
				p.startConcept(title)
				return
			}
		}
	}

	if match := conceptMarker.FindStringSubmatch(line); match != nil {
		p.startConcept(match[1])
		return
	}
	if match := bracketedConcept.FindStringSubmatch(line); match != nil {
		p.startConcept(match[1])
		if rest := strings.TrimSpace(match[2]); rest != "" {
			p.addSummary(rest)
		}
		return
	}

	if match := exampleMarker.FindStringSubmatch(line); match != nil {
		p.mode = modeExamples
		p.addExamples(match[1])
		return
	}
	if match := questionMarker.FindStringSubmatch(line); match != nil {
		p.mode = modeQuestions
		p.addQuestions(match[1])
		return
	}
	if match := checklistMarker.FindStringSubmatch(line); match != nil {
		p.mode = modeChecklist
		p.addChecklist(match[1])
		return
	}
	if match := summaryMarker.FindStringSubmatch(line); match != nil {
		p.mode = modeSummary
		p.addSummary(match[1])
		return
	}

	if p.current == nil && p.looksLikeStandaloneHeading(line) {
		p.startConcept(line)
		return
	}
	if p.current != nil && p.mode == modeSummary && p.looksLikeNestedHeading(line) {
		p.startConcept(line)
		return
	}

	content := cleanBullet(line)
	if content == "" {
		return
	}
	switch p.mode {
	case modeExamples:
		p.addExamples(content)
	case modeQuestions:
		p.addQuestions(content)
	case modeChecklist:
		p.addChecklist(content)
	default:
		if p.current == nil {
			p.preface = append(p.preface, content)
			return
		}
		if isQuestion(content) {
			p.addQuestions(content)
			return
		}
		p.addSummary(content)
	}
}

func (p *parserState) startConcept(title string) {
	title = cleanTitle(title)
	if title == "" {
		return
	}
	key := normalizeKey(title)
	if key == "" {
		return
	}
	if index, exists := p.seen[key]; exists {
		p.current = &p.draft.Concepts[index]
		p.mode = modeSummary
		return
	}
	p.draft.Concepts = append(p.draft.Concepts, DraftConcept{
		Title:   title,
		Chapter: p.chapter,
	})
	p.seen[key] = len(p.draft.Concepts) - 1
	p.current = &p.draft.Concepts[len(p.draft.Concepts)-1]
	p.mode = modeSummary
}

func (p *parserState) addSummary(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if p.current == nil {
		p.preface = append(p.preface, text)
		return
	}
	if p.current.Summary == "" {
		p.current.Summary = text
	} else {
		p.current.Summary += "\n" + text
	}
}

func (p *parserState) addExamples(text string) {
	if p.current == nil || strings.TrimSpace(text) == "" {
		return
	}
	p.current.Examples = append(p.current.Examples, splitInline(text)...)
}

func (p *parserState) addQuestions(text string) {
	if p.current == nil || strings.TrimSpace(text) == "" {
		return
	}
	p.current.ReviewQuestions = append(p.current.ReviewQuestions, splitInline(text)...)
}

func (p *parserState) addChecklist(text string) {
	if p.current == nil || strings.TrimSpace(text) == "" {
		return
	}
	p.current.Checklist = append(p.current.Checklist, splitInline(text)...)
}

func (p *parserState) looksLikeStandaloneHeading(line string) bool {
	if strings.Contains(line, "。") || strings.Contains(line, "，") || strings.HasSuffix(line, "?") || strings.HasSuffix(line, "？") {
		return false
	}
	match := numberedHeading.FindStringSubmatch(line)
	if match == nil {
		return false
	}
	return looksLikeHeading(match[1]) && len([]rune(match[1])) <= 32
}

func (p *parserState) looksLikeNestedHeading(line string) bool {
	match := numberedHeading.FindStringSubmatch(line)
	if match == nil || len([]rune(match[1])) > 32 {
		return false
	}
	return !strings.ContainsAny(match[1], "。；，,.;：:")
}

func (p *parserState) finish() {
	if p.seen == nil {
		p.seen = make(map[string]int)
	}
	if len(p.draft.Concepts) == 0 {
		title := fallbackTitle(p.preface)
		p.startConcept(title)
		if p.current != nil {
			p.current.Summary = strings.Join(p.preface, "\n")
		}
	}

	for index := range p.draft.Concepts {
		concept := &p.draft.Concepts[index]
		if concept.Chapter == "" {
			concept.Chapter = "未分章"
		}
		concept.Summary = strings.TrimSpace(concept.Summary)
		if concept.Summary == "" {
			concept.Summary = "课堂记录介绍了「" + concept.Title + "」这一核心概念。"
		}
		concept.Examples = uniqueStrings(concept.Examples)
		concept.ReviewQuestions = uniqueStrings(concept.ReviewQuestions)
		concept.Checklist = uniqueStrings(concept.Checklist)
		if len(concept.Examples) == 0 {
			concept.Examples = []string{"结合课堂场景，用「" + concept.Title + "」解释一个具体现象。"}
		}
		if len(concept.ReviewQuestions) == 0 {
			concept.ReviewQuestions = []string{
				"「" + concept.Title + "」的核心含义是什么？",
				"请用自己的话解释「" + concept.Title + "」，并举一个例子。",
			}
		}
		if len(concept.Checklist) == 0 {
			concept.Checklist = append([]string{}, concept.ReviewQuestions...)
		}
		concept.Checklist = append(concept.Checklist, "复述「"+concept.Title+"」的要点并检查易错点")
		concept.Checklist = uniqueStrings(concept.Checklist)
		concept.Excerpt = excerpt(concept.Title+"："+concept.Summary, 260)
	}
}

func chapterTitle(line string) (string, bool) {
	if match := chapterLabel.FindStringSubmatch(line); match != nil {
		return strings.TrimSpace(match[1]), true
	}
	match := chapterPattern.FindStringSubmatch(line)
	if match == nil {
		return "", false
	}
	title := strings.TrimSpace(match[0])
	title = strings.TrimSpace(strings.TrimRight(title, "：:、-"))
	return title, title != ""
}

func markdownHeading(line string) (int, string) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	return level, strings.TrimSpace(strings.TrimLeft(line, "#"))
}

func sectionMode(title string) (string, bool) {
	title = strings.TrimSpace(title)
	switch title {
	case "示例", "例子", "案例", "例题":
		return modeExamples, true
	case "待复习问题", "复习问题", "问题", "思考题":
		return modeQuestions, true
	case "复习清单", "清单":
		return modeChecklist, true
	case "摘要", "定义", "说明", "课堂笔记":
		return modeSummary, true
	}
	return "", false
}

func looksLikeHeading(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len([]rune(value)) > 48 {
		return false
	}
	return !strings.ContainsAny(value, "。；;")
}

func cleanTitle(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "#*-—【】[]：: ")
	value = strings.TrimSpace(strings.TrimRight(value, "。；;，,"))
	if len([]rune(value)) > 64 {
		value = string([]rune(value)[:64])
	}
	return value
}

func cleanBullet(value string) string {
	return strings.TrimSpace(bulletPrefix.ReplaceAllString(value, ""))
}

func splitInline(value string) []string {
	value = cleanBullet(value)
	if value == "" {
		return nil
	}
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == '；' || r == ';'
	})
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func isQuestion(value string) bool {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "？") || strings.HasSuffix(value, "?") {
		return true
	}
	return strings.HasPrefix(value, "为什么") || strings.HasPrefix(value, "如何") ||
		strings.HasPrefix(value, "怎样") || strings.HasPrefix(value, "请解释")
}

func fallbackTitle(lines []string) string {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		for _, separator := range []string{"。", "；", "？", "?", "\n"} {
			if index := strings.Index(line, separator); index > 0 {
				line = line[:index]
				break
			}
		}
		line = cleanTitle(line)
		if line != "" {
			runes := []rune(line)
			if len(runes) > 28 {
				line = string(runes[:28])
			}
			return line
		}
	}
	return "课堂记录"
}
