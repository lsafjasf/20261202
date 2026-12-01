package alignment

import (
	"fmt"
	"sort"
	"time"

	"reqbreak/internal/mockmodel"
	"reqbreak/internal/model"
)

// Revise 用新版需求文本对工作区做对齐修订。
// 直接按稳定标识对齐；未命中的条目按签名包含关系识别拆分/合并/重构；
// 已完成任务的内容改动只生成冲突，绝不静默覆盖。
func Revise(ws *model.Workspace, rawText string) model.RevisionReport {
	now := time.Now().UTC().Format(time.RFC3339)
	newItems := mockmodel.Parse(rawText)
	from := ws.Requirement.Version
	report := model.RevisionReport{
		FromVersion: from,
		ToVersion:   from + 1,
		CreatedAt:   now,
		Added:       []string{},
		Removed:     []string{},
		Split:       []string{},
		Merged:      []string{},
		Conflicts:   []string{},
		Notes:       []string{},
	}

	newByKey := map[string]model.RequirementItem{}
	for _, it := range newItems {
		newByKey[it.Key] = it
	}
	oldByKey := map[string]model.RequirementItem{}
	for _, it := range ws.Requirement.Items {
		oldByKey[it.Key] = it
	}

	// 1. 直接命中的稳定标识。
	matched := map[string]bool{}
	for _, old := range ws.Requirement.Items {
		if next, ok := newByKey[old.Key]; ok {
			matched[old.Key] = true
			reconcileDirect(ws, old, next, &report, now)
		}
	}

	// 2. 未命中条目做包含关系分组。
	var unmatchedOld, unmatchedNew []model.RequirementItem
	for _, it := range ws.Requirement.Items {
		if !matched[it.Key] {
			unmatchedOld = append(unmatchedOld, it)
		}
	}
	for _, it := range newItems {
		if !matched[it.Key] {
			unmatchedNew = append(unmatchedNew, it)
		}
	}

	handledOld, handledNew := handleComponents(ws, unmatchedOld, unmatchedNew, &report, now)

	// 3. 纯新增条目。
	for _, it := range unmatchedNew {
		if handledNew[it.Key] {
			continue
		}
		report.Added = append(report.Added, it.Key)
		ws.Tasks = append(ws.Tasks, mockmodel.GenerateTasks([]model.RequirementItem{it}, rawText, &ws.Seq)...)
	}

	// 4. 消失的旧条目不删除，标记 obsolete；已完成的产生冲突。
	for _, it := range unmatchedOld {
		if handledOld[it.Key] {
			continue
		}
		report.Removed = append(report.Removed, it.Key)
		markObsolete(ws, it, &report, now)
	}

	// 5. 刷新需求版本与报告。
	ws.Requirement = model.Requirement{
		Version:   from + 1,
		RawText:   rawText,
		Items:     newItems,
		UpdatedAt: now,
	}
	sort.Strings(report.Added)
	sort.Strings(report.Removed)
	sort.Strings(report.Split)
	sort.Strings(report.Merged)
	sort.Strings(report.Conflicts)
	ws.Reports = append(ws.Reports, report)
	return report
}

func addConflict(ws *model.Workspace, c model.Conflict, report *model.RevisionReport) {
	c.ID = fmt.Sprintf("CF%d", nextSeq(ws))
	c.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	ws.Conflicts = append(ws.Conflicts, c)
	report.Conflicts = append(report.Conflicts, c.ID)
}

func nextSeq(ws *model.Workspace) int {
	ws.Seq++
	return ws.Seq
}

func tasksOf(ws *model.Workspace, key string) []*model.Task {
	var out []*model.Task
	for i := range ws.Tasks {
		if ws.Tasks[i].ItemKey == key {
			out = append(out, &ws.Tasks[i])
		}
	}
	return out
}
