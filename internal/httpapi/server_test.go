package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"focusreview/internal/httpapi"
	"focusreview/internal/seed"
	"focusreview/internal/store"
	"focusreview/web"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := st.ReplaceAll(seed.Build()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return httpapi.New(st, web.Assets()).Handler()
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func TestFullFlowAndStaticPage(t *testing.T) {
	h := newTestHandler(t)

	// Static frontend is served from embedded files.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "专注复盘") {
		t.Fatalf("index page not served: code=%d body-len=%d", rec.Code, rec.Body.Len())
	}

	// Meta exposes weeks with the old rule flagged.
	code, meta := doJSON(t, h, http.MethodGet, "/api/meta", nil)
	if code != 200 {
		t.Fatalf("meta status = %d", code)
	}
	weeks, _ := meta["weeks"].([]any)
	if len(weeks) != 3 {
		t.Fatalf("meta weeks = %d, want 3", len(weeks))
	}
	foundOld := false
	for _, w := range weeks {
		wm := w.(map[string]any)
		if wm["weekId"] == "2026-W47" {
			if wm["comparable"].(bool) {
				t.Fatal("seed W47 must be incomparable")
			}
			foundOld = true
		}
	}
	if !foundOld {
		t.Fatal("W47 missing in meta")
	}

	// Create a session for the current week via the same payload the page sends.
	code, created := doJSON(t, h, http.MethodPost, "/api/sessions", map[string]any{
		"date": "2026-12-02", "taskId": "", "taskName": "接口联调任务", "taskVersion": "v1",
		"plannedMin": 30, "actualMin": 28,
		"interruptions": []map[string]any{{"rawReason": "微信消息", "count": 2}},
	})
	if code != http.StatusCreated {
		t.Fatalf("create session status = %d body=%v", code, created)
	}
	sess := created["session"].(map[string]any)
	if sess["id"] != "FS-0012" {
		t.Fatalf("new session id = %v, want FS-0012", sess["id"])
	}
	analysis := sess["analysis"].(map[string]any)
	if analysis["ruleVersion"] != "v2" || analysis["score"].(float64) <= 0 {
		t.Fatalf("unexpected analysis: %+v", analysis)
	}
	week := created["week"].(map[string]any)
	if week["weekId"] != "2026-W49" {
		t.Fatalf("week payload = %v", week["weekId"])
	}

	// Invalid input is rejected.
	if code, bad := doJSON(t, h, http.MethodPost, "/api/sessions", map[string]any{
		"date": "2026-12-02", "plannedMin": 0, "actualMin": 10,
		"interruptions": []any{},
	}); code != http.StatusBadRequest {
		t.Fatalf("invalid session status = %d body=%v", code, bad)
	}

	// Edit conclusion and save as the W49 weekly review.
	code, saved := doJSON(t, h, http.MethodPut, "/api/weekly/2026-W49", map[string]any{
		"title":       "W49 我的复盘",
		"conclusion":  "本周手机干扰仍有反复，但整体达成率稳定。",
		"adjustments": []string{"专注前把手机放到抽屉", "继续 45 分钟切块"},
	})
	if code != http.StatusOK {
		t.Fatalf("save review status = %d body=%v", code, saved)
	}
	review := saved["review"].(map[string]any)
	if review["comparable"] != true || review["ruleVersion"] != "v2" {
		t.Fatalf("saved review not current-rule comparable: %+v", review)
	}

	// Review list marks W47 old and W49 new.
	code, list := doJSON(t, h, http.MethodGet, "/api/weekly", nil)
	if code != 200 {
		t.Fatalf("list reviews status = %d", code)
	}
	reviews := list["reviews"].([]any)
	if len(reviews) != 3 {
		t.Fatalf("reviews = %d, want 3 (2 seed + 1 new)", len(reviews))
	}

	// Cross-week report merges and flags.
	code, report := doJSON(t, h, http.MethodPost, "/api/cross-week/report", map[string]any{
		"weekIds": []string{"2026-W47", "2026-W48", "2026-W49"},
	})
	if code != 200 {
		t.Fatalf("cross report status = %d body=%v", code, report)
	}
	merged := report["mergedReasons"].([]any)
	if len(merged) != 5 {
		t.Fatalf("merged reason categories = %d, want 5", len(merged))
	}
	weeksReport := report["weeks"].([]any)
	for _, w := range weeksReport {
		wm := w.(map[string]any)
		if wm["weekId"] == "2026-W47" && wm["comparable"].(bool) {
			t.Fatal("cross report W47 must be incomparable")
		}
	}

	// Unknown API path returns JSON 404 instead of the SPA page.
	req404 := httptest.NewRequest(http.MethodGet, "/api/nope", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound || !strings.Contains(rec404.Body.String(), "接口不存在") {
		t.Fatalf("unknown api path: code=%d body=%s", rec404.Code, rec404.Body.String())
	}
}
