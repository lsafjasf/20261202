package main

import (
	"path/filepath"
	"testing"
)

func testEvaluation(seriesKey, requestID string, versionPreference string) Evaluation {
	return Evaluation{
		RequestID:       requestID,
		SeriesKey:       seriesKey,
		EvaluatorID:     "reviewer_test",
		InputID:         "input",
		LeftResponseID:  "left",
		RightResponseID: "right",
		Preference:      versionPreference,
		Dimensions: map[string]string{
			DimFacts:        SideA,
			DimCitations:    SideA,
			DimCompleteness: SideA,
			DimExpression:   SideA,
		},
		Reason:         "理由足够详细，可以复核",
		DatasetVersion: "test",
	}
}

func TestStoreVersionsAndIdempotency(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evaluations.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	first, created, err := store.Submit(testEvaluation("series", "request-1", SideA))
	if err != nil || !created {
		t.Fatalf("first submit: created=%v err=%v", created, err)
	}
	if first.Version != 1 {
		t.Fatalf("first version = %d, want 1", first.Version)
	}

	duplicate, created, err := store.Submit(testEvaluation("series", "request-1", SideA))
	if err != nil || created {
		t.Fatalf("duplicate submit: created=%v err=%v", created, err)
	}
	if duplicate.ID != first.ID || store.RetainedCount() != 1 {
		t.Fatalf("duplicate request should return the existing evaluation")
	}

	second, created, err := store.Submit(testEvaluation("series", "request-2", SideB))
	if err != nil || !created {
		t.Fatalf("second submit: created=%v err=%v", created, err)
	}
	if second.Version != 2 || second.SupersedesID != first.ID {
		t.Fatalf("second version = %d supersedes=%q", second.Version, second.SupersedesID)
	}
	if store.RetainedCount() != 2 {
		t.Fatalf("retained = %d, want 2", store.RetainedCount())
	}
	latest := store.Latest()
	if len(latest) != 1 || latest[0].Version != 2 || latest[0].Preference != SideB {
		t.Fatalf("latest = %+v, want only version 2", latest)
	}

	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if reloaded.RetainedCount() != 2 || len(reloaded.Latest()) != 1 {
		t.Fatalf("reloaded store did not preserve both versions")
	}
}
