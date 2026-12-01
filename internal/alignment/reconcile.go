package alignment

import (
	"strings"

	"reqbreak/internal/mockmodel"
	"reqbreak/internal/model"
)

// reconcileDirect 处理稳定标识相同的条目。
func reconcileDirect(ws *model.Workspace, old, next model.RequirementItem, report *model.RevisionReport, now string) {
	generated := mockmodel.GenerateTasks([]model.RequirementItem{next}, ws.Requirement.RawText, &ws.Seq)
	genByType := map[string]model.Task{}
	for _, t := range generated {
		genByType[t.Type] = t
	}
	for _, task := range tasksOf(ws, old.Key) {
		gen := genByType[task.Type]
		if task.Deleted {
			continue
		}
		if task.Status == model.StatusDone {
			// 已完成任务冻结：任何模型侧内容变化都转为冲突。
			if !task.TitleEdited && task.Title != gen.Title {
				addConflict(ws, model.Conflict{
					TaskID: task.ID, ItemKey: old.Key, Kind: "title_change",
					Current: task.Title, Proposed: gen.Title,
				}, report)
			}
			if diff := criteriaDiff(task.Criteria, gen.Criteria); diff != "" {
				addConflict(ws, model.Conflict{
					TaskID: task.ID, ItemKey: old.Key, Kind: "criteria_change",
					Current: diff, Proposed: joinCriteria(gen.Criteria),
				}, report)
			}
			task.UpdatedAt = now
			continue
		}
		if !task.TitleEdited {
			task.Title = gen.Title
		}
		task.MissingInfo = append([]string{}, gen.MissingInfo...)
		task.Criteria = mergeCriteria(task.Criteria, gen.Criteria)
		task.SourceModel = gen.SourceModel
		task.UpdatedAt = now
	}
}

// handleComponents 处理拆分/合并/重构分量，返回已处理的新旧 key 集合。
func handleComponents(ws *model.Workspace, olds, news []model.RequirementItem, report *model.RevisionReport, now string) (map[string]bool, map[string]bool) {
	handledOld, handledNew := map[string]bool{}, map[string]bool{}
	for _, comp := range buildComponents(olds, news) {
		oldKeys := sortedKeys(comp.oldKeys)
		newKeys := sortedKeys(comp.newKeys)
		for _, k := range oldKeys {
			handledOld[k] = true
		}
		for _, k := range newKeys {
			handledNew[k] = true
		}

		switch {
		case len(oldKeys) == 1 && len(newKeys) > 1:
			report.Split = append(report.Split, oldKeys[0])
		case len(oldKeys) > 1 && len(newKeys) == 1:
			report.Merged = append(report.Merged, strings.Join(oldKeys, "+"))
		case len(oldKeys) == 1 && len(newKeys) == 1:
			report.Notes = append(report.Notes,
				"条目内容演化："+oldKeys[0]+" -> "+newKeys[0])
		default:
			report.Notes = append(report.Notes,
				"条目重构：旧 "+strings.Join(oldKeys, ", ")+" -> 新 "+strings.Join(newKeys, ", "))
		}

		// 父条目任务标记 superseded，保留负责人/进度/已确认验收条件。
		for _, ok := range oldKeys {
			for _, task := range tasksOf(ws, ok) {
				task.Lifecycle = model.LifecycleSuperseded
				task.UpdatedAt = now
			}
		}

		// 新条目生成任务，并沿血缘继承。
		var fresh []model.Task
		for _, nk := range newKeys {
			item := findItem(news, nk)
			fresh = append(fresh, mockmodel.GenerateTasks([]model.RequirementItem{item}, ws.Requirement.RawText, &ws.Seq)...)
		}
		parents := collectParentTasks(ws, oldKeys)
		for i := range fresh {
			inherit(&fresh[i], parents, now)
		}
		ws.Tasks = append(ws.Tasks, fresh...)
	}
	return handledOld, handledNew
}

func markObsolete(ws *model.Workspace, item model.RequirementItem, report *model.RevisionReport, now string) {
	for _, task := range tasksOf(ws, item.Key) {
		task.Lifecycle = model.LifecycleObsolete
		task.UpdatedAt = now
		if task.Status == model.StatusDone && !task.Deleted {
			addConflict(ws, model.Conflict{
				TaskID: task.ID, ItemKey: item.Key, Kind: "obsolete_done",
				Current: task.Title, Proposed: "该条目已在新版本中移除",
			}, report)
		}
	}
}

// inherit 让新任务从父任务集合继承负责人、进度和已确认验收条件。
func inherit(dst *model.Task, parents []model.Task, now string) {
	dst.Lineage = append(dst.Lineage, lineageKeys(parents)...)
	for _, p := range parents {
		if p.Type != dst.Type {
			continue
		}
		if dst.Owner == "" && p.Owner != "" {
			dst.Owner = p.Owner
		}
		if p.Status == model.StatusDone {
			// 拆分后子任务不自动完成，只保留继承的负责人并提示人工确认。
			dst.Status = model.StatusTodo
		} else if p.Status == model.StatusInProgress && dst.Status == model.StatusTodo {
			dst.Status = model.StatusInProgress
		}
		for _, c := range p.Criteria {
			if c.Confirmed {
				dst.Criteria = append(dst.Criteria, model.Criterion{
					ID: c.ID + ":from:" + p.ItemKey, Text: c.Text, Confirmed: true,
				})
			}
		}
	}
	dst.UpdatedAt = now
}

func collectParentTasks(ws *model.Workspace, keys []string) []model.Task {
	var out []model.Task
	for _, k := range keys {
		for _, t := range tasksOf(ws, k) {
			// 软删任务仍是血缘来源（例如用户手动合并后的被并入项），
			// 其负责人、进度与已确认验收条件需要继续传递。
			out = append(out, *t)
		}
	}
	return out
}

// mergeCriteria 以确定性 ID 对齐：保留已确认条件，新增模型条件，丢弃失效的未确认条件。
func mergeCriteria(old, generated []model.Criterion) []model.Criterion {
	oldByID := map[string]model.Criterion{}
	for _, c := range old {
		oldByID[c.ID] = c
	}
	out := make([]model.Criterion, 0, len(generated))
	for _, gen := range generated {
		if prev, ok := oldByID[gen.ID]; ok {
			gen.Confirmed = prev.Confirmed
		}
		out = append(out, gen)
	}
	// 模型已不再给出的条件，若已确认则继续保留。
	genIDs := map[string]bool{}
	for _, c := range generated {
		genIDs[c.ID] = true
	}
	for _, c := range old {
		if c.Confirmed && !genIDs[c.ID] {
			out = append(out, c)
		}
	}
	return out
}

func criteriaDiff(old, generated []model.Criterion) string {
	oldByID := map[string]model.Criterion{}
	for _, c := range old {
		oldByID[c.ID] = c
	}
	var diffs []string
	for _, gen := range generated {
		prev, ok := oldByID[gen.ID]
		if !ok || prev.Text != gen.Text {
			diffs = append(diffs, gen.Text)
		}
	}
	return strings.Join(diffs, "；")
}

func joinCriteria(cs []model.Criterion) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = c.Text
	}
	return strings.Join(parts, "；")
}

func lineageKeys(tasks []model.Task) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range tasks {
		if !seen[t.ItemKey] {
			seen[t.ItemKey] = true
			out = append(out, t.ItemKey)
		}
	}
	return out
}

func findItem(items []model.RequirementItem, key string) model.RequirementItem {
	for _, it := range items {
		if it.Key == key {
			return it
		}
	}
	return model.RequirementItem{Key: key}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return sortStrings(out)
}
