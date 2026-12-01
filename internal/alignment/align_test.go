package alignment

import (
	"testing"

	"reqbreak/internal/mockmodel"
	"reqbreak/internal/model"
)

func seedWorkspace(t *testing.T, raw string) *model.Workspace {
	t.Helper()
	items := mockmodel.Parse(raw)
	ws := &model.Workspace{}
	ws.Requirement = model.Requirement{Version: 1, RawText: raw, Items: items}
	ws.Tasks = mockmodel.GenerateTasks(items, raw, &ws.Seq)
	return ws
}

func findTaskByID(ws *model.Workspace, id string) *model.Task {
	for i := range ws.Tasks {
		if ws.Tasks[i].ID == id {
			return &ws.Tasks[i]
		}
	}
	return nil
}

func TestDoneTaskNotSilentlyOverwritten(t *testing.T) {
	ws := seedWorkspace(t, "1. 用户可以在订单列表页导出 CSV 报表")
	task := findTaskByID(ws, ws.Tasks[0].ID)
	task.Status = model.StatusDone
	task.Owner = "张三"

	report := Revise(ws, "1. 用户可以在订单列表页导出 CSV 报表！")
	if len(report.Conflicts) == 0 {
		t.Fatal("已完成任务的内容变化应产生冲突")
	}
	updated := findTaskByID(ws, task.ID)
	if updated.Status != model.StatusDone || updated.Owner != "张三" {
		t.Fatal("已完成任务的状态和负责人不能被静默修改")
	}
	if updated.Title != task.Title {
		t.Fatal("已完成任务标题必须保留，等待冲突处理")
	}
}

func TestSplitKeepsOwnerAndProgress(t *testing.T) {
	ws := seedWorkspace(t, "1. 管理员可以禁用账号，操作需要二次确认")
	dev := findTaskByID(ws, ws.Tasks[0].ID)
	dev.Owner = "李四"
	dev.Status = model.StatusInProgress

	report := Revise(ws, "1. 管理员可以禁用账号\n2. 管理员禁用账号操作需要二次确认")
	if len(report.Split) != 1 {
		t.Fatalf("应识别 1 次拆分，实际 %v", report.Split)
	}
	var activeDevs []model.Task
	for _, task := range ws.Tasks {
		if task.Type == model.TypeDev && task.Lifecycle == model.LifecycleActive {
			activeDevs = append(activeDevs, task)
		}
	}
	if len(activeDevs) != 2 {
		t.Fatalf("拆分后应有 2 个活跃开发任务，实际 %d", len(activeDevs))
	}
	for _, task := range activeDevs {
		if task.Owner != "李四" {
			t.Fatalf("拆分后的任务应继承负责人，实际 %q", task.Owner)
		}
		if task.Status != model.StatusInProgress {
			t.Fatalf("拆分后的任务应继承进行中进度，实际 %q", task.Status)
		}
		if len(task.Lineage) == 0 {
			t.Fatal("拆分后的任务应记录血缘")
		}
	}
	parent := findTaskByID(ws, dev.ID)
	if parent.Lifecycle != model.LifecycleSuperseded {
		t.Fatal("父条目任务应标记为 superseded")
	}
}

func TestMergeDetectedAndInherits(t *testing.T) {
	ws := seedWorkspace(t, "1. 管理员可以禁用账号\n2. 管理员禁用账号操作需要二次确认")
	for i := range ws.Tasks {
		if ws.Tasks[i].Type == model.TypeDev {
			ws.Tasks[i].Owner = "王五"
		}
	}
	report := Revise(ws, "1. 管理员可以禁用账号且操作需要二次确认")
	if len(report.Merged) != 1 {
		t.Fatalf("应识别 1 次合并，实际 %v", report.Merged)
	}
	var found bool
	for _, task := range ws.Tasks {
		if task.Lifecycle == model.LifecycleActive && task.Type == model.TypeDev {
			found = true
			if task.Owner != "王五" {
				t.Fatalf("合并后的任务应继承负责人，实际 %q", task.Owner)
			}
			if len(task.Lineage) < 2 {
				t.Fatalf("合并后血缘应包含两个父条目，实际 %v", task.Lineage)
			}
		}
	}
	if !found {
		t.Fatal("缺少合并后的活跃任务")
	}
}

func TestConfirmedCriteriaSurvivesRevision(t *testing.T) {
	ws := seedWorkspace(t, "1. 登录页面支持手机号验证码登录")
	dev := findTaskByID(ws, ws.Tasks[0].ID)
	dev.Criteria[0].Confirmed = true

	Revise(ws, "1. 登录页面支持手机号验证码登录。")
	updated := findTaskByID(ws, dev.ID)
	if updated == nil || !updated.Criteria[0].Confirmed {
		t.Fatal("已确认的验收条件在修订后必须保留")
	}
}

func TestManualMergePreservesProgress(t *testing.T) {
	ws := seedWorkspace(t, "1. 条目甲\n2. 条目乙")
	ids := []string{ws.Tasks[0].ID, ws.Tasks[3].ID}
	first := findTaskByID(ws, ws.Tasks[0].ID)
	first.Owner = "赵六"
	first.Status = model.StatusDone
	second := findTaskByID(ws, ws.Tasks[3].ID)
	second.Status = model.StatusDone

	survivor, err := MergeTasks(ws, ids, "合并任务")
	if err != nil {
		t.Fatal(err)
	}
	if survivor.Status != model.StatusDone || survivor.Owner != "赵六" {
		t.Fatal("手动合并应保留负责人与完成进度")
	}
	if !findTaskByID(ws, ids[1]).Deleted {
		t.Fatal("被并入的任务应软删除")
	}
}
