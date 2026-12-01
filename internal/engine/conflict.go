package engine

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"formhelp/internal/model"
)

var (
	rangeLengthRe = regexp.MustCompile(`(\d+)\s*[–\-~至到]\s*(\d+)\s*(?:个)?(?:字符|字|位)`)
	maxLengthRe   = regexp.MustCompile(`(?:最多|不超过|上限|≤|<=)\s*(\d+)\s*(?:个)?(?:字符|字|位)`)
	minLengthRe   = regexp.MustCompile(`(?:至少|不少于|下限|≥|>=)\s*(\d+)\s*(?:个)?(?:字符|字|位)`)
	plainLengthRe = regexp.MustCompile(`(\d+)\s*(?:个)?(?:字符|字|位)`)
)

type lengthMention struct {
	raw   string
	kind  string // range | max | min | plain
	min   int
	max   int
	start int // 整条匹配在原文中的字节偏移
}

type textSpan struct {
	start int
	end   int
}

// ExtractLengthMentions 抽取文案中显式写出的长度/位数约束，重叠片段只保留更具体的匹配。
func ExtractLengthMentions(text string) []lengthMention {
	var accepted []textSpan
	var out []lengthMention
	overlaps := func(start, end int) bool {
		for _, sp := range accepted {
			if start < sp.end && sp.start < end {
				return true
			}
		}
		return false
	}
	parse := func(re *regexp.Regexp, kind string) {
		for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
			start, end := loc[0], loc[1]
			if overlaps(start, end) {
				continue
			}
			men := lengthMention{raw: text[start:end], kind: kind}
			men.start = start
			if kind == "range" && len(loc) >= 4 {
				men.min, _ = strconv.Atoi(text[loc[2]:loc[3]])
				men.max, _ = strconv.Atoi(text[loc[4]:loc[5]])
			} else if len(loc) >= 2 {
				n, _ := strconv.Atoi(text[loc[2]:loc[3]])
				if kind == "max" {
					men.max = n
				} else if kind == "min" {
					men.min = n
				} else {
					men.min, men.max = n, n
				}
			}
			accepted = append(accepted, textSpan{start, end})
			out = append(out, men)
		}
	}
	parse(rangeLengthRe, "range")
	parse(maxLengthRe, "max")
	parse(minLengthRe, "min")
	parse(plainLengthRe, "plain")
	return out
}

// DetectConflictReasons 比对人工版本与当前规则，返回具体冲突理由。
// st 用于把依赖链路径 ID 解析为字段名；node 是本字段在影响链中的位置。
func DetectConflictReasons(st *model.State, f *model.Field, node model.AffectedNode, changedID, changedLabel string) []string {
	var reasons []string
	oldHelp := ""
	if f.Applied != nil {
		oldHelp = f.Applied.Help
	}

	for _, men := range ExtractLengthMentions(oldHelp) {
		switch men.kind {
		case "range":
			if (f.Rules.MinLength > 0 && men.min != f.Rules.MinLength) ||
				(f.Rules.MaxLength > 0 && men.max != f.Rules.MaxLength) {
				reasons = append(reasons, fmt.Sprintf("人工文案写“%s”，与当前长度规则（%d–%d 个字符）不一致",
					men.raw, f.Rules.MinLength, f.Rules.MaxLength))
			}
		case "max":
			if f.Rules.MaxLength > 0 && men.max != f.Rules.MaxLength {
				reasons = append(reasons, fmt.Sprintf("人工文案写“%s”，但当前最大长度规则为 %d 个字符", men.raw, f.Rules.MaxLength))
			}
		case "min":
			if f.Rules.MinLength > 0 && men.min != f.Rules.MinLength {
				reasons = append(reasons, fmt.Sprintf("人工文案写“%s”，但当前最小长度规则为 %d 个字符", men.raw, f.Rules.MinLength))
			}
		case "plain":
			if isErrorWarningContext(oldHelp, men.start) {
				break
			}
			if f.Rules.MaxLength > 0 && men.max != f.Rules.MaxLength && f.Rules.MinLength == 0 {
				reasons = append(reasons, fmt.Sprintf("人工文案强调“%s”，但当前长度上限为 %d 个字符", men.raw, f.Rules.MaxLength))
			} else if f.Rules.PatternHint != "" && !strings.Contains(f.Rules.PatternHint, strconv.Itoa(men.min)) {
				reasons = append(reasons, fmt.Sprintf("人工文案强调“%s”，但当前格式说明为“%s”，需核对是否仍成立", men.raw, f.Rules.PatternHint))
			}
		}
	}

	if f.Rules.Required {
		if containsAny(oldHelp, "选填", "非必填", "可不填", "不必填", "可以不填") {
			reasons = append(reasons, "人工文案表述为可选，但当前规则为必填（条件显示字段在显示后也为必填）")
		}
	} else if strings.Contains(oldHelp, "必填") && !strings.Contains(oldHelp, "不必填") {
		reasons = append(reasons, "人工文案包含“必填”，但当前规则已改为非必填")
	}

	if len(f.RuleHistory) > 0 {
		prev := f.RuleHistory[len(f.RuleHistory)-1].Rules
		currentLabels := map[string]bool{}
		for _, o := range f.Rules.Options {
			currentLabels[o.Label] = true
		}
		for _, o := range prev.Options {
			if !currentLabels[o.Label] && strings.Contains(oldHelp, o.Label) {
				reasons = append(reasons, fmt.Sprintf("人工文案引用了旧选项「%s」，该选项已移除或更名", o.Label))
			}
		}
		if prev.Cross != nil && f.Rules.Cross != nil && *prev.Cross != *f.Rules.Cross {
			reasons = append(reasons, fmt.Sprintf("跨字段校验已由 %s 改为 %s，人工文案中的比较说明需更新",
				crossDesc(prev.Cross), crossDesc(f.Rules.Cross)))
		}
	}

	if changedID == f.ID {
		reasons = append(reasons, "本字段规则刚发生变更，当前生效的是人工版本，新建议基于最新规则生成，请逐字段确认")
	} else if node.Depth > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"上游字段「%s」规则变更，重算沿依赖链传播到本字段（路径：%s）；人工版本已保留，需确认是否采纳新建议",
			changedLabel, strings.Join(ChainLabels(st, node.Path), " → ")))
	}

	seen := map[string]bool{}
	uniq := reasons[:0]
	for _, r := range reasons {
		if seen[r] {
			continue
		}
		seen[r] = true
		uniq = append(uniq, r)
	}
	return uniq
}

func crossDesc(c *model.CrossCheck) string {
	if c == nil {
		return "无"
	}
	return c.Type + "→" + c.Field
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// isErrorWarningContext 判断数字片段是否处于“常见错误/旧格式提醒”语境，
// 例如“不要填成 15 位旧税号”中的 15 位不是对当前输入的长度约束。
func isErrorWarningContext(text string, byteStart int) bool {
	if byteStart <= 0 {
		return false
	}
	prefix := []rune(text[:byteStart])
	window := prefix
	if len(window) > 18 {
		window = window[len(window)-18:]
	}
	context := string(window)
	return containsAny(context, "不要", "别填", "勿", "避免", "误填", "错填", "填成", "写成", "旧", "老版", "以前")
}
