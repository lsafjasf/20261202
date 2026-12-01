package main

import (
	"path/filepath"
	"testing"
)

func TestReviewLifecyclePersistsAndUndoRemovesTasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.json")
	app, err := NewApp(path)
	if err != nil {
		t.Fatal(err)
	}
	reviewID := app.data.Reviews[0].ID

	if _, err := app.ApplyAction(reviewID, ReviewActionRequest{
		Type: "exclude", ChapterKey: "modeling", Reason: "本期不交付",
	}); err != nil {
		t.Fatal(err)
	}
	result, err := app.ApplyAction(reviewID, ReviewActionRequest{Type: "confirm"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Comparison.Review.Status != "confirmed" {
		t.Fatalf("expected confirmed, got %s", result.Comparison.Review.Status)
	}
	result, err = app.ApplyAction(reviewID, ReviewActionRequest{Type: "generate_tasks"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Comparison.Tasks) != 6 {
		t.Fatalf("expected 6 tasks, got %d", len(result.Comparison.Tasks))
	}
	if result.Comparison.ImpactSummary.ExcludedChapters != 1 {
		t.Fatalf("exclusion not reflected in summary: %+v", result.Comparison.ImpactSummary)
	}

	reloaded, err := NewApp(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err = reloaded.ApplyAction(reviewID, ReviewActionRequest{Type: "undo"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Comparison.Review.Status != "confirmed" || len(result.Comparison.Tasks) != 0 {
		t.Fatalf("undo did not restore task state: status=%s tasks=%d",
			result.Comparison.Review.Status, len(result.Comparison.Tasks))
	}
}

func TestTaskStatusUpdateIsPersisted(t *testing.T) {
	app, err := NewApp(filepath.Join(t.TempDir(), "app.json"))
	if err != nil {
		t.Fatal(err)
	}
	reviewID := app.data.Reviews[0].ID
	if _, err := app.ApplyAction(reviewID, ReviewActionRequest{Type: "confirm"}); err != nil {
		t.Fatal(err)
	}
	result, err := app.ApplyAction(reviewID, ReviewActionRequest{Type: "generate_tasks"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := result.Comparison.Tasks[0].ID
	result, err = app.UpdateTaskStatus(taskID, "doing")
	if err != nil {
		t.Fatal(err)
	}
	if result.Comparison.Tasks[0].Status != "doing" {
		t.Fatalf("expected doing, got %s", result.Comparison.Tasks[0].Status)
	}
}

func TestCannotExcludeAfterConfirm(t *testing.T) {
	app, err := NewApp(filepath.Join(t.TempDir(), "app.json"))
	if err != nil {
		t.Fatal(err)
	}
	reviewID := app.data.Reviews[0].ID
	if _, err := app.ApplyAction(reviewID, ReviewActionRequest{Type: "confirm"}); err != nil {
		t.Fatal(err)
	}
	_, err = app.ApplyAction(reviewID, ReviewActionRequest{Type: "exclude", ChapterKey: "modeling"})
	if err == nil {
		t.Fatal("expected conflict when excluding a confirmed scope")
	}
}
