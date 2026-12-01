package api

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"contentapproval/internal/store"
)

func newTestServer(t *testing.T, withStatic bool) (*Server, *httptest.Server) {
	t.Helper()
	st, err := store.OpenEmpty(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var staticFS fs.FS
	if withStatic {
		staticFS, err = fs.Sub(os.DirFS("../.."), "web")
		if err != nil {
			t.Fatal(err)
		}
	}
	srv := New(st, staticFS)
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return srv, ts
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, url, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	var data map[string]any
	_ = json.NewDecoder(res.Body).Decode(&data)
	return res.StatusCode, data
}

func TestHealthAndStaticPage(t *testing.T) {
	_, ts := newTestServer(t, true)
	status, data := doJSON(t, "GET", ts.URL+"/api/health", nil)
	if status != 200 || data["ok"] != true {
		t.Fatalf("health = %d %v", status, data)
	}
	res, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	buf := make([]byte, 4096)
	n, _ := res.Body.Read(buf)
	html := string(buf[:n])
	if res.StatusCode != 200 || !strings.Contains(html, "内容审批工作流") {
		t.Fatalf("index page status=%d contains=%v", res.StatusCode, strings.Contains(html, "内容审批工作流"))
	}
	res2, err := http.Get(ts.URL + "/js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != 200 {
		t.Fatalf("app.js status=%d", res2.StatusCode)
	}
}

func TestAPIFullApprovalFlowAndConflict(t *testing.T) {
	_, ts := newTestServer(t, false)

	status, data := doJSON(t, "POST", ts.URL+"/api/articles", map[string]any{
		"title":      "接口测试文章",
		"paragraphs": []map[string]string{{"text": "第一段内容，含 TODO 待补充。"}},
		"owner":      "林岚",
	})
	if status != 201 {
		t.Fatalf("create status=%d data=%v", status, data)
	}
	article := data["article"].(map[string]any)
	id := article["id"].(string)
	rev := int64(article["revision"].(float64))
	pid := article["paragraphs"].([]any)[0].(map[string]any)["id"].(string)

	// 提交（带修改），应生成 v2 与分析。
	status, data = doJSON(t, "POST", ts.URL+"/api/articles/"+id+"/submit", map[string]any{
		"title":        "接口测试文章",
		"paragraphs":   []map[string]string{{"id": pid, "text": "第一段已修改，含具体数据 100 条。"}},
		"baseRevision": rev, "author": "林岚",
	})
	if status != 200 {
		t.Fatalf("submit status=%d data=%v", status, data)
	}
	submitted := data["article"].(map[string]any)
	subRev := int64(submitted["revision"].(float64))
	if submitted["status"] != "submitted" || int(submitted["versionNo"].(float64)) != 2 {
		t.Fatalf("submit state wrong: %v", submitted)
	}
	if data["analysis"] == nil {
		t.Fatal("提交响应应包含 Mock 分析")
	}

	// 过期基线提交审批 -> 409 字段级冲突。
	status, data = doJSON(t, "POST", ts.URL+"/api/articles/"+id+"/reviews", map[string]any{
		"action": "return", "comment": "请补充", "reviewer": "周明",
		"anchors":      []map[string]any{{"paragraphId": pid, "quote": "具体数据", "note": "核对来源"}},
		"baseRevision": rev,
	})
	if status != 409 || data["error"] != "conflict" {
		t.Fatalf("expected 409 conflict, got %d %v", status, data)
	}
	conflict := data["conflict"].(map[string]any)
	fields := conflict["fields"].([]any)
	if len(fields) == 0 {
		t.Fatal("冲突载荷应包含字段级差异")
	}

	// 用最新修订号提交退回，带锚点。
	status, data = doJSON(t, "POST", ts.URL+"/api/articles/"+id+"/reviews", map[string]any{
		"action": "return", "comment": "数据需注明来源", "reviewer": "周明",
		"anchors":      []map[string]any{{"paragraphId": pid, "quote": "具体数据", "note": "核对来源"}},
		"baseRevision": subRev,
	})
	if status != 201 {
		t.Fatalf("review status=%d data=%v", status, data)
	}

	// 编辑退回稿并重新提交。
	status, data = doJSON(t, "GET", ts.URL+"/api/articles/"+id, nil)
	if status != 200 {
		t.Fatalf("get: %d", status)
	}
	cur := data["article"].(map[string]any)
	curRev := int64(cur["revision"].(float64))
	status, data = doJSON(t, "PUT", ts.URL+"/api/articles/"+id, map[string]any{
		"title":        "接口测试文章",
		"paragraphs":   []map[string]string{{"id": pid, "text": "第一段已补充来源：统计局 2026 年公报，100 条。"}},
		"baseRevision": curRev, "author": "林岚", "note": "按意见修改",
	})
	if status != 200 {
		t.Fatalf("save after return: %d %v", status, data)
	}
	saved := data["article"].(map[string]any)
	savedRev := int64(saved["revision"].(float64))
	status, data = doJSON(t, "POST", ts.URL+"/api/articles/"+id+"/submit", map[string]any{
		"title":        "接口测试文章",
		"paragraphs":   []map[string]string{{"id": pid, "text": "第一段已补充来源：统计局 2026 年公报，100 条，覆盖率 92%。"}},
		"baseRevision": savedRev, "author": "林岚",
	})
	if status != 200 {
		t.Fatalf("resubmit: %d %v", status, data)
	}

	// 审阅人通过。
	cur = data["article"].(map[string]any)
	curRev = int64(cur["revision"].(float64))
	status, data = doJSON(t, "POST", ts.URL+"/api/articles/"+id+"/reviews", map[string]any{
		"action": "approve", "comment": "补充完整，同意通过", "reviewer": "周明",
		"baseRevision": curRev,
	})
	if status != 201 {
		t.Fatalf("approve: %d %v", status, data)
	}

	// 终态校验：状态、版本链、意见锚点、分析。
	status, data = doJSON(t, "GET", ts.URL+"/api/articles/"+id, nil)
	final := data["article"].(map[string]any)
	if final["status"] != "approved" {
		t.Fatalf("final status = %v", final["status"])
	}
	versions := final["versions"].([]any)
	if len(versions) < 4 {
		t.Fatalf("版本链应保留 create/submit/save/submit 等，实际 %d", len(versions))
	}
	reviews := final["reviews"].([]any)
	if len(reviews) != 2 {
		t.Fatalf("应保留 2 条审批记录，实际 %d", len(reviews))
	}
	firstReview := reviews[0].(map[string]any)
	anchors := firstReview["anchors"].([]any)
	if len(anchors) != 1 || anchors[0].(map[string]any)["paragraphId"] != pid {
		t.Fatalf("退回意见锚点丢失: %+v", firstReview["anchors"])
	}

	// 已通过文章拒绝直接编辑。
	finalRev := int64(final["revision"].(float64))
	status, _ = doJSON(t, "PUT", ts.URL+"/api/articles/"+id, map[string]any{
		"title": "x", "paragraphs": []any{}, "baseRevision": finalRev,
	})
	if status != 409 {
		t.Fatalf("已通过文章编辑应被拒绝(409)，实际 %d", status)
	}

	// 列表与 404。
	status, data = doJSON(t, "GET", ts.URL+"/api/articles", nil)
	if status != 200 || len(data["articles"].([]any)) != 1 {
		t.Fatalf("list status=%d", status)
	}
	status, _ = doJSON(t, "GET", ts.URL+"/api/articles/missing", nil)
	if status != 404 {
		t.Fatalf("missing article应 404，实际 %d", status)
	}
}

func TestResetEndpoint(t *testing.T) {
	_, ts := newTestServer(t, false)
	status, _ := doJSON(t, "POST", ts.URL+"/api/reset", nil)
	if status != 200 {
		t.Fatalf("reset status=%d", status)
	}
	status, data := doJSON(t, "GET", ts.URL+"/api/articles", nil)
	if status != 200 || len(data["articles"].([]any)) != 3 {
		t.Fatalf("重置后应有 3 篇种子文章，status=%d", status)
	}
}
