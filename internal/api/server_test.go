package api

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"meeting-agenda/internal/agenda"
	"meeting-agenda/internal/mockmodel"
	"meeting-agenda/internal/store"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mm := mockmodel.New(slog.New(slog.NewTextHandler(io.Discard, nil)), time.Millisecond)
	s := NewServer(st, mm, embed.FS{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(s.Routes())
	t.Cleanup(ts.Close)
	return s, ts
}

func doJSON(t *testing.T, method, url string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return res.StatusCode, data
}

func sampleInputs() map[string]any {
	return map[string]any{
		"goalId":  "decision",
		"startAt": "2026-12-02T10:00",
		"attendees": []any{
			map[string]any{"id": "a1", "name": "张三"},
			map[string]any{"id": "a2", "name": "李四"},
			map[string]any{"id": "a3", "name": "王五"},
		},
		"materials": []any{
			map[string]any{"id": "m1", "title": "方案对比", "kind": "doc", "pages": 12},
		},
	}
}

func TestAPIFullFlowWithSaveFaultRetry(t *testing.T) {
	_, ts := newTestServer(t)
	base := ts.URL

	if code, data := doJSON(t, "GET", base+"/api/health", nil, nil); code != 200 || data["ok"] != true {
		t.Fatalf("health failed: %d %v", code, data)
	}
	if code, _ := doJSON(t, "GET", base+"/api/meta", nil, nil); code != 200 {
		t.Fatalf("meta status %d", code)
	}

	// Validation error path.
	bad := sampleInputs()
	bad["attendees"] = []any{}
	if code, data := doJSON(t, "POST", base+"/api/agendas/generate", bad, nil); code != 400 {
		t.Fatalf("expected 400 for no attendees, got %d %v", code, data)
	}

	// Generate.
	code, gen := doJSON(t, "POST", base+"/api/agendas/generate", sampleInputs(), nil)
	if code != 200 {
		t.Fatalf("generate status %d: %v", code, gen)
	}
	agendaMap := gen
	items := agendaMap["items"].([]any)
	if len(items) != 3 { // opening + 1 material + closing
		t.Fatalf("expected 3 items, got %d", len(items))
	}

	// Lock the material item and extend it; add attendees + material via recalc.
	locked := items[1].(map[string]any)
	locked["locked"] = true
	locked["durationMin"] = 30
	recalc := sampleInputs()
	recalc["items"] = items
	recalc["attendees"] = append(sampleInputs()["attendees"].([]any),
		map[string]any{"id": "a4", "name": "赵六"}, map[string]any{"id": "a5", "name": "钱七"})
	recalc["materials"] = append(sampleInputs()["materials"].([]any),
		map[string]any{"id": "m2", "title": "数据周报", "kind": "sheet", "pages": 8})
	code, rec := doJSON(t, "POST", base+"/api/agendas/recalculate", recalc, nil)
	if code != 200 {
		t.Fatalf("recalc status %d: %v", code, rec)
	}
	recItems := rec["items"].([]any)
	kept := recItems[1].(map[string]any)
	if kept["locked"] != true || kept["durationMin"].(float64) != 30 {
		t.Fatalf("locked item not preserved: %+v", kept)
	}
	if kept["overtimeMin"].(float64) <= 0 {
		t.Fatalf("expected locked overtime > 0: %+v", kept)
	}

	// Save succeeds.
	code, savedResp := doJSON(t, "POST", base+"/api/agendas", rec, nil)
	if code != 200 {
		t.Fatalf("save status %d: %v", code, savedResp)
	}
	saved := savedResp["agenda"].(map[string]any)
	id := saved["id"].(string)
	if id == "" || saved["version"].(float64) != 1 {
		t.Fatalf("unexpected saved agenda: %+v", saved)
	}

	// Fault injection: save fails but the client payload is untouched; retry fails too.
	if code, _ := doJSON(t, "POST", base+"/api/dev/faults", map[string]any{"saveFault": true}, nil); code != 200 {
		t.Fatal("fault switch failed")
	}
	if code, fail := doJSON(t, "POST", base+"/api/agendas", saved, nil); code != 500 || fail["error"].(map[string]any)["code"] != "SAVE_FAILED" {
		t.Fatalf("expected injected save failure 500 SAVE_FAILED, got %d %v", code, fail)
	}
	if code, _ := doJSON(t, "POST", base+"/api/agendas", saved, nil); code != 500 {
		t.Fatalf("retry while fault on should still fail, got %d", code)
	}

	// Header-based per-request fault also works.
	if code, _ := doJSON(t, "POST", base+"/api/agendas", saved, map[string]string{"X-Fault-Save": "1"}); code != 500 {
		t.Fatalf("header fault expected 500, got %d", code)
	}

	// Clear fault and resubmit the SAME arrangement -> upsert, version 2.
	doJSON(t, "POST", base+"/api/dev/faults", map[string]any{"saveFault": false}, nil)
	code, retryResp := doJSON(t, "POST", base+"/api/agendas", saved, nil)
	if code != 200 {
		t.Fatalf("retry save status %d: %v", code, retryResp)
	}
	retrySaved := retryResp["agenda"].(map[string]any)
	if retrySaved["id"] != id || retrySaved["version"].(float64) != 2 {
		t.Fatalf("expected same id version 2, got %+v", retrySaved)
	}

	// List / get / delete.
	code, listResp := doJSON(t, "GET", base+"/api/agendas", nil, nil)
	if code != 200 || len(listResp["agendas"].([]any)) != 1 {
		t.Fatalf("list failed: %d %v", code, listResp)
	}
	code, gotResp := doJSON(t, "GET", base+"/api/agendas/"+id, nil, nil)
	if code != 200 || gotResp["agenda"].(map[string]any)["id"] != id {
		t.Fatalf("get failed: %d %v", code, gotResp)
	}
	if code, _ := doJSON(t, "DELETE", base+"/api/agendas/"+id, nil, nil); code != 200 {
		t.Fatalf("delete status %d", code)
	}
	if code, _ := doJSON(t, "GET", base+"/api/agendas/"+id, nil, nil); code != 404 {
		t.Fatalf("expected 404 after delete, got %d", code)
	}
}

var _ = agenda.MockModelName
