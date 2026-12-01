package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T) (*Server, *FileStore) {
	t.Helper()
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("创建临时存储失败: %v", err)
	}
	return NewServer(store, t.TempDir()), store
}

func doJSON(t *testing.T, h http.Handler, method, path, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("编码请求失败: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if id != "" {
		req.SetPathValue("id", id)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCreateAndGetCase(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := doJSON(t, srv.Handler(), http.MethodPost, "/api/cases", "", createRequest{Scenario: "revenue"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建仲裁单期望 201，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var created Case
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if len(created.Primary) != 1 || len(created.Backup) != 1 {
		t.Fatal("新建仲裁单应包含双方各一轮响应")
	}
	if created.CostTotal <= 0 {
		t.Fatal("应累计双方调用成本")
	}

	getRec := doJSON(t, srv.Handler(), http.MethodGet, "/api/cases/"+created.ID, created.ID, nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("查询仲裁单期望 200，实际 %d", getRec.Code)
	}
}

func TestFinalizeLocksCase(t *testing.T) {
	srv, _ := newTestServer(t)
	created := doJSON(t, srv.Handler(), http.MethodPost, "/api/cases", "", createRequest{Scenario: "missing"})
	var c Case
	if err := json.Unmarshal(created.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}

	fin := doJSON(t, srv.Handler(), http.MethodPost, "/api/cases/"+c.ID+"/finalize", c.ID, finalizeRequest{
		Responsible: RolePrimary,
		Arbitrator:  "tester",
		FinalAnswer: "结论",
	})
	if fin.Code != http.StatusOK {
		t.Fatalf("仲裁期望 200，实际 %d: %s", fin.Code, fin.Body.String())
	}

	locked := doJSON(t, srv.Handler(), http.MethodPost, "/api/cases/"+c.ID+"/reanswer", c.ID, reanswerRequest{Role: RolePrimary})
	if locked.Code != http.StatusConflict {
		t.Fatalf("锁定后重答应返回 409，实际 %d", locked.Code)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &Case{ID: "C-TEST-1", Title: "持久化测试", Status: CasePending}
	if err := store.Save(c); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	got, err := store.Get("C-TEST-1")
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if got.Title != "持久化测试" {
		t.Fatalf("读取内容不一致: %+v", got)
	}
	if _, err := store.Get("MISSING"); err != errCaseNotFound {
		t.Fatalf("不存在的仲裁单应返回 errCaseNotFound，实际 %v", err)
	}
}
