// Package engine assembles the final prompt from one whole locale
// configuration and produces a deterministic local mock model response.
package engine

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"promptlang/internal/config"
)

type Engine struct{}

func New() *Engine {
	return &Engine{}
}

// RenderedPrompt is the full prompt sent to the (mock) model.
type RenderedPrompt struct {
	System string `json:"system"`
	User   string `json:"user"`
	Full   string `json:"full"`
	Today  string `json:"today"`
}

// MockResult is the locally generated model response.
type MockResult struct {
	Text            string   `json:"text"`
	ForbiddenHit    []string `json:"forbiddenHit"`
	Compliant       bool     `json:"compliant"`
	AppliedTerms    []string `json:"appliedTerms"`
	DeterministicID string   `json:"deterministicId"`
}

// RenderPrompt fills the locale template with the input and a date formatted
// using the locale's own regional format. Only the effective whole
// configuration is used; no rules from other locales are mixed in.
func (e *Engine) RenderPrompt(cfg *config.LocaleConfig, input string, now time.Time) RenderedPrompt {
	today := formatDate(now, cfg.RegionalFormats.Date)
	replacements := map[string]string{
		"input":  input,
		"locale": cfg.Locale,
		"today":  today,
	}
	system := expand(cfg.SystemPrompt, replacements)
	user := expand(cfg.Template, replacements)
	return RenderedPrompt{
		System: system,
		User:   user,
		Full:   system + "\n\n" + user,
		Today:  today,
	}
}

// Generate produces a deterministic mock response derived from the resolved
// locale configuration. It never calls any external model.
func (e *Engine) Generate(cfg *config.LocaleConfig, input string, prompt RenderedPrompt) MockResult {
	sum := sha1.Sum([]byte(cfg.Locale + "|" + input + "|" + prompt.Full))
	hash := hex.EncodeToString(sum[:])[:10]

	var b strings.Builder
	fmt.Fprintf(&b, "[mock:%s v%d] ", cfg.Locale, cfg.Version)
	b.WriteString(mockSentence(cfg, input))
	b.WriteString(" (")
	b.WriteString(cfg.RegionalFormats.Currency)
	b.WriteString(", ")
	b.WriteString(cfg.RegionalFormats.Date)
	b.WriteString(")")

	text := b.String()
	hits := checkForbidden(text, cfg.Forbidden)

	applied := make([]string, 0, len(cfg.Terminology))
	lowerInput := strings.ToLower(input)
	for _, term := range cfg.Terminology {
		if strings.Contains(lowerInput, strings.ToLower(term.Source)) {
			applied = append(applied, term.Source+" -> "+term.Target)
		}
	}

	return MockResult{
		Text:            text,
		ForbiddenHit:    hits,
		Compliant:       len(hits) == 0,
		AppliedTerms:    applied,
		DeterministicID: hash,
	}
}

func mockSentence(cfg *config.LocaleConfig, input string) string {
	switch {
	case strings.HasPrefix(cfg.Locale, "zh"):
		return "已收到关于「" + input + "」的请求，将按" + cfg.Locale + "术语与格式处理。"
	case strings.HasPrefix(cfg.Locale, "ja"):
		return "「" + input + "」についてのご依頼を " + cfg.Locale + " の用語とフォーマットで対応します。"
	case strings.HasPrefix(cfg.Locale, "fr"):
		return "Demande « " + input + " » traitée avec la terminologie et les formats " + cfg.Locale + "."
	default:
		return "Received request \"" + input + "\"; handled with " + cfg.Locale + " terminology and formats."
	}
}

func checkForbidden(text string, forbidden []string) []string {
	lower := strings.ToLower(text)
	hits := []string{}
	for _, phrase := range forbidden {
		if strings.Contains(lower, strings.ToLower(phrase)) {
			hits = append(hits, phrase)
		}
	}
	return hits
}

func expand(template string, values map[string]string) string {
	out := template
	for key, value := range values {
		out = strings.ReplaceAll(out, "{"+key+"}", value)
	}
	return out
}

// formatDate supports the date patterns actually used by the bundled JSON
// configurations (YYYY, MM, DD tokens with arbitrary separators).
func formatDate(now time.Time, pattern string) string {
	year := fmt.Sprintf("%04d", now.Year())
	month := fmt.Sprintf("%02d", int(now.Month()))
	day := fmt.Sprintf("%02d", now.Day())
	out := pattern
	out = strings.ReplaceAll(out, "YYYY", year)
	out = strings.ReplaceAll(out, "MM", month)
	out = strings.ReplaceAll(out, "DD", day)
	return out
}
