package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "state.json"), testTime)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewAPI(store))
	t.Cleanup(server.Close)
	return server
}

func TestAPIStateAndEvidence(t *testing.T) {
	server := testServer(t)
	response, err := http.Get(server.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET state status = %d", response.StatusCode)
	}
	var state State
	if err := json.NewDecoder(response.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if state.Revision != 18 || len(state.Decisions) != 5 {
		t.Fatalf("unexpected seed state: rev=%d decisions=%d", state.Revision, len(state.Decisions))
	}

	body := bytes.NewBufferString(`{"summary":"灰度数据已复核","actor":"陈墨","complete":true}`)
	request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/actions/ACT-202/evidence", body)
	request.Header.Set("Content-Type", "application/json")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(response.Body)
		t.Fatalf("evidence status = %d body=%s", response.StatusCode, payload)
	}
	var updated State
	if err := json.NewDecoder(response.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Revision != 19 {
		t.Fatalf("revision = %d, want 19", updated.Revision)
	}
	action, _ := findAction(&updated, "ACT-202")
	if action.Status != actionDone || len(action.Evidence) != 1 {
		t.Fatalf("action = %+v", action)
	}
}

func TestAPIRejectsInvalidPayloads(t *testing.T) {
	server := testServer(t)
	response, err := http.Post(server.URL+"/api/actions/ACT-201/evidence", "text/plain", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("content type status = %d", response.StatusCode)
	}

	response, err = http.Post(server.URL+"/api/actions/NOPE/evidence", "application/json",
		strings.NewReader(`{"summary":"x","complete":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("not found status = %d", response.StatusCode)
	}
}

func TestAPIMockExtract(t *testing.T) {
	server := testServer(t)
	response, err := http.Post(server.URL+"/api/mock/extract", "application/json",
		strings.NewReader(`{"transcript":"决定：客服入口上线\n行动：补齐埋点｜负责人：陈墨｜截止：2026-12-08"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	var extraction Extraction
	if err := json.NewDecoder(response.Body).Decode(&extraction); err != nil {
		t.Fatal(err)
	}
	if extraction.Model != "local-rules-mock-v1" || len(extraction.Decisions) != 1 {
		t.Fatalf("extraction = %+v", extraction)
	}
	if len(extraction.Decisions[0].Actions) != 1 || extraction.Decisions[0].Actions[0].Owner != "陈墨" {
		t.Fatalf("actions = %+v", extraction.Decisions[0].Actions)
	}
}
