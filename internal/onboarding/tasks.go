package onboarding

import (
	"fmt"
	"strings"
	"time"
)

func (s *Service) UpdateTask(checklistID, taskID string, input UpdateTaskInput) (*Checklist, error) {
	actor := defaultActor(input.Actor)
	action := strings.TrimSpace(input.Action)
	var result Checklist
	err := s.store.Update(func(state *State) error {
		index := checklistIndex(state, checklistID)
		if index < 0 {
			return ErrNotFound
		}
		checklist := &state.Checklists[index]
		taskIndex := taskIndex(checklist, taskID)
		if taskIndex < 0 {
			return ErrNotFound
		}
		task := &checklist.Tasks[taskIndex]
		now := nowISO()
		var log ChangeLog
		switch action {
		case "complete":
			if task.Status == StatusCompleted {
				return fmt.Errorf("%w：任务已经完成", ErrValidation)
			}
			task.Status = StatusCompleted
			task.CompletedAt = now
			task.UpdatedAt = now
			log = ChangeLog{
				ID: newID("lg_"), Type: "task_completed", Title: "任务已完成",
				Summary: fmt.Sprintf("「%s」由 %s 标记完成。", task.Title, task.Owner),
				Actor:   actor, At: now,
				Affected: []AffectedTask{{
					TaskID: task.ID, Title: task.Title, Category: string(task.Category),
					Action: "completed", Detail: "完成人：" + task.Owner,
				}},
			}
		case "reopen":
			if task.Status != StatusCompleted {
				return fmt.Errorf("%w：任务尚未完成", ErrValidation)
			}
			task.Status = StatusPending
			task.CompletedAt = ""
			task.UpdatedAt = now
			if !task.Manual {
				task.DueDate = suggestedDueDate(*checklist, *task)
			}
			log = ChangeLog{
				ID: newID("lg_"), Type: "task_reopened", Title: "任务重新打开",
				Summary: fmt.Sprintf("「%s」已恢复为待办。", task.Title),
				Actor:   actor, At: now, Reason: input.Note,
				Affected: []AffectedTask{{
					TaskID: task.ID, Title: task.Title, Category: string(task.Category),
					Action: "reopened", Detail: "建议完成时间 " + task.DueDate,
				}},
			}
		case "assign", "handoff":
			owner := strings.TrimSpace(input.Owner)
			if !teamMemberExists(owner) {
				return fmt.Errorf("%w：请选择有效负责人", ErrValidation)
			}
			if owner == task.Owner {
				return fmt.Errorf("%w：新负责人与原负责人相同", ErrValidation)
			}
			from := task.Owner
			task.Owner = owner
			for _, member := range team {
				if member.Name == owner {
					task.OwnerRole = member.Role
					break
				}
			}
			note := strings.TrimSpace(input.Note)
			if note == "" {
				note = "管理员手动调整负责人"
			}
			task.OwnerHistory = append(task.OwnerHistory, OwnerEvent{
				At: now, From: from, To: owner, Reason: note, Actor: actor,
			})
			task.UpdatedAt = now
			log = ChangeLog{
				ID: newID("lg_"), Type: "owner_handoff", Title: "负责人已交接",
				Summary: fmt.Sprintf("「%s」由 %s 交接给 %s。", task.Title, from, owner),
				Actor:   actor, At: now, Reason: note,
				Affected: []AffectedTask{{
					TaskID: task.ID, Title: task.Title, Category: string(task.Category),
					Action: "owner_changed", Detail: from + " → " + owner,
				}},
			}
		default:
			return fmt.Errorf("%w：未知任务操作", ErrValidation)
		}
		checklist.UpdatedAt = now
		checklist.ChangeLogs = append(checklist.ChangeLogs, log)
		result = cloneChecklist(*checklist)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *Service) AddTask(checklistID string, input AddTaskInput) (*Checklist, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Owner = strings.TrimSpace(input.Owner)
	if input.Title == "" || len([]rune(input.Title)) > 80 {
		return nil, fmt.Errorf("%w：请输入 1-80 个字符的任务名称", ErrValidation)
	}
	if !validCategory(input.Category) {
		return nil, fmt.Errorf("%w：请选择任务分类", ErrValidation)
	}
	if !teamMemberExists(input.Owner) {
		return nil, fmt.Errorf("%w：请选择有效负责人", ErrValidation)
	}
	actor := defaultActor(input.Actor)
	var result Checklist
	err := s.store.Update(func(state *State) error {
		index := checklistIndex(state, checklistID)
		if index < 0 {
			return ErrNotFound
		}
		checklist := &state.Checklists[index]
		start, _ := parseStartDate(checklist.StartDate)
		due := start
		if input.DueDate != "" {
			parsed, err := parseStartDate(input.DueDate)
			if err != nil {
				return fmt.Errorf("%w：请选择有效的建议完成日期", ErrValidation)
			}
			due = parsed
		}
		now := nowISO()
		ownerRole := "协作成员"
		for _, member := range team {
			if member.Name == input.Owner {
				ownerRole = member.Role
				break
			}
		}
		task := Task{
			ID: newID("tk_"), Title: input.Title, Description: input.Note,
			Category: input.Category, Owner: input.Owner, OwnerRole: ownerRole,
			DueDate: formatDate(due), OffsetDays: daysBetween(start, due),
			Status: StatusPending, Manual: true, CustomDueDate: true,
			CreatedAt: now, UpdatedAt: now,
			OwnerHistory: []OwnerEvent{{
				At: now, To: input.Owner, Reason: "管理员手动新增任务并指派", Actor: actor,
			}},
		}
		checklist.Tasks = append(checklist.Tasks, task)
		checklist.UpdatedAt = now
		checklist.ChangeLogs = append(checklist.ChangeLogs, ChangeLog{
			ID: newID("lg_"), Type: "task_added", Title: "新增自定义任务",
			Summary: fmt.Sprintf("新增「%s」，负责人 %s，建议 %s 完成。", task.Title, task.Owner, task.DueDate),
			Actor:   actor, At: now, Reason: input.Note,
			Affected: []AffectedTask{{
				TaskID: task.ID, Title: task.Title, Category: string(task.Category),
				Action: "added", Detail: "手动新增，负责人 " + task.Owner,
			}},
		})
		result = cloneChecklist(*checklist)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *Service) DeleteTask(checklistID, taskID, actor, reason string) (*Checklist, error) {
	actor = defaultActor(actor)
	var result Checklist
	err := s.store.Update(func(state *State) error {
		index := checklistIndex(state, checklistID)
		if index < 0 {
			return ErrNotFound
		}
		checklist := &state.Checklists[index]
		index = taskIndex(checklist, taskID)
		if index < 0 {
			return ErrNotFound
		}
		task := checklist.Tasks[index]
		now := nowISO()
		checklist.Tasks = append(checklist.Tasks[:index], checklist.Tasks[index+1:]...)
		checklist.UpdatedAt = now
		checklist.ChangeLogs = append(checklist.ChangeLogs, ChangeLog{
			ID: newID("lg_"), Type: "task_deleted", Title: "任务已删除",
			Summary: fmt.Sprintf("已删除「%s」。", task.Title), Actor: actor, At: now,
			Reason: reason,
			Affected: []AffectedTask{{
				TaskID: task.ID, Title: task.Title, Category: string(task.Category),
				Action: "removed", Detail: "管理员删除",
			}},
		})
		result = cloneChecklist(*checklist)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func suggestedDueDate(checklist Checklist, task Task) string {
	start, err := parseStartDate(checklist.StartDate)
	if err != nil {
		return task.DueDate
	}
	if !task.Manual {
		position, ok := positionByKey(checklist.Position)
		if ok {
			for _, template := range templatesFor(position) {
				if template.Key == task.TemplateKey {
					return formatDate(start.AddDate(0, 0, template.OffsetDays))
				}
			}
		}
	}
	return task.DueDate
}

func daysBetween(start, end time.Time) int {
	return int(dateOnly(end).Sub(dateOnly(start)).Hours() / 24)
}

func validCategory(category Category) bool {
	switch category {
	case CategoryAccount, CategoryTraining, CategoryDocuments, CategoryContact:
		return true
	default:
		return false
	}
}
