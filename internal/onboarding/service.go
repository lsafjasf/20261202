package onboarding

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound   = errors.New("清单不存在")
	ErrValidation = errors.New("输入内容不完整")
)

type Service struct {
	store *Store
}

func NewService(path string) (*Service, error) {
	store, err := OpenStore(path)
	if err != nil {
		return nil, err
	}
	service := &Service{store: store}
	if err := service.seedIfEmpty(); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *Service) Positions() []Position {
	result := make([]Position, len(positions))
	copy(result, positions)
	return result
}

func (s *Service) Team() []TeamMember {
	result := make([]TeamMember, len(team))
	copy(result, team)
	return result
}

func (s *Service) List() ([]ChecklistSummary, error) {
	summaries := []ChecklistSummary{}
	err := s.store.Read(func(state *State) error {
		today := dateOnly(time.Now())
		for _, checklist := range state.Checklists {
			summary := ChecklistSummary{
				ID:           checklist.ID,
				EmployeeName: checklist.EmployeeName,
				PositionName: checklist.PositionName,
				Department:   checklist.Department,
				StartDate:    checklist.StartDate,
				Total:        len(checklist.Tasks),
				UpdatedAt:    checklist.UpdatedAt,
			}
			for _, task := range checklist.Tasks {
				if task.Status == StatusCompleted {
					summary.Completed++
					continue
				}
				if due, err := time.ParseInLocation("2006-01-02", task.DueDate, time.Local); err == nil && due.Before(today) {
					summary.Overdue++
				}
			}
			summaries = append(summaries, summary)
		}
		return nil
	})
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].StartDate == summaries[j].StartDate {
			return summaries[i].UpdatedAt > summaries[j].UpdatedAt
		}
		return summaries[i].StartDate < summaries[j].StartDate
	})
	return summaries, err
}

func (s *Service) Get(id string) (*Checklist, error) {
	var result *Checklist
	err := s.store.Read(func(state *State) error {
		index := checklistIndex(state, id)
		if index < 0 {
			return ErrNotFound
		}
		copy := cloneChecklist(state.Checklists[index])
		result = &copy
		return nil
	})
	return result, err
}

func (s *Service) Create(input CreateChecklistInput) (*Checklist, error) {
	input.EmployeeName = strings.TrimSpace(input.EmployeeName)
	input.Position = strings.TrimSpace(input.Position)
	input.StartDate = strings.TrimSpace(input.StartDate)
	if input.EmployeeName == "" || len([]rune(input.EmployeeName)) > 30 {
		return nil, fmt.Errorf("%w：请输入 1-30 个字符的姓名", ErrValidation)
	}
	position, ok := positionByKey(input.Position)
	if !ok {
		return nil, fmt.Errorf("%w：请选择有效岗位", ErrValidation)
	}
	start, err := parseStartDate(input.StartDate)
	if err != nil {
		return nil, fmt.Errorf("%w：请选择有效的入职日期", ErrValidation)
	}
	actor := defaultActor(input.Actor)
	var result Checklist
	err = s.store.Update(func(state *State) error {
		checklist := buildChecklist(input.EmployeeName, position, start, actor)
		state.Checklists = append(state.Checklists, checklist)
		result = cloneChecklist(checklist)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func buildChecklist(name string, position Position, start time.Time, actor string) Checklist {
	now := nowISO()
	tasks := materializeTasks(position, start, now)
	summary, tips := mockAdvice(position, start, tasks)
	checklist := Checklist{
		ID:           newID("cl_"),
		EmployeeName: name,
		Position:     position.Key,
		PositionName: position.Name,
		Department:   position.Department,
		StartDate:    formatDate(start),
		CreatedAt:    now,
		UpdatedAt:    now,
		ModelSummary: summary,
		ModelTips:    tips,
		Tasks:        tasks,
	}
	checklist.ChangeLogs = []ChangeLog{{
		ID:      newID("lg_"),
		Type:    "created",
		Title:   "入职清单已生成",
		Summary: fmt.Sprintf("按「%s」岗位模板生成 %d 项任务，并自动分配负责人。", position.Name, len(tasks)),
		Actor:   actor,
		At:      now,
	}}
	return checklist
}

func materializeTasks(position Position, start time.Time, at string) []Task {
	templates := templatesFor(position)
	tasks := make([]Task, 0, len(templates))
	byKey := make(map[string]int, len(templates))
	byKeyID := make(map[string]string, len(templates))
	dueByKey := make(map[string]time.Time, len(templates))
	for _, template := range templates {
		id := newID("tk_")
		byKeyID[template.Key] = id
		task := Task{
			ID:           id,
			TemplateKey:  template.Key,
			Title:        template.Title,
			Description:  template.Description,
			Category:     template.Category,
			Owner:        template.Owner,
			OwnerRole:    template.OwnerRole,
			DueDate:      formatDate(start.AddDate(0, 0, template.OffsetDays)),
			OffsetDays:   template.OffsetDays,
			Status:       StatusPending,
			Manual:       false,
			CreatedAt:    at,
			UpdatedAt:    at,
			OwnerHistory: []OwnerEvent{{At: at, To: template.Owner, Reason: "按岗位模板自动分配", Actor: "系统"}},
		}
		tasks = append(tasks, task)
		byKey[template.Key] = len(tasks) - 1
	}
	for _, template := range templates {
		task := &tasks[byKey[template.Key]]
		for _, dependency := range template.DependsOn {
			if dependencyID, ok := byKeyID[dependency]; ok {
				task.DependsOn = append(task.DependsOn, dependencyID)
			}
		}
	}
	for _, template := range templates {
		task := &tasks[byKey[template.Key]]
		due := start.AddDate(0, 0, template.OffsetDays)
		for _, dependency := range template.DependsOn {
			if value, ok := dueByKey[dependency]; ok && value.After(due) {
				due = value
			}
		}
		dueByKey[template.Key] = due
		task.DueDate = formatDate(due)
	}
	return tasks
}

func (s *Service) seedIfEmpty() error {
	return s.store.Update(func(state *State) error {
		if len(state.Checklists) > 0 {
			return nil
		}
		today := dateOnly(time.Now())
		firstStart := today.AddDate(0, 0, 6)
		first := buildChecklist("苏晴", positions[2], firstStart, "系统示例")
		first.Tasks[0].Status = StatusCompleted
		first.Tasks[0].CompletedAt = first.CreatedAt
		first.Tasks[1].Status = StatusCompleted
		first.Tasks[1].CompletedAt = first.CreatedAt
		first.Tasks[2].Status = StatusCompleted
		first.Tasks[2].CompletedAt = first.CreatedAt
		var handoffTask Task
		for index := range first.Tasks {
			if strings.HasPrefix(first.Tasks[index].TemplateKey, "training-specific-") {
				from := first.Tasks[index].Owner
				first.Tasks[index].Owner = "顾言"
				first.Tasks[index].OwnerHistory = append(first.Tasks[index].OwnerHistory, OwnerEvent{
					At:     nowISO(),
					From:   from,
					To:     "顾言",
					Reason: "导师分工调整，由更熟悉发布流程的顾言接手",
					Actor:  "林岚",
				})
				handoffTask = first.Tasks[index]
			}
		}
		first.ModelSummary, first.ModelTips = mockAdvice(positions[2], firstStart, first.Tasks)
		if handoffTask.ID != "" {
			first.ChangeLogs = append(first.ChangeLogs, ChangeLog{
				ID:      newID("lg_"),
				Type:    "owner_handoff",
				Title:   "负责人已交接",
				Summary: fmt.Sprintf("「%s」由林岚交接给顾言。", handoffTask.Title),
				Actor:   "林岚",
				Reason:  "导师分工调整，由更熟悉发布流程的顾言接手",
				At:      nowISO(),
				Affected: []AffectedTask{{
					TaskID: handoffTask.ID, Title: handoffTask.Title, Category: string(handoffTask.Category),
					Action: "owner_changed", Detail: "林岚 → 顾言",
				}},
			})
		}
		first.UpdatedAt = nowISO()
		secondStart := today.AddDate(0, 0, 13)
		second := buildChecklist("程屿", positions[0], secondStart, "系统示例")
		second.Tasks[3].Status = StatusCompleted
		second.Tasks[3].CompletedAt = second.CreatedAt
		second.ModelSummary, second.ModelTips = mockAdvice(positions[0], secondStart, second.Tasks)
		second.UpdatedAt = nowISO()
		state.Checklists = append(state.Checklists, first, second)
		return nil
	})
}

func defaultActor(actor string) string {
	if strings.TrimSpace(actor) == "" {
		return "管理员"
	}
	return strings.TrimSpace(actor)
}

func parseStartDate(value string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", value, time.Local)
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.Local)
}

func formatDate(value time.Time) string {
	return value.Format("2006-01-02")
}

func checklistIndex(state *State, id string) int {
	for index := range state.Checklists {
		if state.Checklists[index].ID == id {
			return index
		}
	}
	return -1
}

func taskIndex(checklist *Checklist, id string) int {
	for index := range checklist.Tasks {
		if checklist.Tasks[index].ID == id {
			return index
		}
	}
	return -1
}

func cloneChecklist(source Checklist) Checklist {
	result := source
	result.ModelTips = append([]string(nil), source.ModelTips...)
	result.Tasks = make([]Task, len(source.Tasks))
	for index, task := range source.Tasks {
		result.Tasks[index] = task
		result.Tasks[index].DependsOn = append([]string(nil), task.DependsOn...)
		result.Tasks[index].OwnerHistory = append([]OwnerEvent(nil), task.OwnerHistory...)
	}
	result.ChangeLogs = make([]ChangeLog, len(source.ChangeLogs))
	for index, log := range source.ChangeLogs {
		result.ChangeLogs[index] = log
		result.ChangeLogs[index].Affected = append([]AffectedTask(nil), log.Affected...)
	}
	return result
}
