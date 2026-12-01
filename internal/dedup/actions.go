package dedup

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"duplicate-todos/internal/store"
)

var (
	ErrGroupNotFound = errors.New("duplicate group not found")
	ErrAlreadyMerged = errors.New("group is already merged")
	ErrMergeBlocked  = errors.New("merge blocked by compatibility rules")
	ErrNotMerged     = errors.New("group has not been merged")
)

func timeNow() time.Time { return time.Now().UTC() }

// Merge 合并组内任务：原任务标记为 merged 并保留快照，可完整拆分还原。
func (s *Service) Merge(groupID string) (*store.Task, error) {
	var merged *store.Task
	err := s.store.Mutate(func(d *store.Database) error {
		idx := findGroup(d.Groups, groupID)
		if idx < 0 {
			return ErrGroupNotFound
		}
		group := &d.Groups[idx]
		if group.Status == store.StatusMerged {
			return ErrAlreadyMerged
		}
		if !group.Suggestion.CanMerge {
			return ErrMergeBlocked
		}

		byID := map[string]store.Task{}
		for _, t := range d.Tasks {
			byID[t.ID] = t
		}
		members := make([]store.Task, 0, len(group.TaskIDs))
		for _, id := range group.TaskIDs {
			t, ok := byID[id]
			if !ok || t.Status == "merged" {
				return fmt.Errorf("task %s unavailable for merge", id)
			}
			members = append(members, t)
		}

		newTask := buildMergedTask(members, group)
		record := store.MergeRecord{
			GroupID:    group.ID,
			MergedTask: newTask,
			Originals:  append([]store.Task{}, members...),
			MergedAt:   timeNow().Format(time.RFC3339),
		}

		for i := range d.Tasks {
			for _, id := range group.TaskIDs {
				if d.Tasks[i].ID == id {
					d.Tasks[i].Status = "merged"
					d.Tasks[i].UpdatedAt = timeNow().Format(time.RFC3339)
				}
			}
		}
		d.Tasks = append(d.Tasks, newTask)
		d.MergeRecords = append(d.MergeRecords, record)

		group.Status = store.StatusMerged
		group.MergedTaskID = newTask.ID
		group.UpdatedAt = timeNow().Format(time.RFC3339)
		merged = &newTask
		return nil
	})
	if err != nil {
		return nil, err
	}
	return merged, nil
}

// UndoMerge 完整拆分：删除合并产物，恢复所有原始任务及其字段。
func (s *Service) UndoMerge(groupID string) error {
	return s.store.Mutate(func(d *store.Database) error {
		idx := findGroup(d.Groups, groupID)
		if idx < 0 {
			return ErrGroupNotFound
		}
		group := &d.Groups[idx]
		if group.Status != store.StatusMerged || group.MergedTaskID == "" {
			return ErrNotMerged
		}

		recordIdx := -1
		var record store.MergeRecord
		for i, r := range d.MergeRecords {
			if r.GroupID == groupID {
				recordIdx, record = i, r
			}
		}
		if recordIdx < 0 {
			return errors.New("merge record missing, cannot undo")
		}

		keptTasks := d.Tasks[:0]
		for _, t := range d.Tasks {
			if t.ID != group.MergedTaskID {
				keptTasks = append(keptTasks, t)
			}
		}
		d.Tasks = keptTasks

		restore := map[string]store.Task{}
		for _, orig := range record.Originals {
			orig.Status = "active"
			orig.UpdatedAt = timeNow().Format(time.RFC3339)
			restore[orig.ID] = orig
		}
		for i := range d.Tasks {
			if orig, ok := restore[d.Tasks[i].ID]; ok {
				d.Tasks[i] = orig
			}
		}
		for _, id := range group.TaskIDs {
			if _, ok := findTask(d.Tasks, id); !ok {
				d.Tasks = append(d.Tasks, restore[id])
			}
		}

		d.MergeRecords = append(d.MergeRecords[:recordIdx], d.MergeRecords[recordIdx+1:]...)
		group.Status = store.StatusPending
		group.MergedTaskID = ""
		group.UpdatedAt = timeNow().Format(time.RFC3339)
		return nil
	})
}

// Keep 保留组内任务，不做合并；Rescan 时该决定会沿用。
func (s *Service) Keep(groupID string) error {
	return s.setStatus(groupID, store.StatusKept)
}

// Ignore 把组标记为不重复；Rescan 时该决定会沿用。
func (s *Service) Ignore(groupID string) error {
	return s.setStatus(groupID, store.StatusIgnored)
}

// Reset 清除保留/忽略标记，让组重新进入待处理列表。
func (s *Service) Reset(groupID string) error {
	return s.setStatus(groupID, store.StatusPending)
}

func (s *Service) setStatus(groupID, status string) error {
	return s.store.Mutate(func(d *store.Database) error {
		idx := findGroup(d.Groups, groupID)
		if idx < 0 {
			return ErrGroupNotFound
		}
		if d.Groups[idx].Status == store.StatusMerged {
			return ErrAlreadyMerged
		}
		d.Groups[idx].Status = status
		d.Groups[idx].UpdatedAt = timeNow().Format(time.RFC3339)
		return nil
	})
}

func buildMergedTask(members []store.Task, group *store.DuplicateGroup) store.Task {
	sort.Slice(members, func(i, j int) bool { return members[i].ID < members[j].ID })
	primary := members[0]
	for _, m := range members {
		if len([]rune(m.Context)) > len([]rune(primary.Context)) {
			primary = m
		}
	}

	projects := uniqueProjects(members)
	assigneeSet := map[string]bool{}
	var assignees []string
	for _, m := range members {
		for _, a := range m.Assignees {
			a = strings.TrimSpace(a)
			if a != "" && !assigneeSet[a] {
				assigneeSet[a] = true
				assignees = append(assignees, a)
			}
		}
	}

	contextParts := []string{primary.Context}
	for _, m := range members {
		if m.ID == primary.ID || m.Context == primary.Context {
			continue
		}
		contextParts = append(contextParts, fmt.Sprintf("[来自 %s] %s", m.Project, m.Context))
	}

	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ID)
	}

	now := timeNow().Format(time.RFC3339)
	return store.Task{
		ID:          "task-" + shortID(),
		Title:       group.Suggestion.SuggestedTitle,
		Context:     strings.Join(contextParts, "\n"),
		Project:     strings.Join(projects, " + "),
		Assignees:   assignees,
		DueDate:     primary.DueDate,
		Status:      "active",
		CreatedAt:   now,
		UpdatedAt:   now,
		MergedFrom:  ids,
		SourceTitle: primary.Title,
	}
}

func findGroup(groups []store.DuplicateGroup, id string) int {
	for i := range groups {
		if groups[i].ID == id {
			return i
		}
	}
	return -1
}

func findTask(tasks []store.Task, id string) (store.Task, bool) {
	for _, t := range tasks {
		if t.ID == id {
			return t, true
		}
	}
	return store.Task{}, false
}
