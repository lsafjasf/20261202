package main

import (
	"fmt"
	"path/filepath"
	"testing"
)

func loadTestLibrary(t *testing.T) *Library {
	t.Helper()
	library, err := LoadLibrary("data/mock.json")
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	return library
}

func pairsWithModel(t *testing.T, library *Library, modelID string) []Pair {
	t.Helper()
	result := make([]Pair, 0)
	for _, pair := range library.AllPairs() {
		left, _ := library.ResponseModel(pair.LeftResponseID)
		right, _ := library.ResponseModel(pair.RightResponseID)
		if left.ID == modelID || right.ID == modelID {
			result = append(result, pair)
		}
	}
	if len(result) == 0 {
		t.Fatalf("no pairs contain model %q", modelID)
	}
	return result
}

func addPreferredEvaluation(t *testing.T, store *Store, library *Library, pair Pair, evaluatorID, preferredModelID string) {
	t.Helper()
	leftModel, ok := library.ResponseModel(pair.LeftResponseID)
	if !ok {
		t.Fatal("left model not found")
	}
	rightModel, ok := library.ResponseModel(pair.RightResponseID)
	if !ok {
		t.Fatal("right model not found")
	}
	if leftModel.ID != preferredModelID && rightModel.ID != preferredModelID {
		t.Fatalf("preferred model not part of pair")
	}
	preference := SideB
	if leftModel.ID == preferredModelID {
		preference = SideA
	}
	ref := TaskRef{
		InputID:         pair.InputID,
		LeftResponseID:  pair.LeftResponseID,
		RightResponseID: pair.RightResponseID,
	}
	_, created, err := store.Submit(Evaluation{
		RequestID:       newID("test_request"),
		SeriesKey:       evaluatorID + "::" + ref.SeriesPart(),
		EvaluatorID:     evaluatorID,
		InputID:         pair.InputID,
		LeftResponseID:  pair.LeftResponseID,
		RightResponseID: pair.RightResponseID,
		Preference:      preference,
		Dimensions: map[string]string{
			DimFacts:        preference,
			DimCitations:    preference,
			DimCompleteness: preference,
			DimExpression:   preference,
		},
		Reason:         "证据充分，足以支持该选择",
		DatasetVersion: library.DatasetVersion(),
	})
	if err != nil || !created {
		t.Fatalf("submit evaluation: created=%v err=%v", created, err)
	}
}

func TestSummaryDoesNotDeclareWinnerBelowThreshold(t *testing.T) {
	library := loadTestLibrary(t)
	store, err := NewStore(filepath.Join(t.TempDir(), "evaluations.json"))
	if err != nil {
		t.Fatal(err)
	}
	pairs := pairsWithModel(t, library, "m_river")
	for i := 0; i < 11; i++ {
		addPreferredEvaluation(t, store, library, pairs[i%len(pairs)], fmt.Sprintf("reviewer_%d", i), "m_river")
	}
	summary := BuildSummary(library, store, defaultSummaryConfig())
	if summary.Status != "insufficient" {
		t.Fatalf("status = %q, want insufficient", summary.Status)
	}
	if summary.Leader != nil {
		t.Fatalf("leader = %+v, want nil below threshold", summary.Leader)
	}
	for _, model := range summary.Models {
		if model.WinRate != nil {
			t.Fatalf("model %s exposed a win rate below threshold", model.Alias)
		}
	}
	if summary.SampleSize != 11 || summary.RetainedTotal != 11 {
		t.Fatalf("sample=%d retained=%d", summary.SampleSize, summary.RetainedTotal)
	}
}

func TestSummaryProducesLeaderAtThreshold(t *testing.T) {
	library := loadTestLibrary(t)
	store, err := NewStore(filepath.Join(t.TempDir(), "evaluations.json"))
	if err != nil {
		t.Fatal(err)
	}
	pairs := pairsWithModel(t, library, "m_river")
	for i := 0; i < 12; i++ {
		addPreferredEvaluation(t, store, library, pairs[i%len(pairs)], fmt.Sprintf("reviewer_%d", i), "m_river")
	}
	summary := BuildSummary(library, store, defaultSummaryConfig())
	if summary.Status != "ready" {
		t.Fatalf("status = %q, summary = %+v", summary.Status, summary)
	}
	if summary.Leader == nil || summary.Leader.Alias != "匿名方案 03" {
		t.Fatalf("leader = %+v, want anonymous model 03", summary.Leader)
	}
	if summary.Leader.WinRate == nil || *summary.Leader.WinRate != 1 {
		t.Fatalf("leader win rate = %v, want 1", summary.Leader.WinRate)
	}
}
