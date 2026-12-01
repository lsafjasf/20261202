package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"scheduler/internal/mockmodel"
	"scheduler/internal/scheduler"
	"scheduler/internal/store"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	settings := scheduler.Settings{StartDay: "2026-12-07", DailyMin: 480, MaxHorizonDays: 30}
	st, err := store.New(statePath, settings)
	if err != nil {
		t.Fatal(err)
	}
	return New(st, scheduler.New(), mockmodel.New()), statePath
}

func do(t *testing.T, handler http.Handler, method, path string, body any) APIResponse {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s 返回 %d: %s", method, path, rec.Code, rec.Body.String())
	}
	var resp APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestImportProducesScheduleAndPersists(t *testing.T) {
	handler, statePath := newTestServer(t)
	resp := do(t, handler.Handler(), http.MethodPost, "/api/import", map[string]string{
		"Text": "接口设计 2 小时，截止 2026-12-12\n联调 3 小时，依赖 #1",
	})

	if len(resp.Tasks) != 2 {
		t.Fatalf("应导入 2 个任务，实际: %d", len(resp.Tasks))
	}
	if len(resp.Schedule.Conflicts) != 0 {
		t.Fatalf("正常导入不应有冲突: %v", resp.Schedule.Conflicts)
	}
	second := resp.Tasks[1]
	if len(second.DependsOn) != 1 || second.DependsOn[0] != resp.Tasks[0].ID {
		t.Fatalf("依赖应映射为真实任务 id: %v", second.DependsOn)
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("状态应写入 JSON 文件: %v", err)
	}
}

func TestLockedTaskRejectsMove(t *testing.T) {
	handler, _ := newTestServer(t)
	resp := do(t, handler.Handler(), http.MethodPost, "/api/import", map[string]string{
		"Text": "任务甲 1 小时",
	})
	id := resp.Tasks[0].ID

	do(t, handler.Handler(), http.MethodPatch, "/api/tasks/"+id, map[string]any{"locked": true})

	data, _ := json.Marshal(map[string]string{"day": "2026-12-20"})
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+id, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("移动锁定项应被拒绝，实际状态码: %d", rec.Code)
	}
}

func TestBlockedTaskReturnsConflictChain(t *testing.T) {
	handler, _ := newTestServer(t)
	resp := do(t, handler.Handler(), http.MethodPost, "/api/import", map[string]string{
		"Text": "前置任务 1 小时，阻塞\n后置任务 1 小时，依赖 #1",
	})
	if len(resp.Schedule.Conflicts) < 2 {
		t.Fatalf("阻塞及其下游都应出现在冲突列表: %v", resp.Schedule.Conflicts)
	}
	for _, conflict := range resp.Schedule.Conflicts {
		if len(conflict.Chain) == 0 {
			t.Fatal("冲突必须携带冲突链")
		}
	}
}

func TestLockKeepsPositionAcrossReplan(t *testing.T) {
	handler, _ := newTestServer(t)
	resp := do(t, handler.Handler(), http.MethodPost, "/api/import", map[string]string{
		"Text": "任务甲 1 小时\n任务乙 1 小时",
	})
	id := resp.Tasks[0].ID

	locked := do(t, handler.Handler(), http.MethodPatch, "/api/tasks/"+id, map[string]any{"locked": true})
	lockedTask := locked.Tasks[0]
	if lockedTask.Day == "" {
		t.Fatal("锁定时应固化当前排期日")
	}

	after := do(t, handler.Handler(), http.MethodPatch, "/api/tasks/"+resp.Tasks[1].ID,
		map[string]any{"blocked": true})
	for _, task := range after.Tasks {
		if task.ID == id && task.Day != lockedTask.Day {
			t.Fatalf("重排后锁定项位置不能变化: %s != %s", task.Day, lockedTask.Day)
		}
	}
}
