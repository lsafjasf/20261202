package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"reqbreak/internal/model"
	"reqbreak/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workspace.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(srv.Handler()), st
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	var reader *bytes.Buffer
	if body != nil {
		reader = &buf
	}
	var bodyReader io.Reader = http.NoBody
	if reader != nil {
		bodyReader = reader
	}
	req, _ := http.NewRequest(method, url, bodyReader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestSubmitAndEditFlow(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	status, body := doJSON(t, http.MethodPost, ts.URL+"/api/requirements",
		map[string]string{"rawText": "1. 用户可以在订单列表页导出 CSV 报表"})
	if status != http.StatusOK {
		t.Fatalf("提交需求失败: %v", body)
	}
	ws := body["workspace"].(map[string]any)
	tasks := ws["tasks"].([]any)
	if len(tasks) != 3 {
		t.Fatalf("应生成 3 个任务，实际 %d", len(tasks))
	}
	first := tasks[0].(map[string]any)
	taskID := first["id"].(string)

	status, body = doJSON(t, http.MethodPatch, ts.URL+"/api/tasks/"+taskID,
		map[string]string{"owner": "张三", "status": model.StatusDone})
	if status != http.StatusOK {
		t.Fatalf("更新任务失败: %v", body)
	}
	updated := body["tasks"].([]any)[0].(map[string]any)
	if updated["owner"] != "张三" || updated["status"] != model.StatusDone {
		t.Fatal("任务更新未生效")
	}
}

func TestRevisionProducesConflictForDoneTask(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	_, body := doJSON(t, http.MethodPost, ts.URL+"/api/requirements",
		map[string]string{"rawText": "1. 用户可以在订单列表页导出 CSV 报表"})
	taskID := body["workspace"].(map[string]any)["tasks"].([]any)[0].(map[string]any)["id"].(string)
	doJSON(t, http.MethodPatch, ts.URL+"/api/tasks/"+taskID,
		map[string]string{"status": model.StatusDone})

	status, body := doJSON(t, http.MethodPost, ts.URL+"/api/revisions",
		map[string]string{"rawText": "1. 用户可以在订单列表页导出 CSV 报表！"})
	if status != http.StatusOK {
		t.Fatalf("修订失败: %v", body)
	}
	report := body["report"].(map[string]any)
	if len(report["conflicts"].([]any)) == 0 {
		t.Fatal("修订已完成任务应产生冲突")
	}
	conflicts := body["workspace"].(map[string]any)["conflicts"].([]any)
	conflictID := conflicts[0].(map[string]any)["id"].(string)

	status, body = doJSON(t, http.MethodPost,
		ts.URL+"/api/conflicts/"+conflictID+"/resolve",
		map[string]string{"resolution": "keep"})
	if status != http.StatusOK {
		t.Fatalf("冲突处理失败: %v", body)
	}
	ws := body["workspace"].(map[string]any)
	resolved := ws["conflicts"].([]any)[0].(map[string]any)
	if resolved["resolved"] != true {
		t.Fatal("冲突应已标记为解决")
	}
}

func TestMergeAndDeleteEndpoints(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	_, body := doJSON(t, http.MethodPost, ts.URL+"/api/requirements",
		map[string]string{"rawText": "1. 条目甲\n2. 条目乙"})
	tasks := body["workspace"].(map[string]any)["tasks"].([]any)
	id1 := tasks[0].(map[string]any)["id"].(string)
	id2 := tasks[3].(map[string]any)["id"].(string)

	status, body := doJSON(t, http.MethodPost, ts.URL+"/api/tasks/merge",
		map[string]any{"ids": []string{id1, id2}, "title": "合并条目"})
	if status != http.StatusOK {
		t.Fatalf("合并失败: %v", body)
	}

	status, body = doJSON(t, http.MethodDelete, ts.URL+"/api/tasks/"+id1, nil)
	if status != http.StatusOK {
		t.Fatalf("删除失败: %v", body)
	}
	target := body["tasks"].([]any)[0].(map[string]any)
	if target["deleted"] != true {
		t.Fatal("删除应是软删除并保留记录")
	}
}

func TestPersistenceAcrossReopen(t *testing.T) {
	ts, st := newTestServer(t)
	defer ts.Close()

	doJSON(t, http.MethodPost, ts.URL+"/api/requirements",
		map[string]string{"rawText": "1. 持久化检查条目"})

	reopened, err := store.Open(st.Path())
	if err != nil {
		t.Fatal(err)
	}
	ws := reopened.Snapshot()
	if ws.Requirement.Version != 1 || len(ws.Tasks) != 3 {
		t.Fatal("重新打开后数据应完整保留")
	}
}
