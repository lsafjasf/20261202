package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"promptlang/internal/config"
	"promptlang/internal/engine"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	store := writeStore(t)
	resolver := config.NewResolver(store)
	eng := engine.New()
	srv := New(store, resolver, eng)
	return srv, srv.Handler()
}

func writeStore(t *testing.T) *config.Store {
	t.Helper()
	dir := t.TempDir()
	registry := `{
  "defaultLocale": "en-US",
  "regionalPriority": ["zh-CN","zh-TW","zh-HK","en-GB","en-US","ja-JP","fr-FR","de-DE","ko-KR"],
  "supportedLocales": ["zh-CN","zh-TW","zh-HK","en-GB","en-US","ja-JP","fr-FR","de-DE","ko-KR"],
  "fallbackRules": {
    "zh-HK": ["zh-TW","en-US"],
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
		"en-US": `{"locale":"en-US","version":1,"systemPrompt":"S-en","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"MM/DD/YYYY","currency":"USD"},"forbidden":["guaranteed"]}`,
		"zh-CN": `{"locale":"zh-CN","version":2,"systemPrompt":"S-cn","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"YYYY年MM月DD日","currency":"CNY"},"forbidden":[]}`,
		"zh-TW": `{"locale":"zh-TW","version":1,"systemPrompt":"S-tw","template":"T {input} {today}","terminology":[],"regionalFormats":{"date":"YYYY/MM/DD","currency":"TWD"},"forbidden":[]}`,
	}
	for locale, raw := range configs {
		if err := os.WriteFile(filepath.Join(dir, "locales", locale+".json"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "changes.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := config.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) map[string]any {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code >= 400 {
		t.Fatalf("%s %s failed: %d %s", method, path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, rec.Body.String())
	}
	return out
}

func TestPreviewIncludesMissingAndResolvedLocales(t *testing.T) {
	_, handler := newTestServer(t)
	body := doJSON(t, handler, http.MethodPost, "/api/preview", map[string]any{
		"input": "refund my account",
	})
	entries, ok := body["entries"].([]any)
	if !ok || len(entries) != 9 {
		t.Fatalf("expected 9 preview entries, got %v", body["entries"])
	}

	foundMissing := false
	for _, raw := range entries {
		entry := raw.(map[string]any)
		resolution := entry["resolution"].(map[string]any)
		if resolution["requested"] == "zh-HK" {
			foundMissing = true
			if resolution["effectiveLocale"] != "zh-TW" {
				t.Fatalf("zh-HK should resolve via fallback, got %v", resolution)
			}
			if entry["prompt"] == nil || entry["mock"] == nil {
				t.Fatal("resolved fallback entry must still include prompt and mock")
			}
		}
		if resolution["requested"] == "zh-CN" && resolution["effectiveLocale"] != "zh-CN" {
			t.Fatalf("zh-CN should be a direct hit, got %v", resolution)
		}
	}
	if !foundMissing {
		t.Fatal("preview must include missing-version locales without blocking others")
	}
}

func TestEditMarksAffectedLocales(t *testing.T) {
	_, handler := newTestServer(t)
	body := doJSON(t, handler, http.MethodPut, "/api/configs/zh-TW", map[string]any{
		"systemPrompt": "更新後的繁體中文系統提示詞",
	})
	change := body["change"].(map[string]any)
	affected := change["affectedLocales"].([]any)

	hasHK := false
	for _, locale := range affected {
		if locale == "zh-HK" {
			hasHK = true
		}
	}
	if !hasHK {
		t.Fatalf("editing zh-TW must mark fallback-dependent zh-HK, got %v", affected)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/changes", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("changes endpoint failed: %d %s", rec.Code, rec.Body.String())
	}

	// The new prompt must be visible through the zh-HK fallback resolution.
	preview := doJSON(t, handler, http.MethodPost, "/api/preview", map[string]any{
		"input":   "hello",
		"locales": []string{"zh-HK"},
	})
	entry := preview["entries"].([]any)[0].(map[string]any)
	prompt := entry["prompt"].(map[string]any)
	full := prompt["full"].(string)
	if !bytes.Contains([]byte(full), []byte("更新後的繁體中文系統提示詞")) {
		t.Fatalf("fallback locale must see the new whole config, got %q", full)
	}
}

func TestMissingVersionCannotBeEdited(t *testing.T) {
	_, handler := newTestServer(t)
	raw, _ := json.Marshal(map[string]any{"notes": "x"})
	req := httptest.NewRequest(http.MethodPut, "/api/configs/zh-HK", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing-version edit, got %d", rec.Code)
	}
}
