package alignment

import (
	"errors"
	"time"

	"reqbreak/internal/mockmodel"
	"reqbreak/internal/model"
)

// MergeTasks 把多个任务合并到第一个任务上，保留负责人、进度与已确认验收条件。
func MergeTasks(ws *model.Workspace, ids []string, newTitle string) (model.Task, error) {
	if len(ids) < 2 {
		return model.Task{}, errors.New("至少选择两个任务进行合并")
	}
	byID := map[string]*model.Task{}
	var ordered []*model.Task
	for i := range ws.Tasks {
		byID[ws.Tasks[i].ID] = &ws.Tasks[i]
	}
	for _, id := range ids {
		t, ok := byID[id]
		if !ok || t.Deleted {
			return model.Task{}, errors.New("任务不存在或已删除: " + id)
		}
		ordered = append(ordered, t)
	}

	survivor := ordered[0]
	now := time.Now().UTC().Format(time.RFC3339)
	allDone, anyProgress := true, false
	criteriaSeen := map[string]bool{}
	mergedCriteria := append([]model.Criterion{}, survivor.Criteria...)
	for _, c := range survivor.Criteria {
		criteriaSeen[c.ID] = true
	}
	lineage := append([]string{}, survivor.Lineage...)
	lineageSeen := map[string]bool{}
	for _, k := range lineage {
		lineageSeen[k] = true
	}

	for _, t := range ordered[1:] {
		if t.Status != model.StatusDone {
			allDone = false
		}
		if t.Status != model.StatusTodo {
			anyProgress = true
		}
		if survivor.Owner == "" && t.Owner != "" {
			survivor.Owner = t.Owner
		}
		for _, c := range t.Criteria {
			if !criteriaSeen[c.ID] {
				criteriaSeen[c.ID] = true
				mergedCriteria = append(mergedCriteria, c)
			}
		}
		if !lineageSeen[t.ItemKey] {
			lineageSeen[t.ItemKey] = true
			lineage = append(lineage, t.ItemKey)
		}
		t.Deleted = true
		t.UpdatedAt = now
	}
	if survivor.Status != model.StatusDone {
		allDone = false
	}

	if newTitle != "" {
		survivor.Title = newTitle
		survivor.TitleEdited = true
	}
	if allDone {
		survivor.Status = model.StatusDone
	} else if anyProgress || survivor.Status == model.StatusInProgress {
		survivor.Status = model.StatusInProgress
	}
	survivor.Criteria = mergedCriteria
	survivor.Lineage = lineage
	survivor.UpdatedAt = now
	return *survivor, nil
}

// ResolveConflict 处理一条冲突：keep 保留当前内容，accept 采纳模型建议。
func ResolveConflict(ws *model.Workspace, conflictID, resolution string) error {
	idx := -1
	for i := range ws.Conflicts {
		if ws.Conflicts[i].ID == conflictID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("冲突不存在")
	}
	conflict := &ws.Conflicts[idx]
	if conflict.Resolved {
		return errors.New("冲突已解决")
	}
	task := findTask(ws, conflict.TaskID)
	if task == nil {
		return errors.New("关联任务不存在")
	}

	switch conflict.Kind {
	case "title_change":
		if resolution == "accept" {
			task.Title = conflict.Proposed
			task.TitleEdited = true
		}
	case "criteria_change":
		if resolution == "accept" {
			applyModelCriteria(ws, task)
		}
	case "obsolete_done":
		if resolution == "keep" {
			task.Lifecycle = model.LifecycleActive
		}
	}
	conflict.Resolved = true
	conflict.Resolution = resolution
	return nil
}

func applyModelCriteria(ws *model.Workspace, task *model.Task) {
	for _, item := range ws.Requirement.Items {
		if item.Key != task.ItemKey {
			continue
		}
		generated := mockmodel.GenerateTasks([]model.RequirementItem{item}, ws.Requirement.RawText, &ws.Seq)
		for _, gen := range generated {
			if gen.Type == task.Type {
				task.Criteria = mergeCriteria(task.Criteria, gen.Criteria)
				return
			}
		}
	}
}

func findTask(ws *model.Workspace, id string) *model.Task {
	for i := range ws.Tasks {
		if ws.Tasks[i].ID == id {
			return &ws.Tasks[i]
		}
	}
	return nil
}
