// Package ai 提供本地 Mock 模型响应：不访问网络，所有结果由规则与文本确定性生成。
package ai

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"contentapproval/internal/model"
)

// ModelName 标识响应来源，便于页面展示“本地 Mock”。
const ModelName = "local-mock-approval-v1"

var (
	placeholderRE = regexp.MustCompile(`(待补充|待核实|待定|TODO|TBD|XXX|xx+|【[^】]*】)`)
	vagueWords    = []string{"许多", "很多", "大量", "不少", "一些", "诸多", "若干", "众多"}
	sentenceSplit = regexp.MustCompile(`[。！？；]`)
	numberRE      = regexp.MustCompile(`[0-9０-９%％]`)
)

// Analyze 基于提交版本 cur 与上一版本 prev 生成 AI 辅助审阅结果。
func Analyze(cur model.Version, prev *model.Version) model.Analysis {
	a := model.Analysis{
		VersionNo:   cur.No,
		Model:       ModelName,
		ChangeList:  BuildChangeList(cur, prev),
		Issues:      BuildIssues(cur),
		GeneratedAt: time.Now(),
	}
	a.Summary = BuildSummary(cur, prev, a.ChangeList, a.Issues)
	return a
}

// BuildSummary 生成可读的“AI 摘要”。
func BuildSummary(cur model.Version, prev *model.Version, changes []model.ChangeItem, issues []model.Issue) string {
	var b strings.Builder
	totalRunes := 0
	for _, p := range cur.Paragraphs {
		totalRunes += utf8.RuneCountInString(p.Text)
	}
	b.WriteString("（本地 Mock 模型生成）《")
	b.WriteString(strings.TrimSpace(cur.Title))
	b.WriteString("》全文共 ")
	b.WriteString(itoa(len(cur.Paragraphs)))
	b.WriteString(" 段、约 ")
	b.WriteString(itoa(totalRunes))
	b.WriteString(" 字。")

	if first := firstSentence(cur.Paragraphs); first != "" {
		b.WriteString("核心议题为：“")
		b.WriteString(truncateRunes(first, 70))
		b.WriteString("”。")
	}

	editCount := 0
	for _, c := range changes {
		if c.Kind == "paragraph_edit" || c.Kind == "title" {
			editCount++
		}
	}
	switch {
	case editCount > 0:
		b.WriteString("与上一版本相比，标题或正文有 ")
		b.WriteString(itoa(editCount))
		b.WriteString(" 处实质性修改，详见修改清单。")
	case prev != nil:
		b.WriteString("本版本与上一版本正文一致，为重新提交版本。")
	default:
		b.WriteString("本版本为首次提交，已建立逐段修改基线。")
	}

	high := 0
	for _, is := range issues {
		if is.Severity == "high" {
			high++
		}
	}
	if len(issues) > 0 {
		b.WriteString("模型检出 ")
		b.WriteString(itoa(len(issues)))
		b.WriteString(" 个问题位置（其中高优先级 ")
		b.WriteString(itoa(high))
		b.WriteString(" 个），建议审阅人优先核对。")
	} else {
		b.WriteString("未检出明显占位内容或笼统表述，可进入人工审批。")
	}
	return b.String()
}

// BuildChangeList 逐字段、逐段落对比两个版本，输出修改清单。
func BuildChangeList(cur model.Version, prev *model.Version) []model.ChangeItem {
	items := []model.ChangeItem{}
	if prev == nil {
		for i, p := range cur.Paragraphs {
			items = append(items, model.ChangeItem{
				Kind: "paragraph_add", Location: paraLocation(i, cur.Paragraphs),
				Detail:      "首次提交，新增段落（" + itoa(utf8.RuneCountInString(p.Text)) + " 字）",
				ParagraphID: p.ID, NewText: p.Text,
			})
		}
		return items
	}

	if strings.TrimSpace(prev.Title) != strings.TrimSpace(cur.Title) {
		items = append(items, model.ChangeItem{
			Kind: "title", Location: "标题",
			Detail:  "标题修改：" + truncateRunes(prev.Title, 30) + " → " + truncateRunes(cur.Title, 30),
			OldText: prev.Title, NewText: cur.Title,
		})
	}

	oldMap := map[string]model.Paragraph{}
	for _, p := range prev.Paragraphs {
		oldMap[p.ID] = p
	}
	newMap := map[string]model.Paragraph{}
	for _, p := range cur.Paragraphs {
		newMap[p.ID] = p
	}

	order := []string{}
	seen := map[string]bool{}
	for _, p := range prev.Paragraphs {
		if !seen[p.ID] {
			seen[p.ID] = true
			order = append(order, p.ID)
		}
	}
	for _, p := range cur.Paragraphs {
		if !seen[p.ID] {
			seen[p.ID] = true
			order = append(order, p.ID)
		}
	}

	for _, pid := range order {
		oldP, oldOK := oldMap[pid]
		newP, newOK := newMap[pid]
		idx := paragraphIndex(cur.Paragraphs, pid)
		loc := paraLocation(idx, cur.Paragraphs)
		if !newOK && oldOK {
			items = append(items, model.ChangeItem{
				Kind: "paragraph_remove", Location: locationFromPrev(prev.Paragraphs, pid),
				Detail:      "段落已删除（原 " + itoa(utf8.RuneCountInString(oldP.Text)) + " 字）",
				ParagraphID: pid, OldText: oldP.Text,
			})
			continue
		}
		if newOK && !oldOK {
			items = append(items, model.ChangeItem{
				Kind: "paragraph_add", Location: loc,
				Detail:      "新增段落（" + itoa(utf8.RuneCountInString(newP.Text)) + " 字）",
				ParagraphID: pid, NewText: newP.Text,
			})
			continue
		}
		if oldP.Text != newP.Text {
			changed := countChangedRunes(oldP.Text, newP.Text)
			items = append(items, model.ChangeItem{
				Kind: "paragraph_edit", Location: loc,
				Detail: "正文修改：" + itoa(utf8.RuneCountInString(oldP.Text)) + " 字 → " +
					itoa(utf8.RuneCountInString(newP.Text)) + " 字，约 " + itoa(changed) + " 字差异",
				ParagraphID: pid, OldText: oldP.Text, NewText: newP.Text,
			})
		}
	}
	if len(items) == 0 {
		items = append(items, model.ChangeItem{
			Kind: "unchanged", Location: "全文",
			Detail: "本版本相对上一版本无字段或段落改动",
		})
	}
	return items
}

// BuildIssues 用本地规则扫描问题位置，输出可锚定到段落的问题清单。
func BuildIssues(cur model.Version) []model.Issue {
	issues := []model.Issue{}
	for i, p := range cur.Paragraphs {
		loc := paraLocation(i, cur.Paragraphs)
		text := p.Text

		if m := placeholderRE.FindString(text); m != "" {
			quote := sentenceContaining(text, m)
			issues = append(issues, model.Issue{
				ParagraphID: p.ID, Location: loc, Quote: quote, Severity: "high",
				Title:      "存在未完成的占位内容（" + m + "）",
				Suggestion: "替换为真实数据、来源或案例后再提交审批；若需补充材料，请选择“要求补充”并说明。",
			})
		}

		if !numberRE.MatchString(text) {
			for _, w := range vagueWords {
				if strings.Contains(text, w) {
					quote := sentenceContaining(text, w)
					issues = append(issues, model.Issue{
						ParagraphID: p.ID, Location: loc, Quote: quote, Severity: "medium",
						Title:      "表述偏笼统，缺少量化依据（" + w + "）",
						Suggestion: "补充覆盖率、样本量、金额或时间等可核查数据，并注明来源。",
					})
					break
				}
			}
		}

		if n := utf8.RuneCountInString(text); n > 220 {
			issues = append(issues, model.Issue{
				ParagraphID: p.ID, Location: loc,
				Quote: truncateRunes(text, 48), Severity: "low",
				Title:      "段落较长（" + itoa(n) + " 字）",
				Suggestion: "建议按“现状—问题—对策”拆分为多个段落，便于逐段审阅与定位。",
			})
		}
	}
	if len(issues) > 8 {
		issues = issues[:8]
	}
	return issues
}

func firstSentence(ps []model.Paragraph) string {
	for _, p := range ps {
		if s := firstNonEmptySentence(p.Text); s != "" {
			return s
		}
	}
	return ""
}

func firstNonEmptySentence(text string) string {
	for _, s := range sentenceSplit.Split(text, -1) {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return strings.TrimSpace(text)
}

func sentenceContaining(text, needle string) string {
	idx := strings.Index(text, needle)
	if idx < 0 {
		return truncateRunes(text, 60)
	}
	start := 0
	if before := text[:idx]; len(before) > 0 {
		if loc := strings.LastIndexAny(before, "。！？；"); loc >= 0 {
			if _, size := utf8.DecodeRuneInString(before[loc:]); size > 0 {
				start = loc + size
			}
		}
	}
	end := len(text)
	if after := text[idx:]; len(after) > 0 {
		if rel := strings.IndexAny(after, "。！？；"); rel >= 0 {
			if _, size := utf8.DecodeRuneInString(after[rel:]); size > 0 {
				end = idx + rel + size
			}
		}
	}
	return strings.TrimSpace(text[start:end])
}

func paraLocation(index int, ps []model.Paragraph) string {
	if index < 0 || index >= len(ps) {
		return "全文"
	}
	return "第 " + itoa(index+1) + " 段"
}

func locationFromPrev(ps []model.Paragraph, pid string) string {
	if idx := paragraphIndex(ps, pid); idx >= 0 {
		return paraLocation(idx, ps) + "（已删除）"
	}
	return "已删除段落"
}

func paragraphIndex(ps []model.Paragraph, pid string) int {
	for i, p := range ps {
		if p.ID == pid {
			return i
		}
	}
	return -1
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// countChangedRunes 用最长公共子序列长度估算字符差异规模。
func countChangedRunes(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 || len(rb) == 0 {
		return len(ra) + len(rb)
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			if ra[i-1] == rb[j-1] {
				cur[j] = prev[j-1] + 1
			} else if prev[j] > cur[j-1] {
				cur[j] = prev[j]
			} else {
				cur[j] = cur[j-1]
			}
		}
		prev, cur = cur, prev
		for j := range cur {
			cur[j] = 0
		}
	}
	lcs := prev[len(rb)]
	return (len(ra) - lcs) + (len(rb) - lcs)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
