package model

import (
	"fmt"
	"strings"

	"titlecompare/internal/domain"
)

// GenerateTitles 基于事实约束生成五条风格不同的候选标题，结果完全确定。
func GenerateTitles(facts domain.FactSet, summary string) []string {
	entity := firstOr(facts.Entities, firstKeyword(facts.Keywords, "核心事件"))
	number := firstOr(facts.Numbers, "")
	kw := firstOr(facts.Keywords, "行业观察")
	numberPrefix := ""
	if number != "" {
		numberPrefix = number + " "
	}

	titles := []string{
		fmt.Sprintf("%s%s迎来新进展，%s影响几何", numberPrefix, entity, kw),
		fmt.Sprintf("深度解读：%s背后的%s逻辑", entity, kw),
		fmt.Sprintf("%s%s：三个关键趋势值得关注", numberPrefix, entity),
		fmt.Sprintf("一文看懂%s如何重塑%s格局", entity, kw),
		fmt.Sprintf("%s持续升温，%s带来哪些启示", kw, entity),
	}
	return titles
}

// Rewrite 是确定性的本地 mock 改写，支持少量自然指令；保留事实由应用层校验。
func Rewrite(text, instruction string) string {
	instruction = strings.TrimSpace(instruction)
	switch {
	case strings.Contains(instruction, "问号") || strings.Contains(instruction, "问句") ||
		strings.Contains(instruction, "疑问") || strings.Contains(instruction, "提问"):
		questionText := text
		if !strings.HasSuffix(questionText, "？") && !strings.HasSuffix(questionText, "?") {
			questionText = text + "？"
		}
		return questionText
	case strings.Contains(instruction, "短") || strings.Contains(instruction, "精简") || strings.Contains(instruction, "缩短"):
		runes := []rune(text)
		if len(runes) > 14 {
			short := strings.TrimSpace(string(runes[:14]))
			if short != text {
				return short
			}
		}
		return text
	case instruction == "":
		return text
	default:
		suffixed := text + "（" + instruction + "）"
		if strings.Contains(text, "（"+instruction+"）") {
			return text
		}
		return suffixed
	}
}

func firstOr(items []string, fallback string) string {
	if len(items) > 0 && items[0] != "" {
		return items[0]
	}
	return fallback
}

func firstKeyword(items []string, fallback string) string {
	if len(items) > 0 {
		return items[0]
	}
	return fallback
}
