package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var ErrInvalidGraph = errors.New("invalid graph")

func ValidateGraph(graph Graph) error {
	if len(graph.Tasks) == 0 {
		return fmt.Errorf("%w: 至少需要一个任务", ErrInvalidGraph)
	}

	tasks := make(map[string]Task, len(graph.Tasks))
	codes := make(map[string]bool, len(graph.Tasks))
	for _, task := range graph.Tasks {
		if strings.TrimSpace(task.ID) == "" || strings.TrimSpace(task.Title) == "" {
			return fmt.Errorf("%w: 任务 ID 和标题不能为空", ErrInvalidGraph)
		}
		if _, exists := tasks[task.ID]; exists {
			return fmt.Errorf("%w: 任务 ID %s 重复", ErrInvalidGraph, task.ID)
		}
		if codes[task.Code] {
			return fmt.Errorf("%w: 任务编号 %s 重复", ErrInvalidGraph, task.Code)
		}
		tasks[task.ID] = task
		codes[task.Code] = true
	}

	pairs := make(map[string]bool, len(graph.Dependencies))
	for _, dep := range graph.Dependencies {
		if _, ok := tasks[dep.From]; !ok {
			return fmt.Errorf("%w: 依赖起点 %s 不存在", ErrInvalidGraph, dep.From)
		}
		if _, ok := tasks[dep.To]; !ok {
			return fmt.Errorf("%w: 依赖终点 %s 不存在", ErrInvalidGraph, dep.To)
		}
		if dep.From == dep.To {
			return fmt.Errorf("%w: 任务不能依赖自身", ErrInvalidGraph)
		}
		if !validDependencyType(dep.Type) {
			return fmt.Errorf("%w: 未知依赖类型 %s", ErrInvalidGraph, dep.Type)
		}
		key := dep.From + "\x00" + dep.To
		if pairs[key] {
			return fmt.Errorf("%w: 同方向依赖重复", ErrInvalidGraph)
		}
		pairs[key] = true
	}
	return nil
}

func validDependencyType(kind string) bool {
	switch kind {
	case DependencyFinishToStart, DependencyArtifact, DependencyReview, DependencySoft:
		return true
	default:
		return false
	}
}

// FindCycle returns one deterministic cycle as task IDs and the edge IDs on it.
func FindCycle(graph Graph) ([]string, []string) {
	adj := make(map[string][]Dependency, len(graph.Tasks))
	for _, dep := range graph.Dependencies {
		adj[dep.From] = append(adj[dep.From], dep)
	}
	for id := range adj {
		sort.Slice(adj[id], func(i, j int) bool {
			if adj[id][i].To == adj[id][j].To {
				return adj[id][i].ID < adj[id][j].ID
			}
			return adj[id][i].To < adj[id][j].To
		})
	}

	const (
		unvisited = iota
		visiting
		visited
	)
	state := make(map[string]int, len(graph.Tasks))
	stack := []string{}
	edgeStack := []Dependency{}
	var cycleTasks []string
	var cycleEdges []string

	var visit func(string) bool
	visit = func(taskID string) bool {
		state[taskID] = visiting
		stack = append(stack, taskID)
		for _, dep := range adj[taskID] {
			switch state[dep.To] {
			case unvisited:
				edgeStack = append(edgeStack, dep)
				if visit(dep.To) {
					return true
				}
				edgeStack = edgeStack[:len(edgeStack)-1]
			case visiting:
				start := 0
				for i, id := range stack {
					if id == dep.To {
						start = i
						break
					}
				}
				cycleTasks = append(cycleTasks, stack[start:]...)
				cycleTasks = append(cycleTasks, dep.To)
				for _, edge := range edgeStack[start:] {
					cycleEdges = append(cycleEdges, edge.ID)
				}
				cycleEdges = append(cycleEdges, dep.ID)
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[taskID] = visited
		return false
	}

	ids := make([]string, 0, len(graph.Tasks))
	for _, task := range graph.Tasks {
		ids = append(ids, task.ID)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if state[id] == unvisited && visit(id) {
			break
		}
	}
	return cycleTasks, cycleEdges
}

func BuildDiff(base, next Graph, fromLabel, toLabel string) Diff {
	diff := Diff{
		FromLabel:           fromLabel,
		ToLabel:             toLabel,
		TasksAdded:          []TaskRef{},
		TasksRemoved:        []TaskRef{},
		TasksChanged:        []TaskChange{},
		DependenciesAdded:   []DependencyRef{},
		DependenciesRemoved: []DependencyRef{},
		DependenciesChanged: []DependencyChange{},
	}

	baseTasks := tasksByID(base.Tasks)
	nextTasks := tasksByID(next.Tasks)
	for _, task := range next.Tasks {
		before, ok := baseTasks[task.ID]
		if !ok {
			diff.TasksAdded = append(diff.TasksAdded, taskRef(task))
			continue
		}
		fields := changedTaskFields(before, task)
		if len(fields) > 0 {
			diff.TasksChanged = append(diff.TasksChanged, TaskChange{
				ID: task.ID, Code: task.Code, Before: taskRef(before), After: taskRef(task), Fields: fields,
			})
		}
		if before.Position != task.Position {
			diff.LayoutChanged = true
		}
	}
	for _, task := range base.Tasks {
		if _, ok := nextTasks[task.ID]; !ok {
			diff.TasksRemoved = append(diff.TasksRemoved, taskRef(task))
		}
	}

	baseDeps := dependenciesByPair(base.Dependencies)
	nextDeps := dependenciesByPair(next.Dependencies)
	for _, dep := range next.Dependencies {
		before, ok := baseDeps[depKey(dep)]
		if !ok {
			diff.DependenciesAdded = append(diff.DependenciesAdded, dependencyRef(dep))
			continue
		}
		fields := []string{}
		if before.Type != dep.Type {
			fields = append(fields, "type")
		}
		if before.Label != dep.Label {
			fields = append(fields, "label")
		}
		if len(fields) > 0 {
			diff.DependenciesChanged = append(diff.DependenciesChanged, DependencyChange{
				Before: dependencyRef(before), After: dependencyRef(dep), Fields: fields,
			})
		}
	}
	for _, dep := range base.Dependencies {
		if _, ok := nextDeps[depKey(dep)]; !ok {
			diff.DependenciesRemoved = append(diff.DependenciesRemoved, dependencyRef(dep))
		}
	}
	return diff
}

func HasDiff(diff Diff) bool {
	return len(diff.TasksAdded)+len(diff.TasksRemoved)+len(diff.TasksChanged)+
		len(diff.DependenciesAdded)+len(diff.DependenciesRemoved)+
		len(diff.DependenciesChanged) > 0 || diff.LayoutChanged
}

func changedTaskFields(before, after Task) []string {
	fields := []string{}
	if before.Title != after.Title {
		fields = append(fields, "title")
	}
	if before.Stage != after.Stage {
		fields = append(fields, "stage")
	}
	if before.Module != after.Module {
		fields = append(fields, "module")
	}
	if before.Owner != after.Owner {
		fields = append(fields, "owner")
	}
	if before.Summary != after.Summary {
		fields = append(fields, "summary")
	}
	return fields
}

func tasksByID(tasks []Task) map[string]Task {
	result := make(map[string]Task, len(tasks))
	for _, task := range tasks {
		result[task.ID] = task
	}
	return result
}

func dependenciesByPair(deps []Dependency) map[string]Dependency {
	result := make(map[string]Dependency, len(deps))
	for _, dep := range deps {
		result[depKey(dep)] = dep
	}
	return result
}

func depKey(dep Dependency) string {
	return dep.From + "\x00" + dep.To
}

func taskRef(task Task) TaskRef {
	return TaskRef{ID: task.ID, Code: task.Code, Title: task.Title}
}

func dependencyRef(dep Dependency) DependencyRef {
	return DependencyRef{From: dep.From, To: dep.To, Type: dep.Type, Label: dep.Label}
}

func CloneGraph(graph Graph) Graph {
	clone := Graph{
		Tasks:        append([]Task(nil), graph.Tasks...),
		Dependencies: append([]Dependency(nil), graph.Dependencies...),
	}
	return clone
}

func ApplyLayout(graph *Graph) {
	const (
		nodeWidth = 208.0
		gapX      = 48.0
		left      = 84.0
		top       = 64.0
		stepY     = 122.0
	)

	byID := make(map[string]Task, len(graph.Tasks))
	incoming := make(map[string]int, len(graph.Tasks))
	outgoing := make(map[string][]string, len(graph.Tasks))
	stageRank := map[string]int{"需求": 0, "设计": 1, "开发": 2, "测试": 3, "发布": 4}
	for _, task := range graph.Tasks {
		byID[task.ID] = task
		incoming[task.ID] = 0
	}
	for _, dep := range graph.Dependencies {
		if _, ok := byID[dep.From]; !ok {
			continue
		}
		if _, ok := byID[dep.To]; !ok {
			continue
		}
		incoming[dep.To]++
		outgoing[dep.From] = append(outgoing[dep.From], dep.To)
	}

	level := make(map[string]int, len(graph.Tasks))
	queue := []string{}
	for _, task := range graph.Tasks {
		if incoming[task.ID] == 0 {
			queue = append(queue, task.ID)
			level[task.ID] = 0
		}
	}
	sort.SliceStable(queue, func(i, j int) bool {
		a, b := byID[queue[i]], byID[queue[j]]
		ra, rb := stageRank[a.Stage], stageRank[b.Stage]
		if ra != rb {
			return ra < rb
		}
		return a.Code < b.Code
	})
	visited := make(map[string]bool, len(graph.Tasks))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		for _, next := range outgoing[id] {
			if nextLevel := level[id] + 1; nextLevel > level[next] {
				level[next] = nextLevel
			}
			incoming[next]--
			if incoming[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	for _, task := range graph.Tasks {
		if !visited[task.ID] {
			level[task.ID] = stageRank[task.Stage]
		}
	}

	rows := make(map[int][]Task)
	for _, task := range graph.Tasks {
		rows[level[task.ID]] = append(rows[level[task.ID]], task)
	}
	for row := range rows {
		sort.SliceStable(rows[row], func(i, j int) bool {
			if rows[row][i].Stage == rows[row][j].Stage {
				return rows[row][i].Code < rows[row][j].Code
			}
			return stageRank[rows[row][i].Stage] < stageRank[rows[row][j].Stage]
		})
	}

	maxWidth := 900.0
	for _, tasks := range rows {
		width := float64(len(tasks))*nodeWidth + float64(len(tasks)-1)*gapX
		if width+left*2 > maxWidth {
			maxWidth = width + left*2
		}
	}
	for row, tasks := range rows {
		width := float64(len(tasks))*nodeWidth + float64(len(tasks)-1)*gapX
		start := (maxWidth - width) / 2
		if start < left {
			start = left
		}
		for i := range tasks {
			index := taskIndex(graph.Tasks, tasks[i].ID)
			if index < 0 {
				continue
			}
			graph.Tasks[index].Position = Position{
				X: start + float64(i)*(nodeWidth+gapX),
				Y: top + float64(row)*stepY,
			}
		}
	}
}

func taskIndex(tasks []Task, id string) int {
	for i := range tasks {
		if tasks[i].ID == id {
			return i
		}
	}
	return -1
}
