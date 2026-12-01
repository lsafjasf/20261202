package factcheck

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPSourceConflictFlow(t *testing.T) {
	store := newTestStore(t)
	server := httptest.NewServer(NewServer(store).Handler(nil))
	defer server.Close()

	created := requestJSON[View](t, http.MethodPost, server.URL+"/api/releases", map[string]any{
		"title": "HTTP 流程", "body": shortText, "editor": "林知夏",
	}, http.StatusCreated)
	number := firstFactByCategory(t, created.Facts, CategoryNumber)

	requestJSON[View](t, http.MethodPost, server.URL+"/api/releases/"+created.ID+"/facts/"+number.ID+"/sources", map[string]any{
		"name": "官方", "kind": "official", "claim": "2499元", "actor": "林知夏",
	}, http.StatusCreated)
	requestJSON[View](t, http.MethodPost, server.URL+"/api/releases/"+created.ID+"/facts/"+number.ID+"/confirm", map[string]any{
		"editor": "林知夏",
	}, http.StatusOK)
	conflicted := requestJSON[View](t, http.MethodPost, server.URL+"/api/releases/"+created.ID+"/facts/"+number.ID+"/sources", map[string]any{
		"name": "媒体", "kind": "media", "claim": "2299元", "actor": "林知夏",
	}, http.StatusCreated)
	updated := mustFact(t, conflicted.Facts, number.ID)
	if !updated.Conflict || updated.Status != StatusInvalidated {
		t.Fatalf("expected invalidated conflict, got %+v", updated)
	}

	failed := requestJSON[map[string]string](t, http.MethodPost, server.URL+"/api/releases/"+created.ID+"/facts/"+number.ID+"/confirm", map[string]any{
		"editor": "周主编",
	}, http.StatusConflict)
	if !strings.Contains(failed["error"], "conflict") {
		t.Fatalf("unexpected conflict error: %+v", failed)
	}

	list := requestJSON[struct {
		Releases []ReleaseSummary `json:"releases"`
	}](t, http.MethodGet, server.URL+"/api/releases", nil, http.StatusOK)
	if len(list.Releases) != 1 || list.Releases[0].Stats.Conflicts != 1 {
		t.Fatalf("unexpected release summary: %+v", list)
	}
}

func requestJSON[T any](t *testing.T, method, url string, body any, wantStatus int) T {
	t.Helper()
	var payload []byte
	var err error
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s %s: expected status %d, got %d", method, url, wantStatus, resp.StatusCode)
	}
	var value T
	if err := json.NewDecoder(resp.Body).Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}
