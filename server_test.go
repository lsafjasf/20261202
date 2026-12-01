package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestSaveBlocksCycleAndPreservesHistory(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewServer(store, NewMockExtractor(), "web")

	stateRequest := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	stateResponse := httptest.NewRecorder()
	handler.ServeHTTP(stateResponse, stateRequest)
	if stateResponse.Code != http.StatusOK {
		t.Fatalf("state status: %d", stateResponse.Code)
	}
	var initial StateResponse
	if err := json.Unmarshal(stateResponse.Body.Bytes(), &initial); err != nil {
		t.Fatal(err)
	}
	if len(initial.History) != 2 {
		t.Fatalf("expected 2 seed revisions, got %d", len(initial.History))
	}

	graph := CloneGraph(initial.Draft)
	graph.Dependencies = append(graph.Dependencies, Dependency{
		ID: "cycle-edge", From: graph.Tasks[len(graph.Tasks)-1].ID,
		To: graph.Tasks[0].ID, Type: DependencyReview, Label: "回环",
	})
	payload, _ := json.Marshal(map[string]any{
		"baseRevisionId": initial.Current.ID,
		"graph":          graph,
	})
	saveRequest := httptest.NewRequest(http.MethodPost, "/api/revisions", bytes.NewReader(payload))
	saveResponse := httptest.NewRecorder()
	handler.ServeHTTP(saveResponse, saveRequest)
	if saveResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", saveResponse.Code, saveResponse.Body.String())
	}
	var blocked APIError
	if err := json.Unmarshal(saveResponse.Body.Bytes(), &blocked); err != nil {
		t.Fatal(err)
	}
	if len(blocked.Blockers) != 1 || blocked.Blockers[0].Type != "cycle" {
		t.Fatalf("expected cycle blocker, got %#v", blocked.Blockers)
	}
	if blocked.Diff == nil || len(blocked.Diff.DependenciesAdded) != 1 {
		t.Fatalf("expected version diff, got %#v", blocked.Diff)
	}
	if got := len(store.History()); got != 2 {
		t.Fatalf("blocked save changed history: %d", got)
	}
}

func TestSaveCreatesRevision(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	state := store.State()
	current := findRevision(state.Revisions, state.CurrentRevision)
	graph := CloneGraph(*state.Draft)
	graph.Tasks[0].Position.X += 20
	graph.Dependencies = append(graph.Dependencies, Dependency{
		ID: "soft-edge", From: graph.Tasks[1].ID, To: graph.Tasks[len(graph.Tasks)-1].ID,
		Type: DependencySoft, Label: "可并行",
	})
	result, err := store.SaveGraph(current.ID, graph)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Blockers) != 0 {
		t.Fatalf("unexpected blockers: %#v", result.Blockers)
	}
	if result.Revision == nil || result.Revision.Version != 3 {
		t.Fatalf("expected v3 revision, got %#v", result.Revision)
	}
	if got := len(store.History()); got != 3 {
		t.Fatalf("expected 3 revisions, got %d", got)
	}
}
