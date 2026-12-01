package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"iterationplanner/internal/model"
)

// Store 基于本地 JSON 文件持久化全部数据，读写均通过同一把锁串行化。
type Store struct {
	mu sync.RWMutex

	dir          string
	tasksFile    string
	capacityFile string
	planFile     string

	tasks   []model.Task
	members []model.Member
	plan    model.Plan
}

func New(dir string) (*Store, error) {
	s := &Store{
		dir:          dir,
		tasksFile:    filepath.Join(dir, "tasks.json"),
		capacityFile: filepath.Join(dir, "capacity.json"),
		planFile:     filepath.Join(dir, "plan.json"),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	var tasks []model.Task
	if err := readJSON(s.tasksFile, &tasks); err != nil {
		return fmt.Errorf("load tasks: %w", err)
	}
	var members []model.Member
	if err := readJSON(s.capacityFile, &members); err != nil {
		return fmt.Errorf("load capacity: %w", err)
	}
	var plan model.Plan
	if err := readJSON(s.planFile, &plan); err != nil {
		return fmt.Errorf("load plan: %w", err)
	}
	plan.ManualTaskIDs = normalize(plan.ManualTaskIDs)
	plan.SavedTaskIDs = normalize(plan.SavedTaskIDs)
	s.tasks, s.members, s.plan = tasks, members, plan
	return nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("file is empty: " + path)
	}
	return json.Unmarshal(data, v)
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func normalize(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// Snapshot 返回当前数据的深拷贝，调用方可以安全使用。
func (s *Store) Snapshot() ([]model.Task, []model.Member, model.Plan) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tasks := make([]model.Task, len(s.tasks))
	copy(tasks, s.tasks)
	for i := range tasks {
		tasks[i].DependsOn = append([]string(nil), s.tasks[i].DependsOn...)
	}
	members := make([]model.Member, len(s.members))
	copy(members, s.members)
	plan := s.plan
	plan.ManualTaskIDs = append([]string(nil), s.plan.ManualTaskIDs...)
	plan.SavedTaskIDs = append([]string(nil), s.plan.SavedTaskIDs...)
	return tasks, members, plan
}

func (s *Store) TotalCapacity() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	total := 0
	for _, m := range s.members {
		total += m.Capacity
	}
	return total
}

// UpdateMemberCapacity 修改单个成员容量并持久化。
func (s *Store) UpdateMemberCapacity(memberID string, capacity int) error {
	if capacity < 0 {
		return errors.New("容量不能为负数")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	found := false
	for i := range s.members {
		if s.members[i].MemberID == memberID {
			s.members[i].Capacity = capacity
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("成员不存在: %s", memberID)
	}
	return writeJSONAtomic(s.capacityFile, s.members)
}

// UpdateTaskDependencies 修改任务依赖并持久化。
func (s *Store) UpdateTaskDependencies(taskID string, dependsOn []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := -1
	known := map[string]bool{}
	for i, t := range s.tasks {
		known[t.ID] = true
		if t.ID == taskID {
			index = i
		}
	}
	if index < 0 {
		return fmt.Errorf("任务不存在: %s", taskID)
	}
	for _, dep := range dependsOn {
		if dep == taskID {
			return errors.New("任务不能依赖自身")
		}
		if !known[dep] {
			return fmt.Errorf("依赖任务不存在: %s", dep)
		}
	}
	if createsCycle(s.tasks, taskID, dependsOn) {
		return errors.New("该依赖会形成循环依赖")
	}
	s.tasks[index].DependsOn = append([]string(nil), dependsOn...)
	return writeJSONAtomic(s.tasksFile, s.tasks)
}

// createsCycle 检查把 taskID 的依赖替换为 deps 后是否产生环。
func createsCycle(tasks []model.Task, taskID string, deps []string) bool {
	depMap := map[string][]string{}
	for _, t := range tasks {
		if t.ID == taskID {
			depMap[t.ID] = deps
		} else {
			depMap[t.ID] = t.DependsOn
		}
	}

	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var visit func(id string) bool
	visit = func(id string) bool {
		if color[id] == gray {
			return true
		}
		if color[id] == black {
			return false
		}
		color[id] = gray
		for _, dep := range depMap[id] {
			if visit(dep) {
				return true
			}
		}
		color[id] = black
		return false
	}
	for id := range depMap {
		if visit(id) {
			return true
		}
	}
	return false
}

// SetManualTasks 覆盖人工确认范围。
func (s *Store) SetManualTasks(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	known := map[string]bool{}
	for _, t := range s.tasks {
		known[t.ID] = true
	}
	for _, id := range ids {
		if !known[id] {
			return fmt.Errorf("任务不存在: %s", id)
		}
	}
	s.plan.ManualTaskIDs = append([]string(nil), ids...)
	return writeJSONAtomic(s.planFile, s.plan)
}

// SavePlan 保存当前完整范围（人工 + 建议）。
func (s *Store) SavePlan(scopeIDs []string) (model.Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	known := map[string]bool{}
	for _, t := range s.tasks {
		known[t.ID] = true
	}
	for _, id := range scopeIDs {
		if !known[id] {
			return model.Plan{}, fmt.Errorf("任务不存在: %s", id)
		}
	}
	s.plan.SavedTaskIDs = append([]string(nil), scopeIDs...)
	s.plan.UpdatedAt = nowString()
	if err := writeJSONAtomic(s.planFile, s.plan); err != nil {
		return model.Plan{}, err
	}
	plan := s.plan
	plan.ManualTaskIDs = append([]string(nil), s.plan.ManualTaskIDs...)
	plan.SavedTaskIDs = append([]string(nil), s.plan.SavedTaskIDs...)
	return plan, nil
}
