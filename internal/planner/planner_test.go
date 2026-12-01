package planner

import (
	"testing"

	"iterationplanner/internal/model"
)

func sampleTasks() []model.Task {
	return []model.Task{
		{ID: "T1", Title: "t1", Estimate: 3, Priority: 1, DependsOn: nil},
		{ID: "T2", Title: "t2", Estimate: 5, Priority: 2, DependsOn: []string{"T1"}},
		{ID: "T3", Title: "t3", Estimate: 3, Priority: 2, DependsOn: []string{"T1"}},
		{ID: "T4", Title: "t4", Estimate: 5, Priority: 3, DependsOn: []string{"T3"}},
		{ID: "T5", Title: "t5", Estimate: 4, Priority: 5, DependsOn: nil},
	}
}

func membersWith(capacities ...int) []model.Member {
	out := make([]model.Member, 0, len(capacities))
	for i, c := range capacities {
		out = append(out, model.Member{MemberID: string(rune('A' + i)), Capacity: c})
	}
	return out
}

func findItem(t *testing.T, view model.PlanView, id string) model.PlanItem {
	for _, item := range view.Items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("任务 %s 不存在", id)
	return model.PlanItem{}
}

func TestSuggestionFitsCapacityWithDependencies(t *testing.T) {
	// 容量 8：贪心 T1(3) 后，同级 T2(5) 恰好占满；T3(3) 因剩余 2 人天被拒。
	view := Build(sampleTasks(), membersWith(8), model.Plan{})

	if view.Overloaded {
		t.Fatalf("不应超载: %+v", view)
	}
	if !findItem(t, view, "T1").InScope {
		t.Error("T1 应被建议纳入")
	}
	if !findItem(t, view, "T2").InScope {
		t.Fatal("T1(3)+T2(5)=8 应恰好占满容量")
	}
	if findItem(t, view, "T3").InScope {
		t.Error("容量已满，T3 不应纳入")
	}
	if got := findItem(t, view, "T2").Reason; got == "" {
		t.Error("未纳入任务应给出理由")
	}
}

func TestManualTasksRetainedAndOverloadRiskMarked(t *testing.T) {
	// 人工保留 T5(4) 与 T4(5)，合计 9 人天，容量 8，人工项本身即超载 1 人天。
	// 贪心在超载起点上不会再纳入建议项，超载风险只能来自人工保留。
	plan := model.Plan{ManualTaskIDs: []string{"T4", "T5"}}
	view := Build(sampleTasks(), membersWith(8), plan)

	if !view.Overloaded || view.OverloadBy != 1 {
		t.Fatalf("应超载 1 人天, got overloaded=%v by=%d", view.Overloaded, view.OverloadBy)
	}
	for _, id := range []string{"T4", "T5"} {
		item := findItem(t, view, id)
		if !item.Manual || !item.InScope {
			t.Fatalf("%s 必须作为人工项保留在范围内", id)
		}
		var hasOverload bool
		for _, risk := range item.Risks {
			if risk.Type == RiskOverload {
				hasOverload = true
			}
		}
		if !hasOverload {
			t.Fatalf("%s 必须显示超载风险来源, got %+v", id, item.Risks)
		}
	}
}

func TestCapacityShrinkRecomputesButKeepsManual(t *testing.T) {
	plan := model.Plan{ManualTaskIDs: []string{"T5"}}

	big := Build(sampleTasks(), membersWith(20), plan)
	if !findItem(t, big, "T1").InScope || !findItem(t, big, "T5").InScope {
		t.Fatal("容量充足时 T1 与人工项 T5 都应在范围内")
	}

	small := Build(sampleTasks(), membersWith(3), plan)
	if !findItem(t, small, "T5").InScope {
		t.Fatal("容量缩小后人工确认范围必须保留")
	}
	if findItem(t, small, "T1").InScope {
		t.Fatal("容量仅够人工项 T5（4 人天已超载），建议项应被重算剔除")
	}
	if !small.Overloaded {
		t.Fatal("人工项 4 人天 > 容量 3 人天，应标记超载")
	}
}

func TestDependencyChangeProducesMissingDependencyRisk(t *testing.T) {
	tasks := sampleTasks()
	// 新增低优先级任务 T6，人工保留 T6；其依赖 T5 因容量不足无法纳入。
	tasks = append(tasks, model.Task{
		ID: "T6", Title: "t6", Estimate: 2, Priority: 6, DependsOn: []string{"T5"},
	})
	plan := model.Plan{ManualTaskIDs: []string{"T6"}}

	view := Build(tasks, membersWith(3), plan)
	t6 := findItem(t, view, "T6")
	var hasMissing bool
	for _, risk := range t6.Risks {
		if risk.Type == RiskMissingDep {
			hasMissing = true
		}
	}
	if !hasMissing {
		t.Fatalf("依赖无法满足时人工保留项必须显示依赖缺失风险来源, got %+v", t6.Risks)
	}
}
