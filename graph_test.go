package main

import (
	"testing"
)

func testGraph() Graph {
	return Graph{
		Tasks: []Task{
			{ID: "a", Code: "T01", Title: "需求", Stage: "需求"},
			{ID: "b", Code: "T02", Title: "设计", Stage: "设计"},
			{ID: "c", Code: "T03", Title: "开发", Stage: "开发"},
		},
		Dependencies: []Dependency{
			{ID: "e1", From: "a", To: "b", Type: DependencyArtifact, Label: "PRD"},
			{ID: "e2", From: "b", To: "c", Type: DependencyFinishToStart, Label: "完成"},
		},
	}
}

func TestFindCycle(t *testing.T) {
	graph := testGraph()
	graph.Dependencies = append(graph.Dependencies, Dependency{
		ID: "e3", From: "c", To: "a", Type: DependencyReview, Label: "回环",
	})
	tasks, edges := FindCycle(graph)
	if len(tasks) != 4 || tasks[0] != "a" || tasks[len(tasks)-1] != "a" {
		t.Fatalf("unexpected cycle tasks: %#v", tasks)
	}
	if len(edges) != 3 {
		t.Fatalf("unexpected cycle edges: %#v", edges)
	}
}

func TestValidateSaveBlockers(t *testing.T) {
	base := testGraph()
	cyclic := CloneGraph(base)
	cyclic.Dependencies = append(cyclic.Dependencies, Dependency{
		ID: "e3", From: "c", To: "a", Type: DependencySoft, Label: "回环",
	})
	blockers := validateSaveBlockers(base, cyclic)
	if len(blockers) != 1 || blockers[0].Type != "cycle" {
		t.Fatalf("expected cycle blocker, got %#v", blockers)
	}
	if got := blockers[0].Cycle; len(got) != 4 || got[0] != "T01" {
		t.Fatalf("unexpected cycle codes: %#v", got)
	}

	replaced := CloneGraph(base)
	replaced.Tasks[1].Title = "替换后的设计任务"
	blockers = validateSaveBlockers(base, replaced)
	if len(blockers) != 1 || blockers[0].Type != "task_replacement" {
		t.Fatalf("expected replacement blocker, got %#v", blockers)
	}
	if len(blockers[0].ChangedTasks) != 1 {
		t.Fatalf("expected one changed task, got %#v", blockers[0].ChangedTasks)
	}
}

func TestBuildDiffTracksDependencyTypeChange(t *testing.T) {
	base := testGraph()
	next := CloneGraph(base)
	next.Dependencies[0].Type = DependencyReview
	next.Dependencies[0].Label = "评审通过"
	next.Dependencies = next.Dependencies[:1]
	diff := BuildDiff(base, next, "v1", "工作区")
	if len(diff.DependenciesChanged) != 1 {
		t.Fatalf("expected one changed dependency, got %#v", diff.DependenciesChanged)
	}
	if len(diff.DependenciesRemoved) != 1 {
		t.Fatalf("expected one removed dependency, got %#v", diff.DependenciesRemoved)
	}
}

func TestMockExtractorBuildsLayeredGraph(t *testing.T) {
	extractor := NewMockExtractor()
	graph, _, _ := extractor.Extract(SourceInput{
		Requirement: "验证依赖提取功能",
		TaskList: `[需求] 梳理目标 | 产品 | 输出验收标准
[设计] 定义接口 | 架构 | 输出接口契约
[开发] 实现服务 | 后端 | 完成依赖解析
[测试] 验证循环场景 | QA | 覆盖阻断流程`,
		Documents: "需求.md",
	})
	if err := ValidateGraph(graph); err != nil {
		t.Fatalf("generated graph is invalid: %v", err)
	}
	if len(graph.Tasks) != 4 {
		t.Fatalf("expected 4 tasks, got %d", len(graph.Tasks))
	}
	if len(graph.Dependencies) != 3 {
		t.Fatalf("expected 3 dependencies, got %d", len(graph.Dependencies))
	}
	if cycle, _ := FindCycle(graph); len(cycle) > 0 {
		t.Fatalf("generated graph unexpectedly has a cycle: %#v", cycle)
	}
}
