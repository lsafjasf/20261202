package httpapi

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/service"
	"expenseclassifier/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st)
	return New(svc).Handler(), svc
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 400 {
		t.Fatalf("%s %s -> %d %s", method, path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func TestHTTPEndToEnd(t *testing.T) {
	h, _ := newTestServer(t)

	// 1. multipart CSV import
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "expenses.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("商户,描述,金额\n星巴克,咖啡,38\n未知店,杂项,50\n"))
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", rec.Code, rec.Body.String())
	}
	var imported struct {
		State struct {
			Rows []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"rows"`
		} `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	if len(imported.State.Rows) != 2 {
		t.Fatalf("应导入 2 行, got %d", len(imported.State.Rows))
	}

	// 2. edit the low-confidence row, then confirm both
	doJSON(t, h, http.MethodPut, "/api/rows/row_0002", map[string]string{
		"category": "人工类别", "project": "人工项目", "reason": "核实后修改",
	})
	confirm := doJSON(t, h, http.MethodPost, "/api/confirm", map[string]any{
		"rowIds": []string{"row_0001", "row_0002"}, "note": "e2e",
	})
	if confirm["locked"].(float64) != 2 {
		t.Fatalf("应锁定 2 行, got %v", confirm["locked"])
	}

	// 3. locked row rejects edits with 409
	req2 := httptest.NewRequest(http.MethodPut, "/api/rows/row_0001",
		bytes.NewReader([]byte(`{"category":"x","project":"y","reason":"z"}`)))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("锁定行应返回 409, got %d", rec2.Code)
	}

	// 4. rule change bumps version and skips locked rows
	rules := store.DefaultRules()
	rules.KeywordRules = append(rules.KeywordRules, domain.KeywordRule{
		Keyword: "咖啡", Category: "福利", Project: "员工关怀", Score: 0.98,
	})
	out := doJSON(t, h, http.MethodPut, "/api/rules", rules)
	recompute := out["recompute"].(map[string]any)
	if recompute["ruleVersion"] != "v2" || recompute["skippedLocked"].(float64) != 2 {
		t.Fatalf("规则更新结果错误: %v", recompute)
	}

	// 5. undo the batch restores both rows
	state := doJSON(t, h, http.MethodGet, "/api/state", nil)
	batches := state["batches"].([]any)
	batchID := batches[0].(map[string]any)["id"].(string)
	undo := doJSON(t, h, http.MethodPost, "/api/batches/"+batchID+"/undo", nil)
	if undo["restored"].(float64) != 2 {
		t.Fatalf("撤销应恢复 2 行, got %v", undo["restored"])
	}

	// 6. static index page is embedded and served
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK || !bytes.Contains(rec3.Body.Bytes(), []byte("费用自动分类工具")) {
		t.Fatalf("静态首页未正确托管: %d", rec3.Code)
	}
}
