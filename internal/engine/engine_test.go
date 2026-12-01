package engine

import (
	"strings"
	"testing"
	"time"

	"promptlang/internal/config"
)

func sampleConfig() *config.LocaleConfig {
	return &config.LocaleConfig{
		Locale:       "zh-CN",
		Version:      3,
		SystemPrompt: "使用 {locale} 回答",
		Template:     "请求：{input}；日期：{today}",
		Terminology: []config.Term{
			{Key: "refund", Source: "refund", Target: "退款"},
		},
		RegionalFormats: config.RegionalFormats{Date: "YYYY年MM月DD日", Currency: "CNY"},
		Forbidden:       []string{"绝对保证"},
	}
}

func TestRenderPromptUsesLocaleFormat(t *testing.T) {
	eng := New()
	cfg := sampleConfig()
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	prompt := eng.RenderPrompt(cfg, "refund please", now)

	if !strings.Contains(prompt.Full, "zh-CN") {
		t.Fatalf("system prompt substitution failed: %q", prompt.Full)
	}
	if !strings.Contains(prompt.Full, "2026年12月02日") {
		t.Fatalf("expected regional date format, got %q", prompt.Today)
	}
	if !strings.Contains(prompt.User, "refund please") {
		t.Fatalf("input substitution failed: %q", prompt.User)
	}
}

func TestGenerateAppliesTerminologyAndIsDeterministic(t *testing.T) {
	eng := New()
	cfg := sampleConfig()
	prompt := eng.RenderPrompt(cfg, "refund", time.Now())

	first := eng.Generate(cfg, "refund", prompt)
	second := eng.Generate(cfg, "refund", prompt)
	if first.DeterministicID != second.DeterministicID || first.Text != second.Text {
		t.Fatal("mock output must be deterministic for identical input and config")
	}
	if len(first.AppliedTerms) != 1 || first.AppliedTerms[0] != "refund -> 退款" {
		t.Fatalf("terminology not applied: %v", first.AppliedTerms)
	}
	if !first.Compliant {
		t.Fatal("clean mock output should be compliant")
	}
}

func TestForbiddenDetection(t *testing.T) {
	eng := New()
	cfg := sampleConfig()
	cfg.Forbidden = []string{"mock"}
	prompt := eng.RenderPrompt(cfg, "hello", time.Now())
	result := eng.Generate(cfg, "hello", prompt)
	if result.Compliant || len(result.ForbiddenHit) != 1 {
		t.Fatalf("expected forbidden hit, got %+v", result)
	}
}
