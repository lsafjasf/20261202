package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

type MockExtractor struct {
	Name string
}

func NewMockExtractor() *MockExtractor {
	return &MockExtractor{Name: "local-taskgraph-mock-v1"}
}

func (m *MockExtractor) Extract(source SourceInput) (Graph, []string, time.Duration) {
	started := time.Now()
	tasks := parseTasks(source.TaskList)
	graph := Graph{Tasks: tasks, Dependencies: []Dependency{}}
	warnings := []string{}

	if len(tasks) == 0 {
		graph.Tasks = []Task{
			{ID: "task-01", Code: "T01", Title: "梳理需求与交付范围", Stage: "需求", Module: "产品定义", Owner: "产品"},
		}
		warnings = append(warnings, "未识别到有效任务，已创建需求梳理节点")
	}
	graph.Dependencies = inferDependencies(tasks)
	ApplyLayout(&graph)
	if len(tasks) > 12 {
		warnings = append(warnings, "任务较多，建议分批审查依赖关系")
	}
	if strings.TrimSpace(source.Documents) == "" {
		warnings = append(warnings, "未提供说明文档，依赖仅依据任务描述推断")
	}
	if strings.TrimSpace(source.Requirement) != "" && len([]rune(source.Requirement)) < 12 {
		warnings = append(warnings, "需求描述较短，建议补充验收口径")
	}
	return graph, warnings, time.Since(started)
}

var (
	stagePrefixPattern = regexp.MustCompile(`^\[([^\]]+)\]\s*`)
	listPrefixPattern  = regexp.MustCompile(`^(\d+[.、)]|[-*•])\s*`)
)

func parseTasks(raw string) []Task {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	tasks := make([]Task, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = listPrefixPattern.ReplaceAllString(line, "")
		stage := ""
		if match := stagePrefixPattern.FindStringSubmatch(line); len(match) == 2 {
			stage = canonicalStage(match[1])
			line = stagePrefixPattern.ReplaceAllString(line, "")
		}
		parts := strings.Split(line, "|")
		title := strings.TrimSpace(parts[0])
		if title == "" {
			continue
		}
		if stage == "" {
			stage = inferStage(title)
		}
		owner := "待指派"
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			owner = strings.TrimSpace(parts[1])
		}
		summary := ""
		if len(parts) > 2 {
			summary = strings.TrimSpace(strings.Join(parts[2:], " | "))
		}
		index := len(tasks) + 1
		tasks = append(tasks, Task{
			ID:      fmt.Sprintf("task-%02d", index),
			Code:    fmt.Sprintf("T%02d", index),
			Title:   title,
			Stage:   stage,
			Module:  inferModule(title, summary, stage),
			Owner:   owner,
			Summary: summary,
		})
	}
	return tasks
}

func canonicalStage(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch {
	case containsAny(raw, "需求", "调研", "产品", "定义"):
		return "需求"
	case containsAny(raw, "设计", "架构", "方案"):
		return "设计"
	case containsAny(raw, "开发", "实现", "研发", "编码"):
		return "开发"
	case containsAny(raw, "测试", "验收", "qa", "质量"):
		return "测试"
	case containsAny(raw, "发布", "上线", "部署", "运维"):
		return "发布"
	default:
		return inferStage(raw)
	}
}

func inferStage(title string) string {
	switch {
	case containsAny(title, "需求", "调研", "验收口径", "prd", "目标"):
		return "需求"
	case containsAny(title, "设计", "架构", "接口契约", "规范", "方案"):
		return "设计"
	case containsAny(title, "测试", "回归", "验收", "质量"):
		return "测试"
	case containsAny(title, "发布", "上线", "灰度", "部署", "监控"):
		return "发布"
	default:
		return "开发"
	}
}

func inferModule(title, summary, stage string) string {
	if stage == "需求" {
		return "产品定义"
	}
	text := title + " " + summary
	switch {
	case containsAny(text, "模型", "提取", "智能"):
		return "智能服务"
	case containsAny(text, "接口", "服务", "后端", "api"):
		return "服务端"
	case containsAny(text, "页面", "画布", "前端", "交互"):
		return "前端体验"
	case containsAny(text, "测试", "回归", "验收"):
		return "质量保障"
	case containsAny(text, "发布", "灰度", "监控", "上线"):
		return "交付运维"
	default:
		switch stage {
		case "需求":
			return "产品定义"
		case "设计":
			return "架构设计"
		default:
			return stage + "工作流"
		}
	}
}

func inferDependencies(tasks []Task) []Dependency {
	stageOrder := map[string]int{"需求": 0, "设计": 1, "开发": 2, "测试": 3, "发布": 4}
	groups := make(map[string][]Task)
	for _, task := range tasks {
		groups[task.Stage] = append(groups[task.Stage], task)
	}
	stages := make([]string, 0, len(groups))
	for stage := range groups {
		stages = append(stages, stage)
	}
	sort.Slice(stages, func(i, j int) bool {
		return stageOrder[stages[i]] < stageOrder[stages[j]]
	})

	deps := []Dependency{}
	seen := map[string]bool{}
	add := func(from Task, to Task, kind, label string) {
		if from.ID == to.ID || seen[from.ID+"\x00"+to.ID] {
			return
		}
		seen[from.ID+"\x00"+to.ID] = true
		deps = append(deps, Dependency{
			ID:    fmt.Sprintf("edge-%02d", len(deps)+1),
			From:  from.ID,
			To:    to.ID,
			Type:  kind,
			Label: label,
		})
	}

	for i := 1; i < len(stages); i++ {
		previous := groups[stages[i-1]]
		current := groups[stages[i]]
		for j, task := range current {
			source := previous[0]
			if j < len(previous) {
				source = previous[j]
			}
			kind, label := dependencySemantics(source, task)
			add(source, task, kind, label)

			if stages[i] == "测试" {
				for _, devTask := range previous {
					add(devTask, task, DependencyReview, "评审通过")
				}
			}
		}
	}
	return deps
}

func dependencySemantics(from, to Task) (string, string) {
	text := from.Title + " " + to.Title + " " + from.Summary + " " + to.Summary
	switch {
	case to.Stage == "测试" || containsAny(to.Title+" "+to.Summary, "测试", "验收", "评审"):
		return DependencyReview, "评审通过"
	case containsAny(from.Summary+" "+to.Summary+" "+to.Title, "文档", "规范", "prd", "契约", "交付物"):
		return DependencyArtifact, "交付物就绪"
	case containsAny(text, "可并行", "建议"):
		return DependencySoft, "可并行"
	default:
		return DependencyFinishToStart, "完成⇢开始"
	}
}

func containsAny(text string, needles ...string) bool {
	text = strings.ToLower(text)
	for _, needle := range needles {
		if strings.Contains(text, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}
