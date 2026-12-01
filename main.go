package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"onboarding/internal/onboarding"
)

//go:embed web/*
var webFiles embed.FS

type server struct {
	service *onboarding.Service
}

func main() {
	dataPath := os.Getenv("ONBOARDING_DATA")
	if dataPath == "" {
		dataPath = "data/state.json"
	}
	service, err := onboarding.NewService(dataPath)
	if err != nil {
		log.Fatalf("initialize onboarding service: %v", err)
	}
	app := &server{service: service}

	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", app.handleHealth)
	mux.HandleFunc("GET /api/options", app.handleOptions)
	mux.HandleFunc("GET /api/checklists", app.handleList)
	mux.HandleFunc("POST /api/checklists", app.handleCreate)
	mux.HandleFunc("GET /api/checklists/{id}", app.handleGet)
	mux.HandleFunc("PUT /api/checklists/{id}/details", app.handleUpdateDetails)
	mux.HandleFunc("POST /api/checklists/{id}/tasks", app.handleAddTask)
	mux.HandleFunc("PATCH /api/checklists/{id}/tasks/{taskID}", app.handleUpdateTask)
	mux.HandleFunc("DELETE /api/checklists/{id}/tasks/{taskID}", app.handleDeleteTask)
	mux.Handle("GET /", http.FileServer(http.FS(assets)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           requestLogger(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("Onboarding checklist app listening on http://localhost:%s", port)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func (s *server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "model": "local-mock"})
}

func (s *server) handleOptions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"positions": s.service.Positions(),
		"team":      s.service.Team(),
	})
}

func (s *server) handleList(w http.ResponseWriter, _ *http.Request) {
	items, err := s.service.List()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var input onboarding.CreateChecklistInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, err)
		return
	}
	checklist, err := s.service.Create(input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"checklist": checklist})
}

func (s *server) handleGet(w http.ResponseWriter, r *http.Request) {
	checklist, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checklist": checklist})
}

func (s *server) handleUpdateDetails(w http.ResponseWriter, r *http.Request) {
	var input onboarding.UpdateChecklistInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, err)
		return
	}
	checklist, impact, err := s.service.UpdateDetails(r.PathValue("id"), input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checklist": checklist, "impact": impact})
}

func (s *server) handleAddTask(w http.ResponseWriter, r *http.Request) {
	var input onboarding.AddTaskInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, err)
		return
	}
	checklist, err := s.service.AddTask(r.PathValue("id"), input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"checklist": checklist})
}

func (s *server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	var input onboarding.UpdateTaskInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, err)
		return
	}
	checklist, err := s.service.UpdateTask(r.PathValue("id"), r.PathValue("taskID"), input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checklist": checklist})
}

func (s *server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Actor  string `json:"actor"`
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		if err := decodeBody(r, &input); err != nil {
			writeError(w, err)
			return
		}
	}
	checklist, err := s.service.DeleteTask(
		r.PathValue("id"), r.PathValue("taskID"), input.Actor, input.Reason,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"checklist": checklist})
}

func decodeBody(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		return errors.New("请求内容不是有效的 JSON")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, onboarding.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, onboarding.ErrValidation):
		status = http.StatusBadRequest
	}
	if status == http.StatusInternalServerError {
		log.Printf("request failed: %v", err)
		err = errors.New("服务器暂时无法处理请求")
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started).Round(time.Millisecond))
		}
	})
}
