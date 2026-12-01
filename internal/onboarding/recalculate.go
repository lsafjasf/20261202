package onboarding

import (
	"fmt"
	"strings"
	"time"
)

func (s *Service) UpdateDetails(id string, input UpdateChecklistInput) (*Checklist, *Impact, error) {
	input.Position = strings.TrimSpace(input.Position)
	input.StartDate = strings.TrimSpace(input.StartDate)
	position, ok := positionByKey(input.Position)
	if !ok {
		return nil, nil, fmt.Errorf("%w：请选择有效岗位", ErrValidation)
	}
	start, err := parseStartDate(input.StartDate)
	if err != nil {
		return nil, nil, fmt.Errorf("%w：请选择有效的入职日期", ErrValidation)
	}
	actor := defaultActor(input.Actor)
	var result Checklist
	var impact Impact
	err = s.store.Update(func(state *State) error {
		index := checklistIndex(state, id)
		if index < 0 {
			return ErrNotFound
		}
		checklist := &state.Checklists[index]
		if checklist.Position == position.Key && checklist.StartDate == formatDate(start) {
			return fmt.Errorf("%w：岗位和入职日期均未变化", ErrValidation)
		}
		impact = recalculateChecklist(checklist, position, start, actor, input.Reason)
		result = cloneChecklist(*checklist)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &result, &impact, nil
}

func recalculateChecklist(checklist *Checklist, position Position, start time.Time, actor, reason string) Impact {
	now := nowISO()
	oldPositionName := checklist.PositionName
	oldStartDate := checklist.StartDate
	impact := Impact{
		PositionChanged: checklist.Position != position.Key,
		DateChanged:     checklist.StartDate != formatDate(start),
	}
	templates := templatesFor(position)
	templateByKey := make(map[string]TaskTemplate, len(templates))
	templateOrder := make(map[string]int, len(templates))
	for index, template := range templates {
		templateByKey[template.Key] = template
		templateOrder[template.Key] = index
	}

	kept := make([]Task, 0, len(checklist.Tasks)+1)
	existingKeys := make(map[string]bool, len(checklist.Tasks))
	for index := range checklist.Tasks {
		task := checklist.Tasks[index]
		if task.Manual {
			kept = append(kept, task)
			continue
		}
		template, stillNeeded := templateByKey[task.TemplateKey]
		if !stillNeeded {
			if task.Status == StatusCompleted {
				if !task.Legacy {
					task.Legacy = true
					task.LegacyReason = "岗位调整后，作为已完成记录保留"
					task.UpdatedAt = now
				}
				impact.Preserved++
				impact.Affected = append(impact.Affected, AffectedTask{
					TaskID: task.ID, Title: task.Title, Category: string(task.Category),
					Action: "preserved", Detail: "已完成事项保留，原负责人 " + task.Owner,
				})
				kept = append(kept, task)
			} else {
				impact.Removed++
				impact.Affected = append(impact.Affected, AffectedTask{
					TaskID: task.ID, Title: task.Title, Category: string(task.Category),
					Action: "removed", Detail: "原岗位未完成事项已随岗位变更移除",
				})
			}
			continue
		}
		existingKeys[task.TemplateKey] = true
		if task.Status == StatusCompleted {
			impact.Preserved++
			impact.Affected = append(impact.Affected, AffectedTask{
				TaskID: task.ID, Title: task.Title, Category: string(task.Category),
				Action: "preserved", Detail: "已完成事项保留，不随新计划重排",
			})
			kept = append(kept, task)
			continue
		}
		oldOwner := task.Owner
		task.Title = template.Title
		task.Description = template.Description
		task.Category = template.Category
		task.OwnerRole = template.OwnerRole
		task.OffsetDays = template.OffsetDays
		if task.Owner != template.Owner {
			task.Owner = template.Owner
			task.OwnerHistory = append(task.OwnerHistory, OwnerEvent{
				At: now, From: oldOwner, To: template.Owner,
				Reason: "岗位变更为「" + position.Name + "」，按新岗位模板重新指派",
				Actor:  actor,
			})
			impact.OwnerChanged++
			impact.Affected = append(impact.Affected, AffectedTask{
				TaskID: task.ID, Title: task.Title, Category: string(task.Category),
				Action: "owner_changed", Detail: oldOwner + " → " + template.Owner,
			})
		}
		task.UpdatedAt = now
		kept = append(kept, task)
	}

	for _, template := range templates {
		if existingKeys[template.Key] {
			continue
		}
		task := Task{
			ID: newID("tk_"), TemplateKey: template.Key,
			Title: template.Title, Description: template.Description,
			Category: template.Category, Owner: template.Owner, OwnerRole: template.OwnerRole,
			DueDate:    formatDate(start.AddDate(0, 0, template.OffsetDays)),
			OffsetDays: template.OffsetDays, Status: StatusPending,
			CreatedAt: now, UpdatedAt: now,
			OwnerHistory: []OwnerEvent{{
				At: now, To: template.Owner,
				Reason: "岗位变更为「" + position.Name + "」后新增任务", Actor: actor,
			}},
		}
		kept = append(kept, task)
		existingKeys[template.Key] = true
		impact.Added++
		impact.Affected = append(impact.Affected, AffectedTask{
			TaskID: task.ID, Title: task.Title, Category: string(task.Category),
			Action: "added", Detail: "新增岗位任务，负责人 " + task.Owner,
		})
	}

	sortGeneratedTasks(kept, templateOrder)
	checklist.Tasks = kept
	impact.Rescheduled += rescheduleTasks(checklist, templates, start, now, &impact)

	checklist.Position = position.Key
	checklist.PositionName = position.Name
	checklist.Department = position.Department
	checklist.StartDate = formatDate(start)
	checklist.UpdatedAt = now
	checklist.ModelSummary, checklist.ModelTips = mockAdvice(position, start, checklist.Tasks)

	impact.Summary = impactSummary(impact)
	log := buildImpactLog(position, start, oldPositionName, oldStartDate, actor, reason, now, impact)
	checklist.ChangeLogs = append(checklist.ChangeLogs, log)
	checklist.LatestImpactLog = log.ID
	return impact
}

func rescheduleTasks(checklist *Checklist, templates []TaskTemplate, start time.Time, at string, impact *Impact) int {
	taskByKey := make(map[string]*Task, len(checklist.Tasks))
	for index := range checklist.Tasks {
		if key := checklist.Tasks[index].TemplateKey; key != "" {
			taskByKey[key] = &checklist.Tasks[index]
		}
	}
	dueByKey := make(map[string]time.Time, len(templates))
	visiting := make(map[string]bool, len(templates))
	var schedule func(string) time.Time
	schedule = func(key string) time.Time {
		if due, ok := dueByKey[key]; ok {
			return due
		}
		task := taskByKey[key]
		if task == nil {
			return start
		}
		if task.Status == StatusCompleted {
			dueByKey[key] = time.Time{}
			return time.Time{}
		}
		if visiting[key] {
			return start
		}
		visiting[key] = true
		template, ok := templateByKeyIn(templates, key)
		if !ok {
			visiting[key] = false
			return start
		}
		due := start.AddDate(0, 0, template.OffsetDays)
		for _, dependency := range template.DependsOn {
			dependencyDue := schedule(dependency)
			if dependencyDue.After(due) {
				due = dependencyDue
			}
		}
		visiting[key] = false
		dueByKey[key] = due
		return due
	}

	changed := 0
	for _, template := range templates {
		task := taskByKey[template.Key]
		if task == nil || task.Status == StatusCompleted {
			continue
		}
		oldDue := task.DueDate
		due := schedule(template.Key)
		task.DueDate = formatDate(due)
		task.DependsOn = task.DependsOn[:0]
		for _, dependency := range template.DependsOn {
			if dependencyTask := taskByKey[dependency]; dependencyTask != nil {
				task.DependsOn = append(task.DependsOn, dependencyTask.ID)
			}
		}
		if oldDue != "" && oldDue != task.DueDate {
			changed++
			impact.Affected = append(impact.Affected, AffectedTask{
				TaskID: task.ID, Title: task.Title, Category: string(task.Category),
				Action: "rescheduled", Detail: "建议完成时间 " + oldDue + " → " + task.DueDate,
			})
		}
		task.UpdatedAt = at
	}
	return changed
}

func templateByKeyIn(templates []TaskTemplate, key string) (TaskTemplate, bool) {
	for _, template := range templates {
		if template.Key == key {
			return template, true
		}
	}
	return TaskTemplate{}, false
}

func sortGeneratedTasks(tasks []Task, order map[string]int) {
	// Keep manual tasks after the generated plan while preserving their relative order.
	generated := make([]Task, 0, len(tasks))
	manual := make([]Task, 0, len(tasks))
	for _, task := range tasks {
		if task.Manual {
			manual = append(manual, task)
		} else {
			generated = append(generated, task)
		}
	}
	for i := 1; i < len(generated); i++ {
		for j := i; j > 0; j-- {
			left, leftOK := order[generated[j-1].TemplateKey]
			right, rightOK := order[generated[j].TemplateKey]
			if !leftOK {
				left = len(order)
			}
			if !rightOK {
				right = len(order)
			}
			if left <= right {
				break
			}
			generated[j-1], generated[j] = generated[j], generated[j-1]
		}
	}
	copy(tasks, append(generated, manual...))
}

func impactSummary(impact Impact) string {
	parts := []string{}
	if impact.Rescheduled > 0 {
		parts = append(parts, fmt.Sprintf("重算 %d 个依赖任务", impact.Rescheduled))
	}
	if impact.OwnerChanged > 0 {
		parts = append(parts, fmt.Sprintf("调整 %d 个负责人", impact.OwnerChanged))
	}
	if impact.Added > 0 {
		parts = append(parts, fmt.Sprintf("新增 %d 个岗位任务", impact.Added))
	}
	if impact.Removed > 0 {
		parts = append(parts, fmt.Sprintf("移除 %d 个原岗位待办", impact.Removed))
	}
	if impact.Preserved > 0 {
		parts = append(parts, fmt.Sprintf("保留 %d 个已完成事项", impact.Preserved))
	}
	if len(parts) == 0 {
		return "岗位信息已更新，当前任务无需重排。"
	}
	return strings.Join(parts, "，") + "。"
}

func buildImpactLog(position Position, start time.Time, oldPositionName, oldStartDate, actor, reason, at string, impact Impact) ChangeLog {
	title := "入职安排已重算"
	if impact.PositionChanged && impact.DateChanged {
		title = "岗位与入职日期已变更"
	} else if impact.PositionChanged {
		title = "岗位已变更"
	} else if impact.DateChanged {
		title = "入职日期已变更"
	}
	if strings.TrimSpace(reason) == "" {
		reason = "管理员调整入职安排"
	}
	return ChangeLog{
		ID: newID("lg_"), Type: "rescheduled", Title: title, Summary: impact.Summary,
		Actor: actor, Reason: reason, At: at,
		FromPosition: oldPositionName, ToPosition: position.Name,
		FromStartDate: oldStartDate, ToStartDate: formatDate(start),
		Affected: impact.Affected, Preserved: impact.Preserved,
	}
}
