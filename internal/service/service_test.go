package service

import (
	"testing"

	"briefgen/internal/model"
	"briefgen/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store init: %v", err)
	}
	return New(st)
}

func (s *Service) materialByID(t *testing.T, id string) model.Material {
	t.Helper()
	mats, err := s.ListMaterials()
	if err != nil {
		t.Fatalf("list materials: %v", err)
	}
	for _, mat := range mats {
		if mat.ID == id {
			return mat
		}
	}
	t.Fatalf("material %s not found", id)
	return model.Material{}
}

func (s *Service) briefingByID(t *testing.T, id string) model.Briefing {
	t.Helper()
	b, err := s.GetBriefing(id)
	if err != nil {
		t.Fatalf("get briefing: %v", err)
	}
	return b
}

func TestCreateBriefingExcludesArchivedSources(t *testing.T) {
	svc := newTestService(t)

	b, err := svc.CreateBriefing(CreateBriefingInput{Keyword: "产品", Audience: "运营"})
	if err != nil {
		t.Fatalf("create briefing: %v", err)
	}
	for _, sug := range b.Suggestions {
		for _, ref := range sug.Sources {
			if ref.MaterialID == "mat_seed_4" {
				t.Fatalf("归档资料不得出现在建议来源中: %+v", ref)
			}
		}
	}
	if len(b.Suggestions) == 0 {
		t.Fatal("简报必须包含建议，核心流程应可操作")
	}
}

func TestPublishVersionMarksSuggestionsStale(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.CreateBriefing(CreateBriefingInput{Keyword: "产品", Audience: "运营"})

	if _, err := svc.PublishVersion("mat_seed_1", "v1.1", "更新路线"); err != nil {
		t.Fatalf("publish version: %v", err)
	}

	updated := svc.briefingByID(t, b.ID)
	staleCount := 0
	for _, sug := range updated.Suggestions {
		if sug.Stale {
			staleCount++
			if sug.StaleReason == "" {
				t.Fatal("过期建议必须包含原因")
			}
		}
	}
	if staleCount == 0 {
		t.Fatal("资料版本变化后应标记引用建议为过期")
	}
}

func TestSwitchVersionRecomputesAndDropsStale(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.CreateBriefing(CreateBriefingInput{Keyword: "产品", Audience: "运营"})

	mat := svc.materialByID(t, "mat_seed_1")
	if _, err := svc.PublishVersion(mat.ID, "v1.1", "更新路线"); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := svc.SwitchVersion(mat.ID, "v1.1"); err != nil {
		t.Fatalf("switch: %v", err)
	}

	updated := svc.briefingByID(t, b.ID)
	if updated.Generation != 2 {
		t.Fatalf("切换版本后应重算为第 2 代，实际 %d", updated.Generation)
	}
	for _, sug := range updated.Suggestions {
		if sug.Stale {
			t.Fatalf("重算后不应保留过期标记: %+v", sug)
		}
		for _, ref := range sug.Sources {
			if ref.MaterialID == mat.ID && ref.Version != "v1.1" {
				t.Fatalf("来源版本应更新为 v1.1，实际 %s", ref.Version)
			}
		}
	}
	if len(updated.History) != 1 {
		t.Fatalf("重算应保留上一代快照，实际 %d 代", len(updated.History))
	}
}

func TestRecomputeExcludesWithdrawnSource(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.CreateBriefing(CreateBriefingInput{Keyword: "产品", Audience: "运营"})

	if _, err := svc.SetStatus("mat_seed_1", model.MaterialWithdrawn); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	updated, err := svc.RecomputeBriefing(b.ID)
	if err != nil {
		t.Fatalf("recompute: %v", err)
	}
	for _, sug := range updated.Suggestions {
		for _, ref := range sug.Sources {
			if ref.MaterialID == "mat_seed_1" {
				t.Fatalf("撤回资料重算后必须被排除: %+v", ref)
			}
		}
	}
}

func TestMergeTaskTriggersRecompute(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.CreateBriefing(CreateBriefingInput{Keyword: "编辑", Audience: "主编"})

	var suggestionID string
	for _, sug := range b.Suggestions {
		if sug.Kind == model.SuggestionTitle {
			suggestionID = sug.ID
			break
		}
	}
	task, err := svc.CreateTask(b.ID, suggestionID)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if len(task.Sources) == 0 {
		t.Fatal("任务必须快照保留资料来源")
	}

	if _, err := svc.MergeTask(task.ID, "并入本周专题"); err != nil {
		t.Fatalf("merge task: %v", err)
	}
	updated := svc.briefingByID(t, b.ID)
	if updated.Generation != 2 {
		t.Fatalf("合并任务应触发重算，实际代数 %d", updated.Generation)
	}
	tasks, _ := svc.ListTasks()
	for _, item := range tasks {
		if item.ID == task.ID && item.Status != model.TaskMerged {
			t.Fatal("合并后任务状态应为 merged")
		}
	}
}

func TestMergeRecomputeExcludesArchived(t *testing.T) {
	svc := newTestService(t)
	b, _ := svc.CreateBriefing(CreateBriefingInput{Keyword: "产品", Audience: "运营"})

	var suggestionID string
	for _, sug := range b.Suggestions {
		if sug.Kind == model.SuggestionTitle {
			suggestionID = sug.ID
		}
	}
	task, _ := svc.CreateTask(b.ID, suggestionID)

	if _, err := svc.SetStatus("mat_seed_1", model.MaterialArchived); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if _, err := svc.MergeTask(task.ID, ""); err != nil {
		t.Fatalf("merge: %v", err)
	}

	updated := svc.briefingByID(t, b.ID)
	for _, sug := range updated.Suggestions {
		for _, ref := range sug.Sources {
			if ref.MaterialID == "mat_seed_1" {
				t.Fatalf("合并触发的重算必须排除已归档来源: %+v", ref)
			}
		}
	}
}
