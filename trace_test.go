package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaskCombinedSensitiveFields(t *testing.T) {
	params := map[string]any{
		"authorization":  "Bearer raw-secret",
		"reviewerEmail":  "reviewer@example.com",
		"cardLast4":      "6222027788991204",
		"webhookSecret":  "whsec_raw",
		"maxTokens":      512,
		"to":             "destination@example.com",
		"body":           map[string]any{"phone": "13800138000", "customerEmail": "customer@example.com"},
		"safeReference":  "acct-8841",
		"adjustmentList": []any{"one", "two"},
	}

	masked, fields := maskParams(params)
	raw, _ := json.Marshal(masked)
	for _, secret := range []string{"raw-secret", "whsec_raw", "reviewer@example.com", "6222027788991204"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("masked params leak %q: %s", secret, raw)
		}
	}

	if got := masked["reviewerEmail"]; got != "r***@example.com" {
		t.Fatalf("reviewerEmail = %v", got)
	}
	if got := masked["cardLast4"]; got != "•••• 1204" {
		t.Fatalf("cardLast4 = %v", got)
	}
	if got := masked["authorization"]; got != "••••••（已脱敏）" {
		t.Fatalf("authorization = %v", got)
	}
	if got := masked["maxTokens"]; got != 512 {
		t.Fatalf("maxTokens should not be masked: %v", got)
	}
	if got := masked["to"]; got != "d***@example.com" {
		t.Fatalf("email value = %v", got)
	}
	if summary := summarizeParams(masked); strings.Contains(summary, "raw-secret") {
		t.Fatalf("summary leaks raw secret: %s", summary)
	}

	wantFields := map[string]bool{"authorization": true, "reviewerEmail": true, "cardLast4": true, "webhookSecret": true, "to": true, "body": true}
	for _, field := range fields {
		delete(wantFields, field)
	}
	if len(wantFields) > 0 {
		t.Fatalf("missing masked fields: %v (got %v)", wantFields, fields)
	}
}

func TestBuildTaskViewRelationsAndImpacts(t *testing.T) {
	var data traceFile
	if err := json.Unmarshal(seedData, &data); err != nil {
		t.Fatalf("decode seed: %v", err)
	}

	view := buildTaskView(data.Tasks[0])
	if view.CallCount != 8 {
		t.Fatalf("call count = %d", view.CallCount)
	}
	if view.RetryCount != 1 || view.FallbackCount != 1 || view.Compensation != 2 {
		t.Fatalf("relation counts = retry:%d fallback:%d compensation:%d", view.RetryCount, view.FallbackCount, view.Compensation)
	}
	if view.ImpactSummary.Files != 2 || view.ImpactSummary.External != 1 {
		t.Fatalf("impact summary = %+v", view.ImpactSummary)
	}

	var retryCall *callView
	for _, item := range view.AllCalls {
		if item.ID == "bill-c05" {
			retryCall = &callView{call: item}
			break
		}
	}
	if retryCall == nil {
		t.Fatal("retry call not found")
	}
	if retryCall.RelationLabel != "重试" || retryCall.OriginNodeIndex != 4 {
		t.Fatalf("retry relation not linked to node 4: %+v", retryCall.call)
	}
	if retryCall.Params["authorization"] != "••••••（已脱敏）" {
		t.Fatalf("authorization not masked: %v", retryCall.Params["authorization"])
	}

	foundChild := false
	for _, child := range view.Calls[0].Children[0].Children[0].Children[0].Children {
		if child.ID == "bill-c05" {
			foundChild = true
		}
	}
	if !foundChild {
		t.Fatal("retry call is not nested under the failed origin node")
	}
}

func TestAPIOverviewAndMockRun(t *testing.T) {
	temp := t.TempDir()
	store, err := loadStore(filepath.Join(temp, "tasks.json"), seedData)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(newMux(store, os.DirFS("web")))
	defer server.Close()

	response, err := http.Get(server.URL + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/tasks status = %d", response.StatusCode)
	}
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"mock-live-9e2a", "finance-ops@example.com", "13800138000"} {
		if strings.Contains(string(payload), secret) {
			t.Fatalf("API response leaks %q", secret)
		}
	}
	var overview overview
	if err := json.Unmarshal(payload, &overview); err != nil {
		t.Fatal(err)
	}
	if overview.Stats.TaskCount != 3 || overview.Stats.CallCount != 19 {
		t.Fatalf("overview stats = %+v", overview.Stats)
	}

	mockResponse, err := http.Post(server.URL+"/api/mock/run", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer mockResponse.Body.Close()
	if mockResponse.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/mock/run status = %d", mockResponse.StatusCode)
	}
	var created taskView
	if err := json.NewDecoder(mockResponse.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.CallCount != 5 || created.RetryCount != 1 || created.Compensation != 1 {
		t.Fatalf("mock task = calls:%d retry:%d compensation:%d", created.CallCount, created.RetryCount, created.Compensation)
	}

	raw, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), created.ID) {
		t.Fatalf("mock task not persisted: %s", fmt.Sprint(created.ID))
	}
}
