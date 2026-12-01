package service

import (
	"fmt"

	"briefgen/internal/model"
	"briefgen/internal/store"
)

func (s *Service) ListTasks() ([]model.Task, error) {
	var out []model.Task
	s.store.Read(func(db *store.DB) {
		out = append([]model.Task(nil), db.Tasks...)
	})
	return out, nil
}

// CreateTask 把一条建议落成待写任务，来源以快照形式保留。
func (s *Service) CreateTask(briefingID, suggestionID string) (model.Task, error) {
	var out model.Task
	err := s.store.WithLock(func(db *store.DB) error {
		b := findBriefing(db, briefingID)
		if b == nil {
			return ErrNotFound
		}
		var sug *model.Suggestion
		for i := range b.Suggestions {
			if b.Suggestions[i].ID == suggestionID {
				sug = &b.Suggestions[i]
				break
			}
		}
		if sug == nil {
			return fmt.Errorf("%w: 建议 %s 不存在", ErrValidation, suggestionID)
		}
		for _, task := range db.Tasks {
			if task.BriefingID == briefingID && task.SuggestionID == suggestionID &&
				task.Status == model.TaskPending {
				return fmt.Errorf("%w: 该建议已存在待写任务", ErrConflict)
			}
		}
		now := nowUTC()
		task := model.Task{
			ID:           s.store.NextID("task"),
			BriefingID:   briefingID,
			SuggestionID: suggestionID,
			Kind:         sug.Kind,
			Content:      sug.Content,
			Sources:      cloneRefs(sug.Sources),
			Status:       model.TaskPending,
			CreatedAt:    now,
		}
		db.Tasks = append(db.Tasks, task)
		out = task
		return nil
	})
	return out, err
}

// MergeTask 合并待写任务：任务标记为已合并，并触发所属简报重算。
func (s *Service) MergeTask(taskID, note string) (model.Task, error) {
	var out model.Task
	err := s.store.WithLock(func(db *store.DB) error {
		task := findTask(db, taskID)
		if task == nil {
			return ErrNotFound
		}
		if task.Status == model.TaskMerged {
			return fmt.Errorf("%w: 任务已合并，不能重复操作", ErrConflict)
		}
		now := nowUTC()
		task.Status = model.TaskMerged
		task.Note = note
		task.MergedAt = &now

		b := findBriefing(db, task.BriefingID)
		if b != nil {
			s.recomputeLocked(db, b, "task_merged")
		}
		out = *task
		return nil
	})
	return out, err
}
