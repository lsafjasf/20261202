package mockgen

import (
	"fmt"
	"strconv"
	"strings"

	"formhelp/internal/model"
)

// constraintFrag 是帮助文案中的一个规则片段及其可选歧义标注。
type constraintFrag struct {
	text       string
	markQuote  string
	markKind   string
	markReason string
	markTip    string
}

func buildHelp(f *model.Field, all []*model.Field) (string, []model.Mark) {
	var sentences []string
	var marks []model.Mark

	opening := "请填写" + f.Label
	if purpose := strings.TrimSpace(f.Purpose); purpose != "" {
		purpose = strings.TrimRight(purpose, "。；;，, ")
		opening += "，" + purpose
	}
	sentences = append(sentences, opening+"。")

	var frags []constraintFrag
	frags = append(frags, visibilityFrags(f, all)...)
	frags = append(frags, lengthFrags(f)...)
	frags = append(frags, patternFrag(f)...)
	frags = append(frags, numericFrag(f)...)
	frags = append(frags, optionsFrag(f)...)
	frags = append(frags, crossFrag(f, all)...)

	if len(frags) > 0 {
		parts := make([]string, 0, len(frags))
		for _, fr := range frags {
			parts = append(parts, fr.text)
			if fr.markQuote != "" {
				marks = append(marks, model.Mark{
					Target: "help", Quote: fr.markQuote, Kind: fr.markKind,
					Reason: fr.markReason, Suggestion: fr.markTip,
				})
			}
		}
		sentences = append(sentences, strings.Join(parts, "；")+"。")
	}

	if errors := ParseErrorItems(f.CommonErrors); len(errors) > 0 {
		tip := "易错点：" + strings.Join(errors, "；")
		sentences = append(sentences, tip+"。")
		for _, word := range vagueWords(errors) {
			marks = append(marks, model.Mark{
				Target: "help", Quote: vagueQuote(errors, word), Kind: "vague",
				Reason:     "“" + word + "”属于模糊措辞，不同填写者可能有不同理解。",
				Suggestion: "改为明确的取值范围、枚举项或格式要求。",
			})
		}
	}

	help := strings.Join(sentences, "")
	// 基于最终文本补全所有标注的偏移。
	resolved := make([]model.Mark, 0, len(marks))
	for _, m := range marks {
		if m.Quote == "" {
			continue
		}
		rm := makeMark(m.Target, help, m.Quote, m.Kind, m.Reason, m.Suggestion)
		resolved = append(resolved, rm)
	}
	// 去重（同 quote+reason）。
	seen := map[string]bool{}
	uniq := resolved[:0]
	for _, m := range resolved {
		key := m.Target + "|" + m.Quote + "|" + m.Reason
		if seen[key] {
			continue
		}
		seen[key] = true
		uniq = append(uniq, m)
	}
	return help, uniq
}

func vagueWords(items []string) []string {
	dict := []string{"相关", "等", "之类", "大概", "尽量", "可能", "若干"}
	var hit []string
	for _, item := range items {
		for _, w := range dict {
			if strings.Contains(item, w) {
				hit = append(hit, w)
			}
		}
	}
	return hit
}

// vagueQuote 返回包含模糊词的原始错误条目，作为精确定位的标注片段。
func vagueQuote(items []string, word string) string {
	for _, item := range items {
		if strings.Contains(item, word) {
			return item
		}
	}
	return word
}

func visibilityFrags(f *model.Field, all []*model.Field) []constraintFrag {
	v := f.Rules.VisibleWhen
	if v == nil || len(v.Conditions) == 0 {
		if f.Rules.Required {
			return []constraintFrag{{text: "必填，不能为空"}}
		}
		return nil
	}
	condTexts := make([]string, 0, len(v.Conditions))
	for _, c := range v.Conditions {
		ref := fieldLabel(all, c.Field)
		desc := conditionDesc(c, all)
		condTexts = append(condTexts, ref+desc)
	}
	joiner := "且"
	if strings.EqualFold(v.Mode, "any") {
		joiner = "或"
	}
	cond := strings.Join(condTexts, joiner)
	text := "当" + cond + "时显示"
	if f.Rules.Required {
		text += "，显示后为必填"
	}
	fr := constraintFrag{text: text}
	if len(v.Conditions) > 0 {
		fr.markQuote = cond
		fr.markKind = "conditional"
		fr.markReason = "本字段按上游字段的取值条件显示，选项更名或条件调整后说明可能失效。"
		fr.markTip = "规则变更时沿依赖链传播重算，并以表单实时显示条件为准。"
	}
	return []constraintFrag{fr}
}

func conditionDesc(c model.Condition, all []*model.Field) string {
	switch c.Op {
	case "eq":
		return "等于「" + optionValueOrLabel(all, c.Field, c.Value) + "」"
	case "neq":
		return "不等于「" + optionValueOrLabel(all, c.Field, c.Value) + "」"
	case "in":
		vals := strings.Split(c.Value, "|")
		labels := make([]string, 0, len(vals))
		for _, v := range vals {
			labels = append(labels, optionValueOrLabel(all, c.Field, strings.TrimSpace(v)))
		}
		return "属于「" + strings.Join(labels, "、") + "」之一"
	case "nonempty":
		return "已填写"
	case "empty":
		return "未填写"
	case "gte":
		return "不小于 " + c.Value
	case "lte":
		return "不大于 " + c.Value
	default:
		return c.Op + " " + c.Value
	}
}

func optionValueOrLabel(all []*model.Field, fieldID, value string) string {
	for _, f := range all {
		if f.ID == fieldID {
			return optionLabel(f, value)
		}
	}
	return value
}

func lengthFrags(f *model.Field) []constraintFrag {
	min, max := f.Rules.MinLength, f.Rules.MaxLength
	if min == 0 && max == 0 {
		return nil
	}
	var text, quote string
	switch {
	case min > 0 && max > 0:
		text = fmt.Sprintf("长度为 %d–%d 个字符", min, max)
		quote = fmt.Sprintf("%d–%d 个字符", min, max)
	case max > 0:
		text = fmt.Sprintf("最多 %d 个字符", max)
		quote = fmt.Sprintf("%d 个字符", max)
	default:
		text = fmt.Sprintf("至少 %d 个字符", min)
		quote = fmt.Sprintf("%d 个字符", min)
	}
	return []constraintFrag{{
		text: text, markQuote: quote, markKind: "constraint",
		markReason: "“字符”的计数口径可能被理解为字节（中文 UTF-8 通常占 3 字节）或字数，前后端校验口径需一致。",
		markTip:    "明确按 Unicode 字符计数，并在示例中给出中英文混合样例。",
	}}
}

func patternFrag(f *model.Field) []constraintFrag {
	hint := strings.TrimSpace(f.Rules.PatternHint)
	if hint == "" {
		if f.Rules.Pattern == "" {
			return nil
		}
		hint = "需符合指定格式（正则 " + f.Rules.Pattern + "）"
	}
	fr := constraintFrag{text: "格式：" + hint}
	if n := digitUnit(hint); n != "" {
		fr.markQuote = n
		fr.markKind = "constraint"
		fr.markReason = "位数/格式要求容易与旧版格式、带空格或分隔符的写法混淆。"
		fr.markTip = "在说明中给出完整字符集与一个可直接照抄的合规示例。"
	} else {
		fr.markQuote = hint
		fr.markKind = "constraint"
		fr.markReason = "格式描述较抽象，用户难以判断自己的输入是否合规。"
		fr.markTip = "补充一个合规示例，并在字段下方提供即时格式校验。"
	}
	return []constraintFrag{fr}
}

func digitUnit(s string) string {
	for _, unit := range []string{"位", "个字符", "字符"} {
		idx := strings.Index(s, unit)
		if idx > 0 {
			start := idx
			for start > 0 {
				ch := s[start-1]
				if ch >= '0' && ch <= '9' {
					start--
					continue
				}
				break
			}
			if start < idx {
				return strings.TrimSpace(s[start : idx+len(unit)])
			}
		}
	}
	return ""
}

func numericFrag(f *model.Field) []constraintFrag {
	if f.Type != model.TypeNumber {
		return nil
	}
	min, max := f.Rules.Min, f.Rules.Max
	if min == nil && max == nil {
		return nil
	}
	var text, quote string
	switch {
	case min != nil && max != nil:
		text = fmt.Sprintf("数值范围 %s ~ %s", formatNum(*min), formatNum(*max))
		quote = fmt.Sprintf("%s ~ %s", formatNum(*min), formatNum(*max))
	case max != nil:
		text = "数值不超过 " + formatNum(*max)
		quote = formatNum(*max)
	default:
		text = "数值不小于 " + formatNum(*min)
		quote = formatNum(*min)
	}
	return []constraintFrag{{
		text: text, markQuote: quote, markKind: "constraint",
		markReason: "数值边界是否包含等号、是否允许小数/千分位，可能引起歧义。",
		markTip:    "明确边界开闭与小数位数，并在示例中给出边界内取值。",
	}}
}

func optionsFrag(f *model.Field) []constraintFrag {
	if len(f.Rules.Options) == 0 {
		return nil
	}
	labels := make([]string, 0, len(f.Rules.Options))
	for _, o := range f.Rules.Options {
		labels = append(labels, o.Label)
	}
	shown := labels
	quote := strings.Join(labels, "、")
	if len(labels) > 4 {
		shown = labels[:4]
		quote = strings.Join(labels[:4], "、") + " 等" + strconv.Itoa(len(labels)) + " 项"
	}
	text := "请从" + strings.Join(shown, "、") + "中选择"
	if len(labels) > 4 {
		text = "请从" + quote + "中选择"
	}
	return []constraintFrag{{
		text: text, markQuote: quote, markKind: "option",
		markReason: "枚举选项可能随业务调整，文案中的选项清单需要随规则变更同步重算。",
		markTip:    "选项增删或更名后触发影响分析，并沿依赖链检查条件显示文案。",
	}}
}

func crossFrag(f *model.Field, all []*model.Field) []constraintFrag {
	c := f.Rules.Cross
	if c == nil || c.Field == "" {
		return nil
	}
	other := fieldLabel(all, c.Field)
	var word string
	switch c.Type {
	case "gte":
		word = "不早于"
	case "lte":
		word = "不晚于"
	case "eq":
		word = "与"
	case "neq":
		word = "与"
	default:
		word = c.Type
	}
	quote := "「" + other + "」"
	text := "本字段取值需" + word + quote
	if c.Type == "eq" {
		text += "保持一致"
	}
	return []constraintFrag{{
		text: text, markQuote: quote, markKind: "conditional",
		markReason: "跨字段比较依赖另一字段的取值，用户只看本字段说明时容易忽略联动关系。",
		markTip:    "在关联字段旁同步展示校验提示，规则变更时沿依赖链传播重算。",
	}}
}

func formatNum(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func describeRules(f *model.Field, all []*model.Field) string {
	var parts []string
	if f.Rules.Required {
		parts = append(parts, "必填")
	}
	if f.Rules.MinLength > 0 || f.Rules.MaxLength > 0 {
		parts = append(parts, fmt.Sprintf("长度 %d..%d", f.Rules.MinLength, f.Rules.MaxLength))
	}
	if f.Rules.Pattern != "" {
		parts = append(parts, "正则 "+f.Rules.Pattern)
	}
	if f.Rules.PatternHint != "" {
		parts = append(parts, "格式说明 "+f.Rules.PatternHint)
	}
	if f.Rules.Min != nil || f.Rules.Max != nil {
		parts = append(parts, fmt.Sprintf("数值 %v..%v", f.Rules.Min, f.Rules.Max))
	}
	if len(f.Rules.Options) > 0 {
		vals := make([]string, 0, len(f.Rules.Options))
		for _, o := range f.Rules.Options {
			vals = append(vals, o.Value+":"+o.Label)
		}
		parts = append(parts, "选项 ["+strings.Join(vals, ", ")+"]")
	}
	if f.Rules.VisibleWhen != nil {
		parts = append(parts, "条件显示 "+strings.Join(conditionRefs(f.Rules.VisibleWhen), ","))
	}
	if f.Rules.Cross != nil {
		parts = append(parts, "跨字段 "+f.Rules.Cross.Type+"->"+f.Rules.Cross.Field)
	}
	if len(f.Rules.DependsOn) > 0 {
		parts = append(parts, "显式依赖 "+strings.Join(f.Rules.DependsOn, ","))
	}
	if len(parts) == 0 {
		return "无特殊约束"
	}
	return strings.Join(parts, "；")
}

func conditionRefs(v *model.Visibility) []string {
	out := make([]string, 0, len(v.Conditions))
	for _, c := range v.Conditions {
		out = append(out, c.Field+c.Op+c.Value)
	}
	return out
}

func buildExampleMarks(_ *model.Field, _ string) []model.Mark {
	return nil
}
