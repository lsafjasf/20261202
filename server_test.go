package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestHandler(t *testing.T) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	srv, err := NewServer(dir)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv.Handler("static"), dir
}

func requestJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	resp := rec.Result()
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestAPIBootstrapAndFilter(t *testing.T) {
	h, _ := newTestHandler(t)

	code, boot := requestJSON(t, h, "GET", "/api/state", nil)
	if code != 200 {
		t.Fatalf("state status = %d", code)
	}
	records, ok := boot["records"].([]any)
	if !ok || len(records) != 20 {
		t.Fatalf("records = %v", boot["records"])
	}
	summary := boot["summary"].(map[string]any)
	wf := summary["workflow"].(map[string]any)
	if wf["flaggedTotal"].(float64) != 15 {
		t.Errorf("flaggedTotal = %v", wf["flaggedTotal"])
	}
	model := boot["model"].(map[string]any)
	if model["provider"] != "local-mock" {
		t.Errorf("model provider = %v", model["provider"])
	}

	code, filtered := requestJSON(t, h, "GET", "/api/records?severity=high", nil)
	if code != 200 {
		t.Fatalf("filter status = %d", code)
	}
	if filtered["count"].(float64) != 5 {
		t.Errorf("high filter count = %v, want 5", filtered["count"])
	}

	code, q := requestJSON(t, h, "GET", "/api/records?q=%E5%92%A8%E8%AF%A2&scope=all", nil)
	if code != 200 || q["count"].(float64) != 1 {
		t.Errorf("keyword filter code=%d body=%v", code, q)
	}
}

func TestAPINoteCompleteBudgetSwitchFlow(t *testing.T) {
	h, _ := newTestHandler(t)

	code, _ := requestJSON(t, h, "PUT", "/api/records/660203/note",
		map[string]string{"note": "咨询费超支来自数字化项目追加人天。", "actor": "王财务"})
	if code != 200 {
		t.Fatalf("save note status = %d", code)
	}
	code, done := requestJSON(t, h, "POST", "/api/records/660203/complete",
		map[string]string{"actor": "王财务"})
	if code != 200 {
		t.Fatalf("complete status = %d", code)
	}
	if done["confirmation"] == nil {
		t.Fatal("响应应包含上次确认结果")
	}

	// 别名路由：POST /api/budget/activate {versionId}
	code, switched := requestJSON(t, h, "POST", "/api/budget/activate",
		map[string]string{"versionId": "BV-2026Q4-V2", "actor": "主管"})
	if code != 200 {
		t.Fatalf("activate budget status = %d", code)
	}
	boot := switched["bootstrap"].(map[string]any)
	wf := boot["summary"].(map[string]any)["workflow"].(map[string]any)
	if wf["noteStale"].(float64) != 1 || wf["noteEdited"].(float64) != 1 {
		t.Errorf("切换版本后保留统计异常: %+v", wf)
	}
	if wf["lastConfirmed"].(float64) != 1 || wf["confirmationStale"].(float64) != 1 {
		t.Errorf("确认保留统计异常: %+v", wf)
	}

	code, detail := requestJSON(t, h, "GET", "/api/records/660203", nil)
	if code != 200 {
		t.Fatalf("get record status = %d", code)
	}
	rec := detail["record"].(map[string]any)
	if rec["note"] != "咨询费超支来自数字化项目追加人天。" {
		t.Errorf("人工说明未保留: %v", rec["note"])
	}
	if rec["noteStale"] != true {
		t.Error("人工说明应标记 noteStale=true")
	}
	if rec["lastConfirmation"] == nil {
		t.Error("上次确认结果丢失")
	}
}

func TestAPIActualRefreshRollbackAndBatchExhaustion(t *testing.T) {
	h, _ := newTestHandler(t)

	code, refreshed := requestJSON(t, h, "POST", "/api/actuals/refresh", map[string]string{"actor": "erp"})
	if code != 200 {
		t.Fatalf("refresh status = %d body=%v", code, refreshed)
	}
	snap := refreshed["snapshot"].(map[string]any)
	if snap["id"] != "AS-REFRESH-01" {
		t.Errorf("snapshot id = %v", snap["id"])
	}
	code, detail := requestJSON(t, h, "GET", "/api/records/660102", nil)
	rec := detail["record"].(map[string]any)
	if rec["actual"].(float64) != 1245000 {
		t.Errorf("回刷后实际值 = %v", rec["actual"])
	}

	code, rolled := requestJSON(t, h, "POST", "/api/actuals/rollback", map[string]string{})
	if code != 200 {
		t.Fatalf("rollback status = %d body=%v", code, rolled)
	}
	code, detail = requestJSON(t, h, "GET", "/api/records/660102", nil)
	rec = detail["record"].(map[string]any)
	if rec["actual"].(float64) != 1170000 {
		t.Errorf("回滚后实际值 = %v, want 1170000", rec["actual"])
	}

	// 两个批次依次应用后，第三次回刷返回 409。
	if code2, _ := requestJSON(t, h, "POST", "/api/actuals/refresh", nil); code2 != 200 {
		t.Fatalf("第二次回刷应成功, got %d", code2)
	}
	if code, exhausted := requestJSON(t, h, "POST", "/api/actuals/refresh", nil); code != 409 {
		t.Errorf("批次耗尽应 409, got %d body=%v", code, exhausted)
	}
}

func TestAPIPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	srv1, err := NewServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	h1 := srv1.Handler("static")
	if code, _ := requestJSON(t, h1, "PUT", "/api/records/660102/note",
		map[string]string{"note": "持久化的人工说明", "actor": "测试"}); code != 200 {
		t.Fatal("save note failed")
	}
	if code, _ := requestJSON(t, h1, "POST", "/api/records/660102/complete",
		map[string]string{"actor": "测试"}); code != 200 {
		t.Fatal("complete failed")
	}

	// 用同一数据目录重新启动服务，状态应从 state.json 恢复。
	srv2, err := NewServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	h2 := srv2.Handler("static")
	code, detail := requestJSON(t, h2, "GET", "/api/records/660102", nil)
	if code != 200 {
		t.Fatalf("restart get status = %d", code)
	}
	rec := detail["record"].(map[string]any)
	if rec["note"] != "持久化的人工说明" || rec["status"] != "completed" {
		t.Errorf("重启后状态未恢复: note=%v status=%v", rec["note"], rec["status"])
	}
	if rec["lastConfirmation"] == nil {
		t.Error("重启后上次确认结果丢失")
	}
}

func TestAPIErrorPaths(t *testing.T) {
	h, _ := newTestHandler(t)

	if code, _ := requestJSON(t, h, "GET", "/api/records/NOPE", nil); code != 404 {
		t.Errorf("缺失记录应 404, got %d", code)
	}
	if code, _ := requestJSON(t, h, "POST", "/api/budget/versions/BV-404/activate",
		map[string]string{}); code != 404 {
		t.Errorf("不存在预算版本应 404, got %d", code)
	}
	if code, body := requestJSON(t, h, "POST", "/api/actuals/rollback", nil); code != 400 {
		t.Errorf("无回刷历史时回滚应 400, got %d body=%v", code, body)
	}
}

func TestStaticIndexServed(t *testing.T) {
	h, _ := newTestHandler(t)
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("index status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "预算差异") {
		t.Error("首页应包含预算差异页面标题")
	}
}
