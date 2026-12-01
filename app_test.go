package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func fixedNow() time.Time {
	location := time.FixedZone("CST", 8*3600)
	return time.Date(2026, 12, 2, 10, 30, 0, 0, location)
}

func testServer(t *testing.T) *server {
	t.Helper()
	app, err := newServer(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	app.now = fixedNow
	return app
}

func callAPI(t *testing.T, app *server, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, &payload)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.ServeHTTP(response, request)
	result := make(map[string]any)
	if response.Body.Len() > 0 {
		_ = json.Unmarshal(response.Body.Bytes(), &result)
	}
	return response, result
}

func TestStableTaskIDIsOrderIndependent(t *testing.T) {
	first := stableTaskID([]string{"msg_b", "msg_a", "msg_a"})
	second := stableTaskID([]string{"msg_a", "msg_b"})
	if first != second {
		t.Fatalf("expected stable ID, got %q and %q", first, second)
	}
	if first == stableTaskID([]string{"msg_a"}) {
		t.Fatal("different source sets should not share an ID")
	}
}

func TestBuildDraftInfersDeadlineAndEvidence(t *testing.T) {
	messages := []Message{
		{
			ID: "msg_email", Kind: "email", Title: "Q4 数据迁移验收时间确认",
			Sender: "林晓", OccurredAt: "2026-12-02T09:18:00+08:00",
			Body: "客户希望我们在 12 月 5 日 前完成 Q4 数据迁移验收，并同步风险清单。请在周四前回复排期。",
		},
	}
	draft := buildDraft(messages, fixedNow())
	if draft.DueAt != "2026-12-05" {
		t.Fatalf("expected inferred deadline 2026-12-05, got %s", draft.DueAt)
	}
	if draft.Title == "" || len(draft.Evidence) != 1 || draft.Sources[0].URL != "#message/msg_email" {
		t.Fatalf("incomplete draft: %+v", draft)
	}
}

func TestWorkflowIsIdempotentAndPreservesAudit(t *testing.T) {
	app := testServer(t)
	due := "2026-12-05"

	response, draft := callAPI(t, app, http.MethodPost, "/api/drafts", map[string]any{
		"message_ids": []string{"msg_email_migration"},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("draft failed: %s", response.Body.String())
	}
	if draft["due_at"] != due {
		t.Fatalf("expected due date %s, got %v", due, draft["due_at"])
	}

	createBody := map[string]any{
		"title": "跟进 Q4 数据迁移验收", "due_at": due,
		"background": "客户希望完成迁移验收并同步风险。", "priority": "high",
		"source_ids": []string{"msg_email_migration"},
	}
	response, created := callAPI(t, app, http.MethodPost, "/api/tasks", createBody)
	if response.Code != http.StatusOK {
		t.Fatalf("create failed: %s", response.Body.String())
	}
	firstTask := created["task"].(map[string]any)
	firstID := firstTask["id"].(string)
	if firstID != stableTaskID([]string{"msg_email_migration"}) {
		t.Fatalf("unexpected task ID: %s", firstID)
	}

	response, repeated := callAPI(t, app, http.MethodPost, "/api/tasks", createBody)
	if response.Code != http.StatusOK {
		t.Fatalf("repeat failed: %s", response.Body.String())
	}
	if repeated["task"].(map[string]any)["id"] != firstID {
		t.Fatal("repeated conversion changed the stable task ID")
	}
	count := 0
	for _, task := range app.store.data.Tasks {
		if task.ID == firstID {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one task, found %d", count)
	}

	secondBody := map[string]any{
		"title": "补齐新用户引导埋点", "due_at": "2026-12-08",
		"background": "补齐实验埋点方案。", "priority": "normal",
		"source_ids": []string{"msg_chat_growth"},
	}
	response, second := callAPI(t, app, http.MethodPost, "/api/tasks", secondBody)
	if response.Code != http.StatusOK {
		t.Fatalf("second create failed: %s", response.Body.String())
	}
	secondID := second["task"].(map[string]any)["id"].(string)

	response, merged := callAPI(t, app, http.MethodPost, "/api/tasks/merge", map[string]any{
		"task_ids": []string{secondID, firstID},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("merge failed: %s", response.Body.String())
	}
	mergedTask := merged["task"].(map[string]any)
	wantMergedID := stableTaskID([]string{"msg_email_migration", "msg_chat_growth"})
	if mergedTask["id"] != wantMergedID {
		t.Fatalf("expected merged ID %s, got %v", wantMergedID, mergedTask["id"])
	}

	response, repeatedSource := callAPI(t, app, http.MethodPost, "/api/tasks", createBody)
	if response.Code != http.StatusOK {
		t.Fatalf("reconvert merged source failed: %s", response.Body.String())
	}
	if repeatedSource["task"].(map[string]any)["id"] != wantMergedID {
		t.Fatal("converting a merged source should keep the merged stable ID")
	}

	response, deleted := callAPI(t, app, http.MethodDelete, "/api/messages/msg_email_migration", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("delete failed: %s", response.Body.String())
	}
	if deleted["tasks_updated"].(float64) < 1 {
		t.Fatal("deleting a source should update its tasks")
	}
	_, stateResult := callAPI(t, app, http.MethodGet, "/api/state", nil)
	for _, item := range stateResult["messages"].([]any) {
		if item.(map[string]any)["id"] == "msg_email_migration" {
			t.Fatal("deleted message still appears in inbox")
		}
	}
	foundAudit := false
	for _, item := range stateResult["tasks"].([]any) {
		task := item.(map[string]any)
		if task["id"] != wantMergedID {
			continue
		}
		for _, sourceItem := range task["sources"].([]any) {
			source := sourceItem.(map[string]any)
			if source["message_id"] == "msg_email_migration" && source["deleted"] == true && source["quote"] != "" {
				foundAudit = true
			}
		}
	}
	if !foundAudit {
		t.Fatal("task did not retain deleted-source audit snapshot")
	}
}
