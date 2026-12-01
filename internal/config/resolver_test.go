package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	registry := `{
  "defaultLocale": "en-US",
  "regionalPriority": ["zh-CN","zh-TW","zh-HK","en-GB","en-US","ja-JP","fr-FR","de-DE","ko-KR"],
  "supportedLocales": ["zh-CN","zh-TW","zh-HK","en-GB","en-US","ja-JP","fr-FR","de-DE","ko-KR"],
  "fallbackRules": {
    "zh-CN": ["zh-TW","en-US"],
    "zh-TW": ["zh-CN","en-US"],
    "zh-HK": ["zh-TW","en-US"],
    "en-GB": ["en-US"],
    "ja-JP": ["en-US"],
    "fr-FR": ["en-US"],
    "de-DE": ["en-GB","en-US"],
    "ko-KR": ["en-US"]
  },
  "customRules": {
    "de-DE": ["en-US","en-GB"],
    "zh-HK": ["en-US","zh-TW"]
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), []byte(registry), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "locales"), 0o755); err != nil {
		t.Fatal(err)
	}

	configs := map[string]string{
		"en-US": `{"locale":"en-US","version":1,"systemPrompt":"S-en","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"MM/DD/YYYY"},"forbidden":["guaranteed"]}`,
		"zh-CN": `{"locale":"zh-CN","version":2,"systemPrompt":"S-cn","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"YYYY年MM月DD日"},"forbidden":[]}`,
		"zh-TW": `{"locale":"zh-TW","version":1,"systemPrompt":"S-tw","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"YYYY/MM/DD"},"forbidden":[]}`,
		"ja-JP": `{"locale":"ja-JP","version":1,"systemPrompt":"S-ja","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"YYYY/MM/DD"},"forbidden":[]}`,
		"fr-FR": `{"locale":"fr-FR","version":1,"systemPrompt":"S-fr","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"DD/MM/YYYY"},"forbidden":[]}`,
	}
	for locale, raw := range configs {
		if err := os.WriteFile(filepath.Join(dir, "locales", locale+".json"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestDirectHit(t *testing.T) {
	store := writeTestStore(t)
	resolver := NewResolver(store)
	result := resolver.Resolve("zh-CN")
	if !result.DirectHit || result.EffectiveLocale != "zh-CN" {
		t.Fatalf("expected direct hit zh-CN, got %+v", result)
	}
	if len(result.Chain) != 0 {
		t.Fatalf("direct hit must have empty chain, got %v", result.Chain)
	}
}

func TestSameLanguageFallback(t *testing.T) {
	store := writeTestStore(t)
	resolver := NewResolver(store)
	result := resolver.Resolve("zh-HK")
	if result.DirectHit || result.EffectiveLocale != "zh-TW" {
		t.Fatalf("expected zh-HK to fall back to zh-TW, got effective=%q", result.EffectiveLocale)
	}
	if len(result.Conflicts) != 1 {
		t.Fatalf("expected one flagged conflict, got %v", result.Conflicts)
	}
	if result.Chain[0].Reason == "" || !result.Chain[0].Conflict {
		t.Fatalf("expected conflict hop with reason, got %+v", result.Chain[0])
	}
	if result.Effective.SystemPrompt != "S-tw" {
		t.Fatalf("fallback must use the whole zh-TW config, got %q", result.Effective.SystemPrompt)
	}
}

func TestConflictResolvedByRegionalPriority(t *testing.T) {
	store := writeTestStore(t)
	resolver := NewResolver(store)

	// en-GB is missing. fallbackRules prefer en-GB first, customRules prefer
	// en-US first. Regional priority ranks en-GB above en-US, so BFS visits
	// en-GB (missing) then en-US (available).
	result := resolver.Resolve("de-DE")
	if result.Error != "" {
		t.Fatalf("unexpected error: %s", result.Error)
	}
	if result.EffectiveLocale != "en-US" {
		t.Fatalf("expected en-US after priority-ordered chain, got %q", result.EffectiveLocale)
	}
	visited := map[string]bool{}
	for _, hop := range result.Chain {
		visited[hop.To] = true
		if !hop.Conflict {
			t.Fatalf("de-DE hops must be marked conflict, got %+v", hop)
		}
	}
	if !visited["en-GB"] || !visited["en-US"] {
		t.Fatalf("expected chain through en-GB then en-US, got %v", result.Chain)
	}
}

func TestUnsupportedLocale(t *testing.T) {
	store := writeTestStore(t)
	resolver := NewResolver(store)
	result := resolver.Resolve("xx-XX")
	if result.Error == "" || result.Effective != nil {
		t.Fatalf("expected error for unsupported locale, got %+v", result)
	}
}

func TestResolveAllDoesNotBlockOnMissing(t *testing.T) {
	store := writeTestStore(t)
	resolver := NewResolver(store)
	all := resolver.ResolveAll()
	if len(all) != 9 {
		t.Fatalf("expected 9 entries, got %d", len(all))
	}
	if all["en-US"].EffectiveLocale != "en-US" {
		t.Fatal("available locale must still resolve while others are missing")
	}
	if all["de-DE"].Error != "" {
		t.Fatalf("missing version must resolve via fallback, got error %q", all["de-DE"].Error)
	}
}

func TestAffectedLocales(t *testing.T) {
	store := writeTestStore(t)
	resolver := NewResolver(store)

	affectedTW := resolver.AffectedLocales("zh-TW")
	found := map[string]bool{}
	for _, locale := range affectedTW {
		found[locale] = true
	}
	if !found["zh-TW"] || !found["zh-HK"] {
		t.Fatalf("zh-TW change must mark itself and zh-HK, got %v", affectedTW)
	}

	affectedUS := resolver.AffectedLocales("en-US")
	if len(affectedUS) < 4 {
		t.Fatalf("en-US backs many locales, expected broad impact, got %v", affectedUS)
	}
}

func TestStatusesFlagRuleConflict(t *testing.T) {
	store := writeTestStore(t)
	resolver := NewResolver(store)
	statuses := resolver.Statuses()
	conflicts := map[string]bool{}
	for _, status := range statuses {
		if status.RuleConflict {
			conflicts[status.Locale] = true
		}
	}
	if !conflicts["de-DE"] || !conflicts["zh-HK"] {
		t.Fatalf("expected de-DE and zh-HK conflicts, got %v", conflicts)
	}
}
