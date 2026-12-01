package store_test

import (
	"path/filepath"
	"testing"

	"focusreview/internal/domain"
	"focusreview/internal/store"
)

func TestStoreRoundTripAndAtomicFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "store.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("Open missing file: %v", err)
	}
	sess := domain.FocusSession{
		ID: "FS-0001", WeekID: "2026-W49", Date: "2026-12-02",
		TaskID: "t1", TaskName: "任务", TaskVersion: "v1",
		PlannedMin: 60, ActualMin: 55,
		Interruptions: []domain.Interruption{{RawReason: "手机通知", ReasonKey: "phone_notify", Label: "手机消息通知", Count: 1}},
		RuleVersion:   "v2",
	}
	if err := st.AddSession(sess); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	rv := domain.WeeklyReview{ID: "WR-2026-W49", WeekID: "2026-W49", Conclusion: "结论", RuleVersion: "v2"}
	if err := st.UpsertReview(rv); err != nil {
		t.Fatalf("UpsertReview: %v", err)
	}

	// Reopen from disk.
	st2, err := store.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := st2.Sessions("2026-W49"); len(got) != 1 || got[0].Interruptions[0].RawReason != "手机通知" {
		t.Fatalf("session not persisted: %+v", got)
	}
	if _, ok := st2.GetReview("2026-W49"); !ok {
		t.Fatal("review not persisted")
	}

	// Upsert replaces same week.
	rv.Conclusion = "更新后的结论"
	if err := st2.UpsertReview(rv); err != nil {
		t.Fatalf("upsert replace: %v", err)
	}
	got, _ := st2.GetReview("2026-W49")
	if got.Conclusion != "更新后的结论" || len(st2.Reviews()) != 1 {
		t.Fatalf("upsert did not replace: %+v", got)
	}

	if err := st2.DeleteSession("FS-0001"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(st2.Sessions("")) != 0 {
		t.Fatal("session deletion failed")
	}
	if err := st2.DeleteSession("FS-0001"); err != store.ErrNotFound {
		t.Fatalf("second delete error = %v, want ErrNotFound", err)
	}
}
