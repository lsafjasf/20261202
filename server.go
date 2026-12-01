package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type server struct {
	mu     sync.RWMutex
	store  *store
	now    func() time.Time
	static http.Handler
}

type taskSummary struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	DueAt       string `json:"due_at"`
	SourceCount int    `json:"source_count"`
}

type draftResponse struct {
	ID           string        `json:"id"`
	Model        string        `json:"model"`
	Title        string        `json:"title"`
	DueAt        string        `json:"due_at"`
	Background   string        `json:"background"`
	Priority     string        `json:"priority"`
	Sources      []SourceRef   `json:"sources"`
	Evidence     []Evidence    `json:"evidence"`
	ExistingTask *taskSummary  `json:"existing_task,omitempty"`
	RelatedTasks []taskSummary `json:"related_tasks,omitempty"`
}

func newServer(dataPath string) (*server, error) {
	st, err := loadStore(dataPath)
	if errors.Is(err, os.ErrNotExist) {
		st = &store{path: dataPath}
		if err := st.save(seedData()); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	app := &server{
		store: st,
		now:   func() time.Time { return time.Now() },
	}
	app.static = http.FileServer(http.FS(webAssets()))
	app.routes()
	return app, nil
}

func (s *server) routes() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("POST /api/drafts", s.handleDraft)
	mux.HandleFunc("POST /api/tasks", s.handleCreateTask)
	mux.HandleFunc("POST /api/tasks/merge", s.handleMergeTasks)
	mux.HandleFunc("PATCH /api/tasks/{id}", s.handlePatchTask)
	mux.HandleFunc("DELETE /api/messages/{id}", s.handleDeleteMessage)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("/", s.static)
	s.static = mux
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.static.ServeHTTP(w, r)
}

func (s *server) handleState(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	messages := append([]Message(nil), s.store.data.Messages...)
	sort.Slice(messages, func(i, j int) bool {
		return messages[i].OccurredAt > messages[j].OccurredAt
	})
	tasks := append([]Task(nil), s.store.data.Tasks...)
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].Status != tasks[j].Status {
			return tasks[i].Status < tasks[j].Status
		}
		return tasks[i].DueAt < tasks[j].DueAt
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"messages":        messages,
		"tasks":           tasks,
		"stats":           map[string]int{"inbox": len(messages), "tasks": activeTaskCount(tasks)},
		"model":           mockModelName,
		"generated_at":    s.now().Format(time.RFC3339),
		"storage_version": s.store.data.Version,
	})
}

func (s *server) handleDraft(w http.ResponseWriter, r *http.Request) {
	var input struct {
		MessageIDs []string `json:"message_ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	ids := uniqueSorted(input.MessageIDs)
	if len(ids) == 0 {
		writeError(w, http.StatusBadRequest, "请至少选择一条消息")
		return
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	messages, ok := s.messagesByIDs(ids)
	if !ok {
		writeError(w, http.StatusNotFound, "部分来源不存在或已删除")
		return
	}
	generated := buildDraft(messages, s.now())
	taskID := stableTaskID(ids)
	response := draftResponse{
		ID:         taskID,
		Model:      mockModelName,
		Title:      generated.Title,
		DueAt:      generated.DueAt,
		Background: generated.Background,
		Priority:   generated.Priority,
		Sources:    generated.Sources,
		Evidence:   generated.Evidence,
	}
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	for _, task := range s.store.data.Tasks {
		if task.ID == taskID {
			summary := summarizeTask(task)
			response.ExistingTask = &summary
			response.Title = task.Title
			response.DueAt = task.DueAt
			response.Background = task.Background
			response.Priority = task.Priority
			continue
		}
		if taskSharesSources(task, selected) {
			response.RelatedTasks = append(response.RelatedTasks, summarizeTask(task))
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *server) messagesByIDs(ids []string) ([]Message, bool) {
	byID := make(map[string]Message, len(s.store.data.Messages))
	for _, message := range s.store.data.Messages {
		byID[message.ID] = message
	}
	messages := make([]Message, 0, len(ids))
	for _, id := range ids {
		message, ok := byID[id]
		if !ok {
			return nil, false
		}
		messages = append(messages, message)
	}
	sort.Slice(messages, func(i, j int) bool {
		if messages[i].OccurredAt == messages[j].OccurredAt {
			return messages[i].ID < messages[j].ID
		}
		return messages[i].OccurredAt < messages[j].OccurredAt
	})
	return messages, true
}

func summarizeTask(task Task) taskSummary {
	return taskSummary{ID: task.ID, Title: task.Title, DueAt: task.DueAt, SourceCount: len(task.Sources)}
}

func taskSharesSources(task Task, ids map[string]bool) bool {
	for _, source := range task.Sources {
		if ids[source.MessageID] {
			return true
		}
	}
	return false
}

func activeTaskCount(tasks []Task) int {
	count := 0
	for _, task := range tasks {
		if task.Status != "done" {
			count++
		}
	}
	return count
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return false
	}
	return true
}

func normalizePriority(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "high", "normal", "low":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "normal"
	}
}

func validateDay(value string) (string, bool) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return "", false
	}
	return parsed.Format("2006-01-02"), true
}
