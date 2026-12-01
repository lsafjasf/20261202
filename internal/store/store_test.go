package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"iterationplanner/internal/model"
)

func writeSeed(t *testing.T, dir string) {
	t.Helper()
	tasks := []model.Task{
		{ID: "T1", Estimate: 1, Priority: 1},
		{ID: "T2", Estimate: 1, Priority: 2, DependsOn: []string{"T1"}},
		{ID: "T3", Estimate: 1, Priority: 3, DependsOn: []string{"T2"}},
	}
	members := []model.Member{{MemberID: "M1", Name: "a", Capacity: 5}}
	plan := model.Plan{IterationID: "I1", ManualTaskIDs: []string{}, SavedTaskIDs: []string{}}
	mustWrite(t, filepath.Join(dir, "tasks.json"), tasks)
	mustWrite(t, filepath.Join(dir, "capacity.json"), members)
	mustWrite(t, filepath.Join(dir, "plan.json"), plan)
}

func mustWrite(t *testing.T, path string, v any) {
	t.Helper()
	if err := writeJSONAtomic(path, v); err != nil {
		t.Fatalf("写种子数据失败: %v", err)
	}
}

func TestUpdateDependenciesRejectsCycleAndPersists(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir)
	s, err := New(dir)
	if err != nil {
		t.Fatalf("初始化失败: %v", err)
	}

	// T1 -> T3 -> T2 -> T1 构成环，必须拒绝。
	err = s.UpdateTaskDependencies("T1", []string{"T3"})
	if err == nil || !strings.Contains(err.Error(), "循环依赖") {
		t.Fatalf("应拒绝循环依赖, got %v", err)
	}

	// T3 原本依赖 T2，改为只依赖 T1：T1 无依赖，DAG 无环。
	if err := s.UpdateTaskDependencies("T3", []string{"T1"}); err != nil {
		t.Fatalf("合法依赖应被接受: %v", err)
	}

	// 持久化校验：重新加载应读到新依赖。
	reloaded, err := New(dir)
	if err != nil {
		t.Fatalf("重新加载失败: %v", err)
	}
	tasks, _, _ := reloaded.Snapshot()
	var t1 model.Task
	for _, task := range tasks {
		if task.ID == "T3" {
			t1 = task
		}
	}
	if len(t1.DependsOn) != 1 || t1.DependsOn[0] != "T1" {
		t.Fatalf("依赖未持久化, got %v", t1.DependsOn)
	}
}

func TestCapacityAndSavePlanPersisted(t *testing.T) {
	dir := t.TempDir()
	writeSeed(t, dir)
	s, err := New(dir)
	if err != nil {
		t.Fatalf("初始化失败: %v", err)
	}

	if err := s.UpdateMemberCapacity("M1", 9); err != nil {
		t.Fatalf("更新容量失败: %v", err)
	}
	if got := s.TotalCapacity(); got != 9 {
		t.Fatalf("总容量应为 9, got %d", got)
	}

	saved, err := s.SavePlan([]string{"T1", "T2"})
	if err != nil {
		t.Fatalf("保存计划失败: %v", err)
	}
	if saved.UpdatedAt == "" {
		t.Fatal("保存后应记录更新时间")
	}

	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatalf("读取计划文件失败: %v", err)
	}
	if !strings.Contains(string(data), "T1") || !strings.Contains(string(data), "T2") {
		t.Fatalf("计划文件未包含保存的任务: %s", data)
	}
}
