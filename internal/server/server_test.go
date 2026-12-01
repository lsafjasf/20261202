package server

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"course-notes/internal/notes"
)

func TestImportEditAndHighlightAPI(t *testing.T) {
	service, err := notes.NewService(notes.NewStore(filepath.Join(t.TempDir(), "state.json")))
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{
		"web/index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>ok</title>")},
	}
	handler, err := New(service, fs.FS(web))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Handler())
	defer server.Close()

	importBody := map[string]string{
		"title":       "第 1 课",
		"sessionDate": "2026-12-01",
		"text":        "第一章 基础\n概念：梯度下降\n摘要：沿梯度方向更新参数。\n示例：下山。\n待复习问题：学习率过大会怎样？",
	}
	body, _ := json.Marshal(importBody)
	response, err := http.Post(server.URL+"/api/imports", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("unexpected import status: %d", response.StatusCode)
	}
	var imported struct {
		Concepts []notes.Concept `json:"concepts"`
	}
	if err := json.NewDecoder(response.Body).Decode(&imported); err != nil {
		t.Fatal(err)
	}
	if len(imported.Concepts) != 1 {
		t.Fatalf("expected one concept, got %d", len(imported.Concepts))
	}
	conceptID := imported.Concepts[0].ID

	summaryBody := bytes.NewBufferString(`{"summary":"人工编辑后的摘要"}`)
	request, _ := http.NewRequest(http.MethodPatch, server.URL+"/api/concepts/"+conceptID, summaryBody)
	request.Header.Set("Content-Type", "application/json")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected summary status: %d", response.StatusCode)
	}

	highlightBody := bytes.NewBufferString(`{"highlighted":true,"reason":"课堂重点"}`)
	response, err = http.Post(server.URL+"/api/concepts/"+conceptID+"/highlight", "application/json", highlightBody)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected highlight status: %d", response.StatusCode)
	}
	var state notes.StateView
	if err := json.NewDecoder(response.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if state.Concepts[0].Summary != "人工编辑后的摘要" || !state.Concepts[0].Highlighted {
		t.Fatalf("edits not reflected: %#v", state.Concepts[0])
	}
	if len(state.Concepts[0].HighlightAudit) != 1 {
		t.Fatalf("highlight audit missing: %#v", state.Concepts[0].HighlightAudit)
	}
}

func TestStaticPageAndAPI404(t *testing.T) {
	service, err := notes.NewService(notes.NewStore(filepath.Join(t.TempDir(), "state.json")))
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{
		"web/index.html": &fstest.MapFile{Data: []byte("<h1>课堂织记</h1>")},
	}
	handler, err := New(service, fs.FS(web))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Handler())
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("static page status: %d", response.StatusCode)
	}

	response, err = http.Get(server.URL + "/api/does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("expected JSON API 404, got %d", response.StatusCode)
	}
}
