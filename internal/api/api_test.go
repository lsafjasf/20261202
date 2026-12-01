package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"delegationpanel/internal/delegation"
)

func newAPITestServer(t *testing.T) *httptest.Server {
	t.Helper()
	service, err := delegation.NewService(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	service.SetClock(func() time.Time {
		return time.Date(2026, 12, 2, 4, 0, 0, 0, time.FixedZone("CST", 8*3600))
	})
	return httptest.NewServer(New(service, http.NotFoundHandler()))
}

func TestDelegateConflictIncludesFreshSuggestion(t *testing.T) {
	server := newAPITestServer(t)
	defer server.Close()

	body, err := json.Marshal(delegation.DelegateRequest{
		Action:                "accept",
		ActorID:               "mgr-linlan",
		CandidateID:           "mem-gubei",
		ExpectedTaskVersion:   99,
		ExpectedStateRevision: 1,
		Note:                  "stale request",
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	response, err := http.Post(
		server.URL+"/api/tasks/task-1042/delegate",
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", response.StatusCode)
	}
	var payload struct {
		Error struct {
			Code       string                 `json:"code"`
			Suggestion *delegation.Suggestion `json:"suggestion"`
		} `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Error.Code != "TASK_VERSION_CHANGED" {
		t.Fatalf("unexpected error code: %s", payload.Error.Code)
	}
	if payload.Error.Suggestion == nil || len(payload.Error.Suggestion.Candidates) == 0 {
		t.Fatal("conflict must include fresh candidates")
	}
}

func TestSuggestionEndpointReturnsRankedReasons(t *testing.T) {
	server := newAPITestServer(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/tasks/task-1044/suggestions")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.StatusCode)
	}
	var suggestion delegation.Suggestion
	if err := json.NewDecoder(response.Body).Decode(&suggestion); err != nil {
		t.Fatalf("decode suggestion: %v", err)
	}
	if len(suggestion.Candidates) < 2 {
		t.Fatalf("expected ranked candidates, got %d", len(suggestion.Candidates))
	}
	if len(suggestion.Candidates[0].Reasons) < 3 {
		t.Fatalf("expected explainable reasons, got %v", suggestion.Candidates[0].Reasons)
	}
}
