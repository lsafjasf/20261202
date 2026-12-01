package store

import (
	"path/filepath"
	"testing"

	"meeting-agenda/internal/agenda"
)

func TestSaveGetListDeleteRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	a := &agenda.Agenda{
		Title: "测试议程", GoalID: "decision", GoalLabel: "方案决策评审",
		StartAt:   "2026-12-02T10:00",
		Attendees: []agenda.Attendee{{ID: "a1", Name: "张三"}},
		Items:     []agenda.Item{{ID: "it_1", Title: "开场", DurationMin: 5}},
		TotalMin:  5, PlannedMin: 60,
	}
	saved, err := st.Save(a)
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	if saved.ID == "" || saved.Version != 1 || saved.CreatedAt == "" {
		t.Fatalf("unexpected saved agenda: %+v", saved)
	}
	if _, err := filepath.Glob(filepath.Join(dir, "agendas", "*.json")); err != nil {
		t.Fatal(err)
	}

	// Second save with the same id upserts and bumps version.
	saved.Items = append(saved.Items, agenda.Item{ID: "it_2", Title: "资料", DurationMin: 10})
	saved2, err := st.Save(saved)
	if err != nil {
		t.Fatalf("second save: %v", err)
	}
	if saved2.Version != 2 {
		t.Fatalf("expected version 2, got %d", saved2.Version)
	}

	got, err := st.Get(saved.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.Items) != 2 {
		t.Fatalf("expected 2 items persisted, got %d", len(got.Items))
	}

	list, err := st.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].ItemCount != 2 {
		t.Fatalf("unexpected list: %+v", list)
	}

	if err := st.Delete(saved.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.Get(saved.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestInvalidIDRejected(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get("../etc/passwd"); err == nil {
		t.Fatal("expected path traversal id to be rejected")
	}
}
