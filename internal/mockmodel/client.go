package mockmodel

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"account-capability-control/internal/domain"
)

type Client struct{}

type Completion struct {
	Text         string
	PromptTokens int
	OutputTokens int
	TotalTokens  int
}

func (Client) Complete(model domain.Model, prompt string, contextTokens int, tools []string) Completion {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		trimmed = "未填写提示词"
	}
	runes := []rune(trimmed)
	if len(runes) > 48 {
		trimmed = string(runes[:48]) + "…"
	}
	toolText := "未调用工具"
	if len(tools) > 0 {
		toolText = "已使用 " + strings.Join(tools, "、")
	}
	text := fmt.Sprintf(
		"[%s · 本地 Mock] 已处理「%s」。上下文 %d tokens，%s。结论：请求在启动快照允许的范围内完成。",
		model.Name, trimmed, contextTokens, toolText,
	)
	promptTokens := EstimatePromptTokens(prompt)
	outputTokens := EstimateOutputTokens(text)
	return Completion{
		Text:         text,
		PromptTokens: promptTokens,
		OutputTokens: outputTokens,
		TotalTokens:  contextTokens + promptTokens + outputTokens,
	}
}

func EstimatePromptTokens(prompt string) int {
	runes := utf8.RuneCountInString(strings.TrimSpace(prompt))
	if runes == 0 {
		return 8
	}
	return runes/2 + 6
}

func EstimateOutputTokens(text string) int {
	runes := utf8.RuneCountInString(text)
	return runes/2 + 16
}
