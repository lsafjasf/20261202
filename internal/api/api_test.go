package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"triage/internal/model"
	"triage/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	cls := model.NewMockClassifier()
	st, err := store.New(filepath.Join(t.TempDir(), "data.json"), cls.Classify)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewServer(st).Routes())
	t.Cleanup(srv.Close)
	return srv, st
}

func doJSON(t *testing.T, method, url, operator string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, url, reader)
	req.Header.Set("Content-Type", "application/json")
	if operator != "" {
		req.Header.Set("X-Operator", operator)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestEndToEndFlow(t *testing.T) {
	srv, st := newTestServer(t)
	base := srv.URL

	// 队列初始容量。
	status, _ := doJSON(t, http.MethodGet, base+"/api/teams", "", nil)
	if status != http.StatusOK {
		t.Fatalf("teams status %d", status)
	}

	// 提交问题，返回模型建议。
	status, created := doJSON(t, http.MethodPost, base+"/api/requests", "", map[string]string{
		"title": "生产接口报错超时", "content": "接口 500，页面无法访问", "submitter": "钱七",
	})
	if status != http.StatusCreated {
		t.Fatalf("submit status %d body=%v", status, created)
	}
	id, _ := created["id"].(string)
	sug, _ := created["suggested"].(map[string]any)
	if sug["teamId"] != "tech" {
		t.Fatalf("应建议 tech，实际 %v", sug["teamId"])
	}

	// 甲锁定并确认入队。
	if status, _ := doJSON(t, http.MethodPost, base+"/api/requests/"+id+"/lock", "甲", map[string]string{}); status != http.StatusOK {
		t.Fatalf("lock 甲失败 %d", status)
	}
	if status, body := doJSON(t, http.MethodPost, base+"/api/requests/"+id+"/lock", "乙", map[string]string{}); status != http.StatusConflict {
		t.Fatalf("乙应收到 409，实际 %d body=%v", status, body)
	}
	status, triaged := doJSON(t, http.MethodPost, base+"/api/requests/"+id+"/confirm", "甲", map[string]string{})
	if status != http.StatusOK || triaged["status"] != model.StatusTriaged {
		t.Fatalf("首次确认异常 %d %v", status, triaged["status"])
	}

	// 补充财务信息触发重分类，负责人保持不变。
	ownerBefore, _ := triaged["owner"].(string)
	status, sup := doJSON(t, http.MethodPost, base+"/api/requests/"+id+"/supplement", "甲", map[string]string{
		"title": "发票与退款", "content": "发票金额错误，申请退款并对账",
	})
	if status != http.StatusOK {
		t.Fatalf("supplement %d", status)
	}
	reqMap, _ := sup["request"].(map[string]any)
	if reqMap["teamId"] != "billing" || reqMap["owner"] != ownerBefore {
		t.Fatalf("重分类后队列/负责人异常: %v", reqMap)
	}

	// 回退恢复 tech，负责人与材料保留。
	status, rb := doJSON(t, http.MethodPost, base+"/api/requests/"+id+"/rollback", "甲", map[string]string{"note": "误判"})
	if status != http.StatusOK || rb["teamId"] != "tech" {
		t.Fatalf("回退异常 %d %v", status, rb["teamId"])
	}
	if rb["owner"] != ownerBefore {
		t.Fatal("回退后负责人丢失")
	}
	if mats, _ := rb["materials"].([]any); len(mats) != 1 {
		t.Fatalf("回退后材料丢失: %v", rb["materials"])
	}

	// 搜索。
	resp, err := http.Get(base + "/api/requests?q=发票")
	if err != nil {
		t.Fatal(err)
	}
	var list []map[string]any
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list) != 1 {
		t.Fatalf("搜索应命中 1 条，实际 %d", len(list))
	}

	// 容量调整。
	status, tm := doJSON(t, http.MethodPut, base+"/api/teams/tech/capacity", "管理员", map[string]int{"capacity": 9})
	if status != http.StatusOK || tm["capacity"].(float64) != 9 {
		t.Fatalf("容量调整异常 %d %v", status, tm)
	}

	// 持久化：重新打开同一文件数据仍在。
	st2, err := store.New(st.DataPathForTest(), model.NewMockClassifier().Classify)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st2.Get(id)
	if err != nil {
		t.Fatalf("重载后找不到请求: %v", err)
	}
	if got.Status != model.StatusTriaged || len(got.Materials) != 1 {
		t.Fatalf("持久化数据异常: %+v", got)
	}
}

func TestValidationErrors(t *testing.T) {
	srv, _ := newTestServer(t)
	status, body := doJSON(t, http.MethodPost, srv.URL+"/api/requests", "", map[string]string{
		"title": "", "content": "x",
	})
	if status != http.StatusBadRequest || body["error"] == "" {
		t.Fatalf("期望 400 错误信息，实际 %d %v", status, body)
	}
}
