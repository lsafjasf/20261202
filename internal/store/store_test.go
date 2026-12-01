package store

import (
	"os"
	"path/filepath"
	"testing"

	"weeklyreport/internal/model"
)

func TestSeedAndReload(t *testing.T) {
	dir := t.TempDir()

	first, err := New(dir)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	if len(first.ListTasks()) == 0 || len(first.ListMeetings()) == 0 || len(first.ListRisks()) == 0 {
		t.Fatal("first open must seed demo data")
	}

	_, regressed, err := first.UpdateTaskStatus("task-1", model.StatusInProgress, "2026-12-02T12:00:00Z")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !regressed {
		t.Fatal("done -> in_progress must be recorded as a regression")
	}

	report, err := first.CreateReport(model.Report{
		Title: "持久化报告", WeekStart: "2026-11-30", WeekEnd: "2026-12-06",
		Status: model.ReportDraft, Sections: map[string]model.Section{
			model.SectionPlans: {Key: model.SectionPlans, Locked: true},
		},
	})
	if err != nil {
		t.Fatalf("create report: %v", err)
	}

	// Reopen the same directory: JSON files are the source of truth.
	second, err := New(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reloaded, ok := second.GetReport(report.ID)
	if !ok {
		t.Fatal("report did not survive reload")
	}
	if reloaded.Title != "持久化报告" || !reloaded.Sections[model.SectionPlans].Locked {
		t.Fatalf("reloaded report mismatch: %+v", reloaded)
	}
	reloadedTask, ok := second.GetTask("task-1")
	if !ok || reloadedTask.Status != model.StatusInProgress {
		t.Fatalf("reloaded task mismatch: %+v", reloadedTask)
	}
	lastEvent := reloadedTask.History[len(reloadedTask.History)-1]
	if !lastEvent.Regressed {
		t.Fatal("regression history must persist")
	}

	// New entities continue numbering after reload (no ID collisions).
	created, err := second.CreateTask(model.Task{Title: "新任务"}, "2026-12-02T13:00:00Z")
	if err != nil {
		t.Fatalf("create after reload: %v", err)
	}
	if created.ID == "task-1" {
		t.Fatalf("ID sequence must continue, got %s", created.ID)
	}

	for _, name := range []string{tasksFile, meetingsFile, risksFile, reportsFile} {
		if !fileExists(filepath.Join(dir, name)) {
			t.Fatalf("missing data file %s", name)
		}
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
