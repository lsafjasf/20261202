// Package mockgen 实现本地 Mock 模型：以确定性的规则模板生成中文表单帮助文案、
// 示例值与歧义标注。它实现了与真实模型客户端一致的输入输出形状，
// 后续可替换为真正的 LLM 客户端而不动业务层。
package mockgen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"formhelp/internal/model"
)

// ModelName 是 Mock 模型标识。
const ModelName = "local-mock-copy-v1"

// Generator 是无状态的确定性文案生成器。
type Generator struct{}

// New 创建生成器。
func New() *Generator { return &Generator{} }

// InputSig 计算字段输入（元数据 + 规则）的签名，用于判断建议是否过期。
func InputSig(f *model.Field) string {
	canon := struct {
		Label        string          `json:"label"`
		Purpose      string          `json:"purpose"`
		CommonErrors string          `json:"commonErrors"`
		Type         model.FieldType `json:"type"`
		Rules        model.Rules     `json:"rules"`
	}{
		Label:        f.Label,
		Purpose:      f.Purpose,
		CommonErrors: f.CommonErrors,
		Type:         f.Type,
		Rules:        f.Rules,
	}
	raw, _ := json.Marshal(canon)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:12]
}

// BuildPrompt 构造模拟发给模型的结构化 Prompt（同时用于调用日志）。
func BuildPrompt(f *model.Field, all []*model.Field) string {
	var b strings.Builder
	b.WriteString("你是表单帮助文案生成器。请基于字段信息生成「简短说明」和「示例值」，")
	b.WriteString("并标记可能引起填写歧义的位置（约束口径、条件依赖、枚举选项、模糊措辞）。\n")
	fmt.Fprintf(&b, "字段名：%s\n", f.Label)
	fmt.Fprintf(&b, "用途：%s\n", strings.TrimSpace(f.Purpose))
	fmt.Fprintf(&b, "常见错误：%s\n", strings.TrimSpace(f.CommonErrors))
	fmt.Fprintf(&b, "控件类型：%s\n", f.Type)
	b.WriteString("规则：" + describeRules(f, all) + "\n")
	b.WriteString("输出要求：help 为 1~3 句简短中文说明；example 为可直接填入的示例值；")
	b.WriteString("marks 给出歧义片段及其原因与修改建议。")
	return b.String()
}

// Generate 为字段生成一版提案。all 用于解析依赖字段的名称。
func (g *Generator) Generate(f *model.Field, all []*model.Field) model.Proposal {
	start := time.Now()
	sig := InputSig(f)
	help, helpMarks := buildHelp(f, all)
	example := buildExample(f, all)
	marks := append(helpMarks, buildExampleMarks(f, example)...)

	out := map[string]any{
		"help":    help,
		"example": example,
		"marks":   marks,
	}
	outRaw, _ := json.Marshal(out)
	prompt := BuildPrompt(f, all)
	tokens := estimateTokens(prompt) + estimateTokens(string(outRaw))
	latency := time.Since(start).Milliseconds()
	if latency < 1 {
		latency = 1
	}
	return model.Proposal{
		Help:        help,
		Example:     example,
		Marks:       marks,
		Model:       ModelName,
		Sig:         sig,
		GeneratedAt: time.Now(),
		Tokens:      tokens,
		LatencyMS:   int(latency),
	}
}

// CallRecord 把一次生成包装成模型调用记录。
func (g *Generator) CallRecord(f *model.Field, p model.Proposal, seq int) model.ModelCall {
	output, _ := json.Marshal(map[string]any{
		"help":    p.Help,
		"example": p.Example,
		"marks":   p.Marks,
	})
	return model.ModelCall{
		ID:         fmt.Sprintf("m%d", seq),
		At:         p.GeneratedAt,
		Model:      p.Model,
		FieldID:    f.ID,
		FieldLabel: f.Label,
		Prompt:     BuildPrompt(f, nil),
		Output:     string(output),
		Tokens:     p.Tokens,
		LatencyMS:  p.LatencyMS,
	}
}

func estimateTokens(s string) int {
	runes := len([]rune(s))
	return runes/2 + 1
}

// ParseErrorItems 把常见错误自由文本拆成条目。
func ParseErrorItems(raw string) []string {
	separators := []string{"\n", "；", ";", "、", "，", ","}
	items := []string{strings.TrimSpace(raw)}
	for _, sep := range separators {
		var next []string
		for _, item := range items {
			for _, part := range strings.Split(item, sep) {
				next = append(next, part)
			}
		}
		items = next
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		item = strings.TrimLeft(item, "0123456789.、)）-· ")
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func fieldLabel(all []*model.Field, id string) string {
	for _, f := range all {
		if f.ID == id {
			return f.Label
		}
	}
	return id
}

func optionLabel(f *model.Field, value string) string {
	for _, o := range f.Rules.Options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

// runeIndex 返回 quote 在 text 中第 occurrence 次出现的 rune 偏移区间。
func runeRange(text, quote string, occurrence int) (int, int, bool) {
	runes := []rune(text)
	q := []rune(quote)
	if len(q) == 0 || len(q) > len(runes) {
		return 0, 0, false
	}
	hits := 0
	for i := 0; i+len(q) <= len(runes); i++ {
		match := true
		for j := range q {
			if runes[i+j] != q[j] {
				match = false
				break
			}
		}
		if match {
			if hits == occurrence {
				return i, i + len(q), true
			}
			hits++
		}
	}
	return 0, 0, false
}

func makeMark(target, text, quote, kind, reason, suggestion string) model.Mark {
	start, end, ok := runeRange(text, quote, 0)
	if !ok {
		return model.Mark{Target: target, Quote: quote, Kind: kind, Reason: reason, Suggestion: suggestion}
	}
	return model.Mark{
		Target: target, Start: start, End: end, Quote: quote,
		Kind: kind, Reason: reason, Suggestion: suggestion,
	}
}
