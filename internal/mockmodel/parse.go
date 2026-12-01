package mockmodel

import (
	"crypto/sha1"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"

	"reqbreak/internal/model"
)

// 停用词不参与签名，避免“的/了/一个”之类影响对齐。
var stopwords = map[string]bool{
	"的": true, "了": true, "和": true, "与": true, "及": true, "或": true, "在": true, "是": true, "我": true, "我们": true, "需要": true,
	"应该": true, "必须": true, "可以": true, "一个": true, "进行": true,
	"支持": true, "实现": true, "功能": true, "需求": true, "用户": true,
	"系统": true, "以及": true, "并": true, "且": true, "对": true,
}

var (
	numberedRe = regexp.MustCompile(`^\s*(?:\d+[.)、]|[-*•])\s*`)
	splitRe    = regexp.MustCompile(`[；;。\n]`)
	wordRe     = regexp.MustCompile(`[\p{Han}]+|[a-z0-9]+`)
)

// SplitItems 把需求文本拆成条目：先按编号/换行，再按分号/句号细分。
func SplitItems(raw string) []string {
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if numberedRe.MatchString(line) {
			line = numberedRe.ReplaceAllString(line, "")
		}
		for _, part := range splitRe.Split(line, -1) {
			part = strings.TrimSpace(part)
			if part != "" {
				lines = append(lines, part)
			}
		}
	}
	return lines
}

// Signature 提取去停用词后的字符级 bigram 集合。
// 中文按 rune 二元组切分，英文/数字保留整词，
// 这样条目被拆分或合并时，签名之间仍能保持集合包含关系。
func Signature(text string) []string {
	text = strings.ToLower(text)
	var sig []string
	for _, seg := range wordRe.FindAllString(text, -1) {
		if isAlnum(seg) {
			if !stopwords[seg] {
				sig = append(sig, seg)
			}
			continue
		}
		runes := []rune(seg)
		for i := 0; i+1 < len(runes); i++ {
			gram := string(runes[i : i+2])
			if stopwords[gram] {
				continue
			}
			sig = append(sig, gram)
		}
	}
	return dedup(sig)
}

// StableKey 由规范化词串生成稳定标识：纯标点/空格变化不会改变 key，
// 而内容增删会改变 key，从而进入拆分/合并/演化的对齐流程。
func StableKey(sig []string) string {
	h := sha1.Sum([]byte(canonicalText(sig)))
	return "k-" + hex.EncodeToString(h[:])[:10]
}

// canonicalText 去掉 bigram 结构，只保留词面内容用于身份哈希。
func canonicalText(sig []string) string {
	seen := map[string]bool{}
	var parts []string
	for _, gram := range sig {
		for _, r := range gram {
			token := string(r)
			if !seen[token] {
				seen[token] = true
				parts = append(parts, token)
			}
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "")
}

// Parse 是 mock 模型的入口：需求文本 -> 带稳定标识的条目列表。
func Parse(raw string) []model.RequirementItem {
	lines := SplitItems(raw)
	items := make([]model.RequirementItem, 0, len(lines))
	seen := map[string]bool{}
	for i, line := range lines {
		sig := Signature(line)
		key := StableKey(sig)
		// 极端情况下两个条目签名碰撞，追加序号保证唯一。
		if seen[key] {
			key = key + "-" + itoa(i)
		}
		seen[key] = true
		items = append(items, model.RequirementItem{
			Key:       key,
			Text:      line,
			Signature: sig,
			Order:     i,
		})
	}
	return items
}

func dedup(in []string) []string {
	seen := map[string]bool{}
	out := in[:0]
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func isAlnum(s string) bool {
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return s != ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
