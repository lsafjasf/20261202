package factcheck

import (
	"context"
	"path/filepath"
	"testing"
)

const shortText = "星澜科技于2026年12月2日发布星澜 X1 智能眼镜，售价为2499元。"

func TestEvidenceConflictInvalidatesConfirmation(t *testing.T) {
	store := newTestStore(t)
	view, err := store.Create(context.Background(), "星澜发布", shortText, "林知夏")
	if err != nil {
		t.Fatal(err)
	}
	number := firstFactByCategory(t, view.Facts, CategoryNumber)
	if number.Value != "2499元" {
		t.Fatalf("expected 2499元, got %q", number.Value)
	}
	view, err = store.AddSource(view.ID, number.ID, SourceInput{
		Name: "公司新闻室", Kind: "official", Claim: "2499元", Quote: "起售价 2499 元",
	}, "林知夏")
	if err != nil {
		t.Fatal(err)
	}
	number = mustFact(t, view.Facts, number.ID)
	if number.Conflict || number.Status != StatusUnverified {
		t.Fatalf("expected clean unverified fact, got status=%s conflict=%v", number.Status, number.Conflict)
	}
	view, err = store.Confirm(view.ID, number.ID, "林知夏", "与官方通稿一致")
	if err != nil {
		t.Fatal(err)
	}
	number = mustFact(t, view.Facts, number.ID)
	if number.Status != StatusConfirmed || number.Confirmation == nil {
		t.Fatalf("expected confirmed fact, got %+v", number)
	}
	confirmedAt := number.Confirmation.At

	view, err = store.AddSource(view.ID, number.ID, SourceInput{
		Name: "行业媒体", Kind: "media", Claim: "2299元", Quote: "渠道页面显示 2299 元",
	}, "林知夏")
	if err != nil {
		t.Fatal(err)
	}
	number = mustFact(t, view.Facts, number.ID)
	if !number.Conflict || number.ConflictCount != 2 {
		t.Fatalf("expected two evidence groups, got conflict=%v count=%d", number.Conflict, number.ConflictCount)
	}
	if number.Status != StatusInvalidated {
		t.Fatalf("expected invalidated fact, got %s", number.Status)
	}
	if number.Confirmation == nil || !number.Confirmation.At.Equal(confirmedAt) {
		t.Fatalf("confirmation metadata was not retained: %+v", number.Confirmation)
	}
	if number.InvalidatedAt == nil || number.Level != LevelHigh {
		t.Fatalf("expected invalidation time and high risk, got %+v", number)
	}
	if len(number.Evidence) != 2 {
		t.Fatalf("expected merged evidence groups, got %+v", number.Evidence)
	}
	mediaSource := number.Sources[1]

	view, err = store.UpdateSource(view.ID, number.ID, mediaSource.ID, SourceInput{
		Name: "行业媒体", Kind: "media", Claim: "2499元", Quote: "更新后的渠道稿件确认 2499 元",
	}, "林知夏")
	if err != nil {
		t.Fatal(err)
	}
	number = mustFact(t, view.Facts, number.ID)
	if number.Conflict || len(number.Evidence) != 1 || number.Evidence[0].SourceCount != 2 {
		t.Fatalf("expected merged single evidence group, got %+v", number.Evidence)
	}
	if number.Status != StatusInvalidated {
		t.Fatalf("evidence update should keep confirmation invalidated, got %s", number.Status)
	}
	if number.Level != LevelMedium {
		t.Fatalf("expected recalculated medium risk, got %s", number.Level)
	}
	if number.Confirmation == nil || !number.Confirmation.At.Equal(confirmedAt) {
		t.Fatalf("confirmation metadata was lost after quote update: %+v", number.Confirmation)
	}
	updatedSource := mustSource(t, number, mediaSource.ID)
	if updatedSource.Version != 2 || len(updatedSource.Revisions) != 1 {
		t.Fatalf("expected source revision history, got %+v", updatedSource)
	}

	view, err = store.Confirm(view.ID, number.ID, "周主编", "冲突已消除，复核通过")
	if err != nil {
		t.Fatal(err)
	}
	number = mustFact(t, view.Facts, number.ID)
	if number.Status != StatusConfirmed || number.Confirmation.By != "周主编" {
		t.Fatalf("expected new confirmation, got %+v", number)
	}
	if len(number.History) < 5 {
		t.Fatalf("expected audit history, got %+v", number.History)
	}
}

func TestConflictWithoutConfirmationRemainsUnverified(t *testing.T) {
	store := newTestStore(t)
	view, err := store.Create(context.Background(), "冲突测试", shortText, "林知夏")
	if err != nil {
		t.Fatal(err)
	}
	number := firstFactByCategory(t, view.Facts, CategoryNumber)
	view, err = store.AddSource(view.ID, number.ID, SourceInput{Name: "官方", Kind: "official", Claim: "2499元"}, "林知夏")
	if err != nil {
		t.Fatal(err)
	}
	view, err = store.AddSource(view.ID, number.ID, SourceInput{Name: "媒体", Kind: "media", Claim: "2299元"}, "林知夏")
	if err != nil {
		t.Fatal(err)
	}
	number = mustFact(t, view.Facts, number.ID)
	if number.Status != StatusUnverified || !number.Conflict {
		t.Fatalf("expected unverified conflicting fact, got status=%s conflict=%v", number.Status, number.Conflict)
	}
	if _, err := store.Confirm(view.ID, number.ID, "林知夏", ""); err != ErrConflict {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "releases.json"), NewLocalMock())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func firstFactByCategory(t *testing.T, facts []Fact, category string) Fact {
	t.Helper()
	for _, fact := range facts {
		if fact.Category == category {
			return fact
		}
	}
	t.Fatalf("no fact with category %s in %+v", category, facts)
	return Fact{}
}

func mustFact(t *testing.T, facts []Fact, id string) Fact {
	t.Helper()
	for _, fact := range facts {
		if fact.ID == id {
			return fact
		}
	}
	t.Fatalf("fact %s not found", id)
	return Fact{}
}

func mustSource(t *testing.T, fact Fact, id string) Source {
	t.Helper()
	for _, source := range fact.Sources {
		if source.ID == id {
			return source
		}
	}
	t.Fatalf("source %s not found", id)
	return Source{}
}
