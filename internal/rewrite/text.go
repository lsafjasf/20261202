package rewrite

import (
	"regexp"
	"strings"
	"unicode"
)

// normalize 去除所有空白与常见标点并转小写，用于事实锚点的宽松匹配。
func normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// containsAnchor 判断文本归一化后是否包含锚点（锚点内部空白/标点差异不影响匹配）。
func containsAnchor(text, anchor string) bool {
	a := normalize(anchor)
	if a == "" {
		return false
	}
	return strings.Contains(normalize(text), a)
}

var sentenceSplitRe = regexp.MustCompile(`[\n\r。！？!?；;]+`)

// splitSentences 按中文/英文句读切分原始反馈，丢弃空白片段。
func splitSentences(raw string) []string {
	parts := sentenceSplitRe.Split(raw, -1)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

var (
	dateRe = regexp.MustCompile(`(?:\d{4}\s*年\s*)?\d{1,2}\s*月\s*\d{1,2}\s*日`)
	// 数字 + 常见单位（含百分比、时长、数量、金额）。
	numberUnitRe = regexp.MustCompile(`\d+(?:\.\d+)?\s*(?:%|％|天|个|次|人|万元|元|小时|分钟|周|个月|年|分|页|场|份|条|台|GB|MB|TB|km|米|公分)`)
)

// compactAnchor 把匹配到的日期/数量片段压缩为无空格的规范锚点。
func compactAnchor(match string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, match)
}

// lexicon 是反馈领域常见的事实关键词，命中即作为事实锚点，
// 保证 Mock 改写时这些专有表述被原样保留。
var lexicon = []string{
	"支付回调失败", "回调失败", "支付模块", "订单系统", "客户投诉", "回滚文档", "异常分支",
	"代码评审", "话术培训", "工单", "响应时间", "回复口径", "常见问题", "话术", "文档",
	"线上故障", "线上回滚", "回滚", "监控告警", "复盘", "风险同步", "需求文档", "测试用例",
	"提测", "上线", "交付", "延期", "延迟", "加班", "投诉", "绩效", "薪资", "调薪",
	"晋升", "培训", "一对一", "周报", "评审", "客户", "团队", "项目", "模块", "系统",
	"导师", "会话", "标准", "排期", "资源", "检查清单", "边界条件", "风险",
}

// extractAnchors 从一个原句中抽取日期、数量与领域关键词锚点（去重、保序）。
func extractAnchors(sentence string) []string {
	seen := make(map[string]bool)
	anchors := make([]string, 0)
	add := func(a string) {
		a = strings.TrimSpace(a)
		if a == "" {
			return
		}
		key := normalize(a)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		anchors = append(anchors, a)
	}
	for _, match := range dateRe.FindAllString(sentence, -1) {
		add(compactAnchor(match))
	}
	for _, match := range numberUnitRe.FindAllString(sentence, -1) {
		add(compactAnchor(match))
	}
	normSentence := normalize(sentence)
	for _, term := range lexicon {
		if strings.Contains(normSentence, normalize(term)) {
			add(term)
		}
	}
	// 去掉被更长锚点包含的短锚点（如“模块”被“支付模块”包含），
	// 减少跨句覆盖噪声；短锚点的字面信息仍包含在长锚点中。
	kept := make([]string, 0, len(anchors))
	for i, anchor := range anchors {
		na := normalize(anchor)
		contained := false
		for j, other := range anchors {
			if i == j {
				continue
			}
			no := normalize(other)
			if len(no) > len(na) && strings.Contains(no, na) {
				contained = true
				break
			}
		}
		if !contained {
			kept = append(kept, anchor)
		}
	}
	return kept
}

// levenshtein 计算 rune 级编辑距离。
func levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = minInt(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func minInt(values ...int) int {
	m := values[0]
	for _, v := range values[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

// similarity 返回 0..1 的文本相似度（基于归一化后的编辑距离）。
func similarity(a, b string) float64 {
	na, nb := normalize(a), normalize(b)
	if na == "" && nb == "" {
		return 1
	}
	maxLen := len([]rune(na))
	if l := len([]rune(nb)); l > maxLen {
		maxLen = l
	}
	if maxLen == 0 {
		return 0
	}
	dist := levenshtein(na, nb)
	return 1 - float64(dist)/float64(maxLen)
}

// ensurePeriod 保证句子以中文句末标点收尾。
func ensurePeriod(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	runes := []rune(s)
	last := runes[len(runes)-1]
	if strings.ContainsRune("。！？!?；;.", last) {
		return s
	}
	return s + "。"
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
