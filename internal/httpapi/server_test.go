package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"account-capability-control/internal/catalog"
	"account-capability-control/internal/domain"
	"account-capability-control/internal/httpapi"
	"account-capability-control/internal/service"
	"account-capability-control/internal/store"
)

func testServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	cat, err := catalog.Load(filepath.Join(filepath.Dir(file), "..", "..", "data", "catalog.json"))
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	clock := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	svc, err := service.NewWithClock(st, cat, func() time.Time { return clock })
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	server := httptest.NewServer(httpapi.New(svc, nil).Handler())
	t.Cleanup(server.Close)
	return server, svc
}

func TestHTTPQuotaDenialAndDowngrade(t *testing.T) {
	server, _ := testServer(t)
	payload := map[string]any{
		"model_id":         "mock-pro",
		"prompt":           "超额请求",
		"context_tokens":   4000,
		"estimated_tokens": 50000,
		"tools":            []string{"web_search"},
	}
	body, _ := json.Marshal(payload)
	response, err := http.Post(server.URL+"/api/requests", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", response.StatusCode)
	}
	var result domain.RequestResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.Allowed || result.Reason == nil || result.Reason.Code != "token_quota_exceeded" {
		t.Fatalf("unexpected denial: %+v", result)
	}
	if result.PermissionID == "" {
		t.Fatal("denial must include permission record id")
	}

	changeBody := `{"kind":"downgrade","plan_id":"starter","reason":"预算调整"}`
	changeResponse, err := http.Post(server.URL+"/api/entitlements/change", "application/json", bytes.NewBufferString(changeBody))
	if err != nil {
		t.Fatalf("post change: %v", err)
	}
	defer changeResponse.Body.Close()
	if changeResponse.StatusCode != http.StatusOK {
		t.Fatalf("change status = %d", changeResponse.StatusCode)
	}
	var change service.ChangeResult
	if err := json.NewDecoder(changeResponse.Body).Decode(&change); err != nil {
		t.Fatalf("decode change: %v", err)
	}
	if change.Event.Snapshot.PlanID != "starter" {
		t.Fatalf("change plan = %s, want starter", change.Event.Snapshot.PlanID)
	}

	capsResponse, err := http.Get(server.URL + "/api/capabilities")
	if err != nil {
		t.Fatalf("get capabilities: %v", err)
	}
	defer capsResponse.Body.Close()
	var caps domain.Capabilities
	if err := json.NewDecoder(capsResponse.Body).Decode(&caps); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if caps.Resolution.Snapshot.PlanID != "starter" || caps.Resolution.Version != change.Event.Version {
		t.Fatalf("capabilities not using new version: %+v", caps.Resolution)
	}
}

func TestHTTPRejectsInvalidChange(t *testing.T) {
	server, _ := testServer(t)
	requestBody := `{"kind":"downgrade","plan_id":"scale","reason":"不可行的降级"}`
	response, err := http.Post(server.URL+"/api/entitlements/change", "application/json", bytes.NewBufferString(requestBody))
	if err != nil {
		t.Fatalf("post invalid change: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
}
