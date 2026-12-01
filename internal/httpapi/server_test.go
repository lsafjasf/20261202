package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"newsletter/internal/llm"
	"newsletter/internal/service"
	"newsletter/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	svc, err := service.New(store.New(path), llm.New())
	if err != nil {
		t.Fatalf("service.New: %v", err)
	}
	return New(svc)
}

func postJSON(t *testing.T, h http.Handler, path string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST %s 状态码 = %d, body=%s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	return out
}

func briefingOf(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	b, ok := out["briefing"].(map[string]any)
	if !ok {
		t.Fatalf("响应缺少 briefing: %v", out)
	}
	return b
}

func TestStaticIndexServed(t *testing.T) {
	h := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("首页状态码 = %d", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("邮件简报编排工具")) {
		t.Fatal("首页内容异常")
	}
}

func TestFullWorkflowOverHTTP(t *testing.T) {
	h := newTestServer(t)

	out := postJSON(t, h, "/api/briefing/generate", map[string]any{
		"articleIds": []string{"a1", "a2", "a4", "a7"},
	})
	b := briefingOf(t, out)
	sections := b["sections"].([]any)
	refs := b["refs"].([]any)
	if len(sections) != 3 || len(refs) != 4 {
		t.Fatalf("生成结构异常: sections=%d refs=%d", len(sections), len(refs))
	}

	firstSection := sections[0].(map[string]any)
	sectionID := firstSection["id"].(string)
	firstRef := refs[0].(map[string]any)
	refID := firstRef["id"].(string)

	// 人工编辑并锁定标题。
	locked := "HTTP 链路锁定标题"
	out = patchJSON(t, h, "/api/refs/"+refID, map[string]any{
		"title":       locked,
		"titleLocked": true,
	})
	b = briefingOf(t, out)

	// 栏目重排。
	order := []string{}
	for _, sec := range b["sections"].([]any) {
		order = append(order, sec.(map[string]any)["id"].(string))
	}
	order = append(order[1:], order[0])
	out = postJSON(t, h, "/api/sections/reorder", map[string]any{"ids": order})
	b = briefingOf(t, out)

	var got map[string]any
	for _, item := range b["refs"].([]any) {
		ref := item.(map[string]any)
		if ref["id"] == refID {
			got = ref
		}
	}
	if got == nil {
		t.Fatal("重排后引用丢失")
	}
	if got["generatedTitle"] != locked {
		t.Fatalf("锁定标题被覆盖: %v", got["generatedTitle"])
	}

	// 同一文章重复加入同一栏目 -> 409。
	articleID := got["articleId"].(string)
	raw, _ := json.Marshal(map[string]string{"articleId": articleID})
	req := httptest.NewRequest(http.MethodPost, "/api/sections/"+sectionID+"/refs", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复引用期望 409, 得到 %d", rec.Code)
	}

	// 未生成简报场景下的错误码。
	emptyServer := newTestServer(t)
	req = httptest.NewRequest(http.MethodPost, "/api/briefing/regenerate", nil)
	rec = httptest.NewRecorder()
	emptyServer.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("未生成时期望 409, 得到 %d", rec.Code)
	}
}

func patchJSON(t *testing.T, h http.Handler, path string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPatch, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH %s 状态码 = %d, body=%s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	return out
}
