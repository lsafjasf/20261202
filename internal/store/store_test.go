package store

import (
	"path/filepath"
	"testing"

	"proofread/internal/proofread"
)

func TestActionsPersistAcrossReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	model := proofread.NewLocalMockModel()
	st, err := Open(path, model)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	report := st.Report()
	if len(report.Issues) == 0 {
		t.Fatal("expected seeded issues")
	}

	var target proofread.Issue
	for _, issue := range report.Issues {
		if len(issue.Rules) > 1 {
			target = issue
			break
		}
	}
	if target.ID == "" {
		t.Fatal("expected a merged issue")
	}

	updated, err := st.Action(target.ID, "accept", "")
	if err != nil {
		t.Fatalf("accept issue: %v", err)
	}
	if updated.Status != proofread.StatusAccepted {
		t.Fatalf("status = %s, want accepted", updated.Status)
	}
	if len(updated.History) < 2 || updated.History[len(updated.History)-1].Action != "accept" {
		t.Fatalf("accept history missing: %+v", updated.History)
	}

	updated, err = st.Action(target.ID, "note", "与编辑确认后再统一术语")
	if err != nil {
		t.Fatalf("note issue: %v", err)
	}
	if updated.Note != "与编辑确认后再统一术语" {
		t.Fatalf("note = %q", updated.Note)
	}
	if updated.History[len(updated.History)-1].Action != "note" {
		t.Fatalf("note history missing: %+v", updated.History)
	}

	reloaded, err := Open(path, model)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	reloadedIssue := findIssue(t, reloaded.Report().Issues, target.ID)
	if reloadedIssue.Status != proofread.StatusAccepted || reloadedIssue.Note != "与编辑确认后再统一术语" {
		t.Fatalf("author state was not persisted: %+v", reloadedIssue)
	}
	if countAction(reloadedIssue.History, "accept") != 1 || countAction(reloadedIssue.History, "note") != 1 {
		t.Fatalf("history was not persisted: %+v", reloadedIssue.History)
	}

	rechecked, err := reloaded.Check(reloaded.Document().Text)
	if err != nil {
		t.Fatalf("recheck: %v", err)
	}
	recheckedIssue := findIssue(t, rechecked.Issues, target.ID)
	if recheckedIssue.Status != proofread.StatusAccepted || recheckedIssue.Note != "与编辑确认后再统一术语" {
		t.Fatalf("author state was not preserved across check: %+v", recheckedIssue)
	}
	if countAction(recheckedIssue.History, "accept") != 1 {
		t.Fatalf("author history was reset by check: %+v", recheckedIssue.History)
	}
}

func TestResetRestoresSeed(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "store.json"), proofread.NewLocalMockModel())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	first := st.Report()
	if len(first.Issues) == 0 {
		t.Fatal("expected seeded issues")
	}
	if _, err := st.Action(first.Issues[0].ID, "ignore", ""); err != nil {
		t.Fatalf("ignore: %v", err)
	}
	reset, err := st.Reset()
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if reset.Stats.Ignored != 0 || reset.Stats.Open != reset.Stats.Total {
		t.Fatalf("reset did not restore statuses: %+v", reset.Stats)
	}
	if reset.Document.Version != 1 {
		t.Fatalf("reset version = %d, want 1", reset.Document.Version)
	}
}

func findIssue(t *testing.T, issues []proofread.Issue, id string) proofread.Issue {
	t.Helper()
	for _, issue := range issues {
		if issue.ID == id {
			return issue
		}
	}
	t.Fatalf("issue %s not found", id)
	return proofread.Issue{}
}

func countAction(history []proofread.HistoryEvent, action string) int {
	count := 0
	for _, event := range history {
		if event.Action == action {
			count++
		}
	}
	return count
}
