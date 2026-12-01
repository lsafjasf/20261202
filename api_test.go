package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskPayloadHidesModelSources(t *testing.T) {
	library := loadTestLibrary(t)
	store, err := NewStore(filepath.Join(t.TempDir(), "evaluations.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewApp(library, store, defaultSummaryConfig(), nil).Handler()
	request := httptest.NewRequest(http.MethodGet, "/api/tasks/next?evaluator_id=reviewer_api_1", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, secret := range []string{"model_id", "m_cedar", "m_maple", "m_river"} {
		if strings.Contains(body, secret) {
			t.Fatalf("task payload leaked %q: %s", secret, body)
		}
	}
	var task Task
	if err := json.Unmarshal([]byte(body), &task); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	if task.TaskID == "" || len(task.Dimensions) != 4 {
		t.Fatalf("unexpected task: %+v", task)
	}
}

func TestSubmitAndSummaryDeduplicateVersions(t *testing.T) {
	library := loadTestLibrary(t)
	store, err := NewStore(filepath.Join(t.TempDir(), "evaluations.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewApp(library, store, defaultSummaryConfig(), nil).Handler()

	taskRequest := httptest.NewRequest(http.MethodGet, "/api/tasks/next?evaluator_id=reviewer_api_2", nil)
	taskResponse := httptest.NewRecorder()
	handler.ServeHTTP(taskResponse, taskRequest)
	var task Task
	if err := json.Unmarshal(taskResponse.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}

	submit := func(requestID string) SubmitResult {
		payload := SubmitRequest{
			TaskID:      task.TaskID,
			EvaluatorID: "reviewer_api_2",
			RequestID:   requestID,
			Preference:  SideA,
			Dimensions: map[string]string{
				DimFacts:        SideA,
				DimCitations:    SideB,
				DimCompleteness: SideA,
				DimExpression:   SideTie,
			},
			Reason:     "响应 A 的关键事实更可靠，引用较弱但整体更完整。",
			ReasonTags: []string{"覆盖更完整"},
		}
		data, _ := json.Marshal(payload)
		request := httptest.NewRequest(http.MethodPost, "/api/evaluations", bytes.NewReader(data))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusCreated {
			t.Fatalf("submit status = %d body=%s", response.Code, response.Body.String())
		}
		var result SubmitResult
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}

	first := submit("request_api_1")
	second := submit("request_api_2")
	if first.Version != 1 || second.Version != 2 || second.Evaluation.SupersedesID != first.Evaluation.ID {
		t.Fatalf("versions first=%d second=%d", first.Version, second.Version)
	}

	summaryRequest := httptest.NewRequest(http.MethodGet, "/api/summary", nil)
	summaryResponse := httptest.NewRecorder()
	handler.ServeHTTP(summaryResponse, summaryRequest)
	var summary Summary
	if err := json.Unmarshal(summaryResponse.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.SampleSize != 1 || summary.RetainedTotal != 2 || summary.Deduplicated != 1 {
		t.Fatalf("summary sample=%d retained=%d dedup=%d", summary.SampleSize, summary.RetainedTotal, summary.Deduplicated)
	}
	if summary.Leader != nil || summary.Status != "insufficient" {
		t.Fatalf("summary must not create a leader: %+v", summary)
	}
}
