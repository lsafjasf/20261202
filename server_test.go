package main

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"proofread/internal/proofread"
	"proofread/internal/store"
)

func TestAPIStateCheckAndAction(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "store.json"), proofread.NewLocalMockModel())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	webFS, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		t.Fatalf("prepare embedded web: %v", err)
	}

	handler := newHandler(st, webFS)
	server := httptest.NewServer(handler)
	defer server.Close()

	var report proofread.Report
	getJSON(t, server.URL+"/api/state", &report)
	if len(report.Issues) == 0 || report.Model.Name != proofread.ModelName {
		t.Fatalf("unexpected state: %+v", report)
	}
	issue := report.Issues[0]

	body, _ := json.Marshal(map[string]string{"text": report.Document.Text})
	response, err := http.Post(server.URL+"/api/check", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("check request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("check status %d: %s", response.StatusCode, raw)
	}
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatalf("decode check: %v", err)
	}
	if report.CheckRun == nil || report.CheckRun.RawFindingCount <= 0 {
		t.Fatalf("missing check run: %+v", report.CheckRun)
	}

	actionBody, _ := json.Marshal(map[string]string{"action": "accept"})
	request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/issues/"+issue.ID+"/action", bytes.NewReader(actionBody))
	request.Header.Set("Content-Type", "application/json")
	actionResponse, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("action request: %v", err)
	}
	defer actionResponse.Body.Close()
	if actionResponse.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(actionResponse.Body)
		t.Fatalf("action status %d: %s", actionResponse.StatusCode, raw)
	}
	var after proofread.Report
	if err := json.NewDecoder(actionResponse.Body).Decode(&after); err != nil {
		t.Fatalf("decode action: %v", err)
	}
	if after.Stats.Accepted != 1 {
		t.Fatalf("accepted count = %d, want 1", after.Stats.Accepted)
	}
}

func getJSON(t *testing.T, url string, target any) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status = %d", url, response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
}
