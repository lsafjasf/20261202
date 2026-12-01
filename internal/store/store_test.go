package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"feedbackrewrite/internal/domain"
)

func TestFileStoreCreateGetReopenAndUpdate(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "nested", "feedback.json")

	st, err := OpenFile(path)
	if err != nil {
		t.Fatalf("open missing store: %v", err)
	}
	now := time.Now().UTC()
	feedback := domain.Feedback{
		ID:        "FB-1",
		Manager:   "赵磊",
		Title:     "测试反馈",
		RawText:   "原始内容",
		CreatedAt: now,
		UpdatedAt: now,
		Facts:     []domain.Fact{{ID: "F1", Content: "事实一", Anchors: []string{"锚点"}}},
		Branches:  []domain.Branch{{ID: "BR-1", Status: domain.BranchDraft, Versions: []domain.Version{}}},
		Events:    []domain.Event{{ID: "EV-1", At: now, Type: "feedback_created", Message: "创建"}},
	}
	if err := st.Create(feedback); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := st.Create(feedback); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate create should fail with ErrExists, got %v", err)
	}

	got, err := st.Get("FB-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != "测试反馈" || len(got.Facts) != 1 || len(got.Branches) != 1 {
		t.Fatalf("unexpected record: %+v", got)
	}

	updated, err := st.Update("FB-1", func(fb *domain.Feedback) error {
		fb.Title = "更新标题"
		fb.Branches[0].Status = domain.BranchCurrent
		return nil
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Title != "更新标题" || updated.Branches[0].Status != domain.BranchCurrent {
		t.Fatalf("update not applied: %+v", updated)
	}

	// 重新打开文件，验证原子写入的 JSON 可被新实例读取。
	reopened, err := OpenFile(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	list := reopened.List()
	if len(list) != 1 || list[0].Title != "更新标题" {
		t.Fatalf("reopened store mismatch: %+v", list)
	}
	if _, err := reopened.Get("FB-MISSING"); err != ErrNotFound {
		t.Fatalf("missing id should return ErrNotFound, got %v", err)
	}
}
