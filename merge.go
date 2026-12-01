package main

import (
	"net/http"
	"strings"
	"time"
)

func (s *server) handleMergeTasks(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TaskIDs []string `json:"task_ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	ids := uniqueSorted(input.TaskIDs)
	if len(ids) < 2 {
		writeError(w, http.StatusBadRequest, "请至少选择两个任务进行合并")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	tasks, ok := s.tasksByIDs(ids)
	if !ok {
		writeError(w, http.StatusNotFound, "部分任务不存在")
		return
	}

	sourceIDs := make([]string, 0)
	sourceMap := make(map[string]SourceRef)
	evidenceMap := make(map[string]Evidence)
	titles := make([]string, 0, len(tasks))
	backgrounds := make([]string, 0, len(tasks))
	statuses := make([]string, 0, len(tasks))
	mergeHistory := make([]MergeRecord, 0)
	dueAt := ""
	priority := "low"
	createdAt := s.now().Format(time.RFC3339)
	revision := 1

	for _, task := range tasks {
		titles = appendUnique(titles, task.Title)
		backgrounds = appendUnique(backgrounds, strings.TrimSpace(task.Background))
		statuses = append(statuses, task.Status)
		mergeHistory = append(mergeHistory, task.MergeHistory...)
		for _, source := range task.Sources {
			sourceIDs = append(sourceIDs, source.MessageID)
			sourceMap[source.MessageID] = source
		}
		for _, evidence := range task.Evidence {
			evidenceMap[evidence.MessageID+"\x00"+evidence.Quote] = evidence
		}
		if task.DueAt != "" && (dueAt == "" || task.DueAt < dueAt) {
			dueAt = task.DueAt
		}
		if priorityRank(task.Priority) > priorityRank(priority) {
			priority = task.Priority
		}
		if task.CreatedAt < createdAt {
			createdAt = task.CreatedAt
		}
		if task.Revision >= revision {
			revision = task.Revision + 1
		}
	}

	taskID := stableTaskID(sourceIDs)
	now := s.now().Format(time.RFC3339)
	title := strings.Join(titles, " / ")
	if len([]rune(title)) > 42 {
		title = string([]rune(title)[:41]) + "…"
	}
	status := "todo"
	if allStatus(statuses, "done") {
		status = "done"
	}
	merged := Task{
		ID:           taskID,
		Title:        title,
		DueAt:        dueAt,
		Background:   strings.Join(backgrounds, "\n\n---\n\n"),
		Priority:     normalizePriority(priority),
		Status:       status,
		Sources:      sortedSources(sourceMap),
		Evidence:     sortedEvidence(evidenceMap),
		Model:        mockModelName,
		CreatedAt:    createdAt,
		UpdatedAt:    now,
		Revision:     revision,
		MergeHistory: mergeHistory,
	}
	if previous, _, exists := s.store.task(taskID); exists {
		merged.CreatedAt = previous.CreatedAt
		if merged.Status != "done" {
			merged.Status = previous.Status
		}
		merged.MergeHistory = append(merged.MergeHistory, previous.MergeHistory...)
	}
	merged.MergeHistory = append(merged.MergeHistory, MergeRecord{TaskIDs: ids, MergedAt: now})

	removeIDs := map[string]bool{taskID: true}
	for _, id := range ids {
		removeIDs[id] = true
	}
	s.store.data.Tasks = removeTasks(s.store.data.Tasks, removeIDs)
	s.store.data.Tasks = append(s.store.data.Tasks, merged)
	if err := s.store.save(s.store.data); err != nil {
		writeError(w, http.StatusInternalServerError, "保存合并结果失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task":           merged,
		"merged_count":   len(tasks),
		"stable_task_id": taskID,
	})
}

func (s *server) handlePatchTask(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Status != "todo" && input.Status != "done" {
		writeError(w, http.StatusBadRequest, "任务状态必须为 todo 或 done")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	task, index, ok := s.store.task(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	task.Status = input.Status
	task.UpdatedAt = s.now().Format(time.RFC3339)
	task.Revision++
	s.store.data.Tasks[index] = task
	if err := s.store.save(s.store.data); err != nil {
		writeError(w, http.StatusInternalServerError, "保存任务失败")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *server) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := r.PathValue("id")
	_, index, ok := s.store.message(id)
	if !ok {
		writeError(w, http.StatusNotFound, "来源不存在")
		return
	}
	s.store.data.Messages = removeAt(s.store.data.Messages, index)
	now := s.now().Format(time.RFC3339)
	affected := 0
	for taskIndex := range s.store.data.Tasks {
		changed := false
		for sourceIndex := range s.store.data.Tasks[taskIndex].Sources {
			source := &s.store.data.Tasks[taskIndex].Sources[sourceIndex]
			if source.MessageID == id {
				source.Deleted = true
				source.DeletedAt = now
				changed = true
			}
		}
		if changed {
			s.store.data.Tasks[taskIndex].UpdatedAt = now
			s.store.data.Tasks[taskIndex].Revision++
			affected++
		}
	}
	if err := s.store.save(s.store.data); err != nil {
		writeError(w, http.StatusInternalServerError, "删除来源失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":       id,
		"archived_at":   now,
		"tasks_updated": affected,
	})
}

func appendUnique(items []string, value string) []string {
	if value == "" {
		return items
	}
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func priorityRank(value string) int {
	switch value {
	case "high":
		return 3
	case "normal":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}
