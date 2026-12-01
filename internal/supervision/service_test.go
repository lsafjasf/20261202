package supervision

import (
	"path/filepath"
	"testing"

	"trainingsupervision/internal/model"
	"trainingsupervision/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := store.New(path)
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st)
	if err := svc.ResetSeed(); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestOwnerChangeTransfersOpenTasksAndKeepsHistory(t *testing.T) {
	svc := newTestService(t)
	studentID := "ST-001"

	task, err := svc.CreateTask(studentID, "王芳", "电话回访", "确认学习计划")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeOwner(studentID, "赵敏", "分工调整"); err != nil {
		t.Fatal(err)
	}

	st := svc.State()
	var got model.FollowUpTask
	for _, tk := range st.Tasks {
		if tk.ID == task.ID {
			got = tk
		}
	}
	if got.Owner != "赵敏" {
		t.Fatalf("未完成任务应转移给赵敏，实际 %s", got.Owner)
	}
	if got.Status != model.TaskOpen {
		t.Fatal("任务应仍为未完成状态")
	}
	hasCreate, hasTransfer := false, false
	for _, ev := range got.History {
		if ev.Action == "create" {
			hasCreate = true
		}
		if ev.Action == "transfer" && ev.From == "王芳" && ev.To == "赵敏" {
			hasTransfer = true
		}
	}
	if !hasCreate || !hasTransfer {
		t.Fatalf("任务历史必须保留创建与转移记录: %+v", got.History)
	}

	var changed model.Student
	for _, stu := range st.Students {
		if stu.ID == studentID {
			changed = stu
		}
	}
	if changed.Owner != "赵敏" {
		t.Fatalf("学员负责人应更新，实际 %s", changed.Owner)
	}
	if len(st.OwnerChanges) != 1 {
		t.Fatalf("应保留一条负责人变更记录，实际 %d", len(st.OwnerChanges))
	}
}

func TestCourseVersionChangeRecomputes(t *testing.T) {
	svc := newTestService(t)
	newStages := []model.Stage{
		{ID: "S1", Name: "语法基础", Order: 1, Weight: 1, DueDays: 7},
		{ID: "S5", Name: "微服务进阶", Order: 2, Weight: 2, DueDays: 25},
	}
	if err := svc.ReplaceCourseVersion("C-GO101", 2, newStages); err != nil {
		t.Fatal(err)
	}
	st := svc.State()
	if st.Courses[0].Version != 2 {
		t.Fatal("课程版本应更新为 2")
	}
	for _, stu := range st.Students {
		if _, ok := stu.StageProgress["S2"]; ok {
			t.Fatalf("学员 %s 的旧阶段进度应被清理", stu.ID)
		}
		if len(stu.RecomputeLog) == 0 {
			t.Fatalf("学员 %s 应产生重新计算记录", stu.ID)
		}
	}
}

func TestSearchAndExport(t *testing.T) {
	svc := newTestService(t)
	lagging := svc.Search("", model.StatusLagging)
	if len(lagging) == 0 {
		t.Fatal("mock 数据中应存在滞后学员")
	}
	data, err := svc.ExportProgress("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("导出 CSV 不应为空")
	}
}
