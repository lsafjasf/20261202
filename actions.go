package main

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

type createTaskInput struct {
	Title        string   `json:"title"`
	DueAt        string   `json:"due_at"`
	Background   string   `json:"background"`
	Priority     string   `json:"priority"`
	SourceIDs    []string `json:"source_ids"`
	MergeTaskIDs []string `json:"merge_task_ids"`
}

func (s *server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var input createTaskInput
	if !decodeJSON(w, r, &input) {
		return
	}
	input.SourceIDs = uniqueSorted(input.SourceIDs)
	if len(input.SourceIDs) == 0 {
		writeError(w, http.StatusBadRequest, "任务必须关联至少一条来源")
		return
	}
	dueAt, ok := validateDay(input.DueAt)
	if !ok {
		writeError(w, http.StatusBadRequest, "截止时间格式应为 YYYY-MM-DD")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	messages, ok := s.messagesByIDs(input.SourceIDs)
	if !ok {
		writeError(w, http.StatusNotFound, "部分来源不存在或已删除")
		return
	}
	generated := buildDraft(messages, s.now())

	mergedIDs := append([]string(nil), input.MergeTaskIDs...)
	for _, task := range s.store.data.Tasks {
		for _, sourceID := range input.SourceIDs {
			if sourceIDInTask(task, sourceID) {
				mergedIDs = append(mergedIDs, task.ID)
				break
			}
		}
	}
	mergedIDs = uniqueSorted(mergedIDs)
	mergedTasks, ok := s.tasksByIDs(mergedIDs)
	if !ok {
		writeError(w, http.StatusNotFound, "待合并任务不存在")
		return
	}

	sourceIDs := append([]string(nil), input.SourceIDs...)
	for _, task := range mergedTasks {
		for _, source := range task.Sources {
			sourceIDs = append(sourceIDs, source.MessageID)
		}
	}
	taskID := stableTaskID(sourceIDs)
	now := s.now().Format(time.RFC3339)
	created := true
	previous, _, existed := s.store.task(taskID)

	task := Task{
		ID:         taskID,
		Title:      strings.TrimSpace(input.Title),
		DueAt:      dueAt,
		Background: strings.TrimSpace(input.Background),
		Priority:   normalizePriority(input.Priority),
		Status:     "todo",
		Model:      mockModelName,
		CreatedAt:  now,
		UpdatedAt:  now,
		Revision:   1,
	}
	if task.Title == "" {
		task.Title = generated.Title
	}
	if task.Background == "" {
		task.Background = generated.Background
	}
	if existed {
		created = false
		task.CreatedAt = previous.CreatedAt
		task.Status = previous.Status
		task.Revision = previous.Revision + 1
		task.MergeHistory = append([]MergeRecord(nil), previous.MergeHistory...)
	}

	sourceMap := make(map[string]SourceRef)
	evidenceMap := make(map[string]Evidence)
	statuses := make([]string, 0, len(mergedTasks))
	for _, old := range mergedTasks {
		for _, source := range old.Sources {
			sourceMap[source.MessageID] = source
		}
		for _, evidence := range old.Evidence {
			evidenceMap[evidence.MessageID+"\x00"+evidence.Quote] = evidence
		}
		statuses = append(statuses, old.Status)
		if task.Revision <= old.Revision {
			task.Revision = old.Revision + 1
		}
		if old.CreatedAt < task.CreatedAt {
			task.CreatedAt = old.CreatedAt
		}
	}
	for _, source := range generated.Sources {
		sourceMap[source.MessageID] = source
	}
	for _, evidence := range generated.Evidence {
		evidenceMap[evidence.MessageID+"\x00"+evidence.Quote] = evidence
	}

	task.Sources = sortedSources(sourceMap)
	task.Evidence = sortedEvidence(evidenceMap)
	if len(mergedTasks) > 0 {
		created = false
		task.MergeHistory = append(task.MergeHistory, MergeRecord{TaskIDs: mergedIDs, MergedAt: now})
		if len(statuses) > 0 && allStatus(statuses, "done") {
			task.Status = "done"
		}
	}

	removeIDs := map[string]bool{taskID: true}
	for _, id := range mergedIDs {
		removeIDs[id] = true
	}
	s.store.data.Tasks = removeTasks(s.store.data.Tasks, removeIDs)
	s.store.data.Tasks = append(s.store.data.Tasks, task)
	if err := s.store.save(s.store.data); err != nil {
		writeError(w, http.StatusInternalServerError, "保存任务失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task":             task,
		"created":          created,
		"merged_task_ids":  mergedIDs,
		"stable_source_id": stableTaskID(input.SourceIDs),
	})
}

func sourceIDInTask(task Task, sourceID string) bool {
	for _, source := range task.Sources {
		if source.MessageID == sourceID {
			return true
		}
	}
	return false
}

func (s *server) tasksByIDs(ids []string) ([]Task, bool) {
	seen := make(map[string]Task, len(ids))
	for _, id := range ids {
		task, _, ok := s.store.task(id)
		if !ok {
			return nil, false
		}
		seen[id] = task
	}
	result := make([]Task, 0, len(seen))
	for _, task := range seen {
		result = append(result, task)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, true
}

func sortedSources(sourceMap map[string]SourceRef) []SourceRef {
	result := make([]SourceRef, 0, len(sourceMap))
	for _, source := range sourceMap {
		result = append(result, source)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].OccurredAt == result[j].OccurredAt {
			return result[i].MessageID < result[j].MessageID
		}
		return result[i].OccurredAt < result[j].OccurredAt
	})
	return result
}

func sortedEvidence(evidenceMap map[string]Evidence) []Evidence {
	result := make([]Evidence, 0, len(evidenceMap))
	for _, evidence := range evidenceMap {
		result = append(result, evidence)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].MessageID == result[j].MessageID {
			return result[i].Quote < result[j].Quote
		}
		return result[i].MessageID < result[j].MessageID
	})
	return result
}

func allStatus(statuses []string, value string) bool {
	for _, status := range statuses {
		if status != value {
			return false
		}
	}
	return true
}

func removeTasks(tasks []Task, removeIDs map[string]bool) []Task {
	result := make([]Task, 0, len(tasks))
	for _, task := range tasks {
		if !removeIDs[task.ID] {
			result = append(result, task)
		}
	}
	return result
}
