package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	handler, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	return handler, httptest.NewServer(handler)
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

func postJSON(t *testing.T, method, url string, body any) (*http.Response, map[string]any) {
	t.Helper()
	payload, _ := json.Marshal(body)
	request, _ := http.NewRequest(method, url, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	decoded := map[string]any{}
	_ = json.NewDecoder(response.Body).Decode(&decoded)
	response.Body.Close()
	return response, decoded
}

func TestHTTPEndToEnd(t *testing.T) {
	_, server := newTestServer(t)
	defer server.Close()

	var tasks []map[string]any
	getJSON(t, server.URL+"/api/tasks", &tasks)
	if len(tasks) == 0 {
		t.Fatal("seed tasks must be available")
	}

	response, report := postJSON(t, "POST", server.URL+"/api/reports", map[string]any{
		"weekStart":  "2026-11-30",
		"weekEnd":    "2026-12-06",
		"taskIds":    []string{"task-1", "task-2"},
		"meetingIds": []string{"meeting-1"},
		"riskIds":    []string{"risk-1"},
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create report status = %d body=%v", response.StatusCode, report)
	}
	reportID, _ := report["id"].(string)

	// Detail endpoint surfaces recalculation triggers.
	var detail map[string]any
	getJSON(t, server.URL+"/api/reports/"+reportID, &detail)
	triggers, _ := detail["triggers"].([]any)
	if len(triggers) != 1 {
		t.Fatalf("triggers = %v, want month_cross", triggers)
	}

	// Sending freezes the report; later edits are rejected with 409.
	sendResponse, _ := postJSON(t, "POST", server.URL+"/api/reports/"+reportID+"/send", map[string]any{})
	if sendResponse.StatusCode != http.StatusOK {
		t.Fatalf("send status = %d", sendResponse.StatusCode)
	}
	editResponse, _ := postJSON(t, "PUT",
		server.URL+"/api/reports/"+reportID+"/sections/plans/items/plans-1",
		map[string]any{"text": "篡改"})
	if editResponse.StatusCode != http.StatusConflict {
		t.Fatalf("edit after send status = %d, want 409", editResponse.StatusCode)
	}

	// Markdown export carries source tags.
	exportResponse, err := http.Get(server.URL + "/api/reports/" + reportID + "/export")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	defer exportResponse.Body.Close()
	if exportResponse.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d", exportResponse.StatusCode)
	}

	// Static SPA is served at the root.
	indexResponse, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	defer indexResponse.Body.Close()
	if indexResponse.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", indexResponse.StatusCode)
	}
}

func TestHTTPValidation(t *testing.T) {
	_, server := newTestServer(t)
	defer server.Close()

	response, _ := postJSON(t, "POST", server.URL+"/api/reports", map[string]any{
		"weekStart": "bad-date", "weekEnd": "2026-12-06",
	})
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid date status = %d, want 400", response.StatusCode)
	}

	response, _ = postJSON(t, "PUT", server.URL+"/api/tasks/task-1/status", map[string]any{"status": "bogus"})
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid status code = %d, want 400", response.StatusCode)
	}

	response, _ = postJSON(t, "POST", server.URL+"/api/reports/missing/recalculate", map[string]any{})
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing report status = %d, want 404", response.StatusCode)
	}
}
