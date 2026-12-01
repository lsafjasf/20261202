package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"handbook/internal/checker"
	"handbook/internal/domain"
	"handbook/internal/policy"
	"handbook/internal/service"
	"handbook/internal/store"
)

func TestCheckAPIEndToEnd(t *testing.T) {
	t.Parallel()
	handbook, err := policy.Load(filepath.Join("..", "..", "data", "handbook.json"))
	if err != nil {
		t.Fatalf("load policy: %v", err)
	}
	checks, err := store.OpenFile(filepath.Join(t.TempDir(), "checks.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(New(service.New(handbook, checker.NewMock(), checks), nil, logger))
	defer server.Close()

	created := doJSON[domain.Check](t, http.MethodPost, server.URL+"/api/checks", map[string]any{
		"employment_type": "full_time",
		"work_location":   "shanghai",
		"situation":       "员工正在试用期，计划每周远程办公两天，并咨询年假折算。",
	}, http.StatusCreated)
	if created.ID == "" || len(created.Revisions) != 1 {
		t.Fatalf("unexpected created check: %+v", created)
	}

	confirmed := doJSON[domain.Check](t, http.MethodPost,
		server.URL+"/api/checks/"+created.ID+"/confirmations",
		map[string]any{
			"revision":  1,
			"clause_id": "annual-leave",
			"decision":  "applicable",
			"note":      "按累计工龄折算",
			"manager":   "赵经理",
		}, http.StatusCreated)
	if len(confirmed.Confirmations) != 1 {
		t.Fatalf("expected confirmation to be stored: %+v", confirmed)
	}

	reassessed := doJSON[domain.Check](t, http.MethodPost,
		server.URL+"/api/checks/"+created.ID+"/reassess",
		map[string]any{
			"employment_type": "part_time",
			"work_location":   "remote",
			"situation":       "员工正在试用期，计划每周远程办公两天，并咨询年假折算。",
		}, http.StatusOK)
	if reassessed.CurrentRevision != 2 || len(reassessed.Revisions) != 2 {
		t.Fatalf("expected new revision: %+v", reassessed.Revisions)
	}
	if len(reassessed.Confirmations) != 1 {
		t.Fatal("reassessment should retain confirmation audit records")
	}

	fetched := doJSON[domain.Check](t, http.MethodGet, server.URL+"/api/checks/"+created.ID, nil, http.StatusOK)
	if fetched.CurrentRevision != 2 {
		t.Fatalf("persisted current revision = %d, want 2", fetched.CurrentRevision)
	}
}

func doJSON[T any](t *testing.T, method, url string, body any, wantStatus int) T {
	t.Helper()
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode request: %v", err)
		}
		payload = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, url, payload)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != wantStatus {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("%s %s status = %d, want %d: %s", method, url, response.StatusCode, wantStatus, raw)
	}
	var result T
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return result
}
