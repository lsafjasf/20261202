package service

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"newsletter/internal/llm"
	"newsletter/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	oldNow := now
	now = func() time.Time { return time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = oldNow })

	path := filepath.Join(t.TempDir(), "data.json")
	svc, err := New(store.New(path), llm.New())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func TestGenerateStructureAndPositions(t *testing.T) {
	svc := newTestService(t)
	b, err := svc.Generate([]string{"a1", "a2", "a4", "a7"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(b.Sections) != 3 {
		t.Fatalf("栏目数 = %d, 期望 3", len(b.Sections))
	}
	if b.Sections[0].Topic != "后端技术" || b.Sections[0].Position != 1 {
		t.Fatalf("文章最多的主题应排在第一栏, 得到 %+v", b.Sections[0])
	}
	if len(b.Refs) != 4 {
		t.Fatalf("引用数 = %d, 期望 4", len(b.Refs))
	}
	first := b.Sections[0].ID
	for _, ref := range b.Refs {
		if ref.SectionID != first {
			continue
		}
		if !strings.Contains(ref.GeneratedTitle, "第1栏") {
			t.Fatalf("首栏引用标题应带第1栏标记: %q", ref.GeneratedTitle)
		}
		if !strings.Contains(ref.GeneratedSummary, "第1栏") {
			t.Fatalf("首栏引用摘要应带第1栏标记: %q", ref.GeneratedSummary)
		}
	}
	if !strings.Contains(b.Title, "2026-12-02") || !strings.Contains(b.Intro, "4 篇") {
		t.Fatalf("总标题/导语生成异常: title=%q intro=%q", b.Title, b.Intro)
	}
}

func TestLocksSurviveReorderAndRegenerate(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.Generate([]string{"a1", "a2", "a4", "a7"})

	// 锁定首栏第一篇的标题，以及简报总标题。
	firstSection := b.Sections[0].ID
	var firstRef string
	for _, ref := range b.Refs {
		if ref.SectionID == firstSection {
			firstRef = ref.ID
			break
		}
	}
	lockedTitle := "人工锁定的标题，不允许被覆盖"
	if _, err := svc.UpdateRef(firstRef, RefUpdate{
		Title:       &lockedTitle,
		TitleLocked: ptr(true),
	}); err != nil {
		t.Fatalf("UpdateRef: %v", err)
	}
	lockedBriefingTitle := "人工锁定的简报总标题"
	if _, err := svc.UpdateBriefing(BriefingUpdate{
		Title:       &lockedBriefingTitle,
		TitleLocked: ptr(true),
	}); err != nil {
		t.Fatalf("UpdateBriefing: %v", err)
	}

	// 栏目重排：首栏挪到最后。
	ordered := make([]string, len(b.Sections))
	for i, sec := range b.Sections {
		ordered[i] = sec.ID
	}
	ordered = append(ordered[1:], ordered[0])
	b, err := svc.ReorderSections(ordered)
	if err != nil {
		t.Fatalf("ReorderSections: %v", err)
	}

	moved := findRef(b, firstRef)
	if moved == nil {
		t.Fatal("重排后找不到原引用")
	}
	if moved.GeneratedTitle != lockedTitle {
		t.Fatalf("锁定标题被覆盖: %q", moved.GeneratedTitle)
	}
	lastPosition := len(b.Sections)
	wantMarker := "第" + strconv.Itoa(lastPosition) + "栏"
	if !strings.Contains(moved.GeneratedSummary, wantMarker) {
		t.Fatalf("未锁定摘要应按新位置更新为 %s, 得到 %q", wantMarker, moved.GeneratedSummary)
	}
	if b.Title != lockedBriefingTitle {
		t.Fatalf("锁定的简报总标题被覆盖: %q", b.Title)
	}

	// 手动重新生成：锁定内容依旧保留。
	b, err = svc.Regenerate()
	if err != nil {
		t.Fatalf("Regenerate: %v", err)
	}
	if findRef(b, firstRef).GeneratedTitle != lockedTitle || b.Title != lockedBriefingTitle {
		t.Fatal("重新生成后锁定内容丢失")
	}
}

func TestSameArticleInMultipleSections(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.Generate([]string{"a1", "a4"})
	backend := b.Sections[0].ID
	var other string
	for _, sec := range b.Sections {
		if sec.ID != backend {
			other = sec.ID
		}
	}

	// a1 已在后端栏目，再加入另一栏目：允许，且产生独立引用。
	b, err := svc.AddArticle(other, "a1")
	if err != nil {
		t.Fatalf("AddArticle: %v", err)
	}
	count := 0
	for _, ref := range b.Refs {
		if ref.ArticleID == "a1" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("同一文章应存在两个引用, 实际 %d", count)
	}

	// 重复加入同一栏目应冲突。
	if _, err := svc.AddArticle(other, "a1"); err != ErrConflict {
		t.Fatalf("重复引用期望 ErrConflict, 得到 %v", err)
	}

	// 锁定其中一个引用的标题，重排后只影响另一个未锁定引用。
	var otherRef string
	for _, ref := range b.Refs {
		if ref.ArticleID == "a1" && ref.SectionID == other {
			otherRef = ref.ID
		}
	}
	custom := "第二栏目里的人工标题"
	if _, err := svc.UpdateRef(otherRef, RefUpdate{Title: &custom, TitleLocked: ptr(true)}); err != nil {
		t.Fatalf("UpdateRef: %v", err)
	}
	ordered := []string{other, backend}
	b, err = svc.ReorderSections(ordered)
	if err != nil {
		t.Fatalf("ReorderSections: %v", err)
	}
	got := findRef(b, otherRef)
	if got.GeneratedTitle != custom {
		t.Fatalf("跨栏目引用的锁定标题被覆盖: %q", got.GeneratedTitle)
	}
}

func TestReorderRefsUpdatesPositions(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.Generate([]string{"a1", "a2", "a3"})
	sectionID := b.Sections[0].ID
	refs := []string{}
	for _, ref := range b.Refs {
		if ref.SectionID == sectionID {
			refs = append(refs, ref.ID)
		}
	}
	reversed := []string{refs[2], refs[1], refs[0]}
	b, err := svc.ReorderRefs(sectionID, reversed)
	if err != nil {
		t.Fatalf("ReorderRefs: %v", err)
	}
	for i, wantID := range reversed {
		ref := findRef(b, wantID)
		if ref.Position != i+1 {
			t.Fatalf("引用 %s 位置 = %d, 期望 %d", wantID, ref.Position, i+1)
		}
		want := "第1栏·" + strconv.Itoa(i+1)
		if !strings.Contains(ref.GeneratedTitle, want) {
			t.Fatalf("重排后未锁定标题应更新为 %s, 得到 %q", want, ref.GeneratedTitle)
		}
	}
}

func TestPersistAcrossReload(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.Generate([]string{"a1", "a4"})
	custom := "落盘后仍应存在的标题"
	refID := b.Refs[0].ID
	if _, err := svc.UpdateRef(refID, RefUpdate{Title: &custom, TitleLocked: ptr(true)}); err != nil {
		t.Fatalf("UpdateRef: %v", err)
	}

	reloaded, err := New(svc.store, llm.New())
	if err != nil {
		t.Fatalf("重新加载: %v", err)
	}
	got := findRef(reloaded.GetBriefing(), refID)
	if got == nil || got.GeneratedTitle != custom || !got.TitleLocked {
		t.Fatalf("持久化内容丢失: %+v", got)
	}
}

func ptr(v bool) *bool { return &v }
