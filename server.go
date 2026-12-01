package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	store     *Store
	extractor *MockExtractor
	webDir    string
}

type StateResponse struct {
	Project Project           `json:"project"`
	Current *Revision         `json:"current"`
	Draft   Graph             `json:"draft"`
	Inputs  SourceInput       `json:"inputs"`
	History []RevisionSummary `json:"history"`
	LastRun *ExtractionRun    `json:"lastRun,omitempty"`
	Now     time.Time         `json:"now"`
}

type ExtractResponse struct {
	Draft  Graph         `json:"draft"`
	Inputs SourceInput   `json:"inputs"`
	Run    ExtractionRun `json:"run"`
	Diff   Diff          `json:"diff"`
}

type SavedResponse struct {
	Revision  *Revision `json:"revision"`
	Unchanged bool      `json:"unchanged"`
}

type APIError struct {
	Error    string    `json:"error"`
	Message  string    `json:"message"`
	Blockers []Blocker `json:"blockers,omitempty"`
	Diff     *Diff     `json:"diff,omitempty"`
}

func NewServer(store *Store, extractor *MockExtractor, webDir string) http.Handler {
	server := &Server{store: store, extractor: extractor, webDir: webDir}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", server.handleHealth)
	mux.HandleFunc("GET /api/state", server.handleState)
	mux.HandleFunc("POST /api/extract", server.handleExtract)
	mux.HandleFunc("GET /api/revisions", server.handleHistory)
	mux.HandleFunc("POST /api/revisions", server.handleSave)
	mux.HandleFunc("GET /api/revisions/{id}", server.handleRevision)
	mux.Handle("/", server.staticHandler())
	return loggingMiddleware(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	data := s.store.State()
	current := findRevision(data.Revisions, data.CurrentRevision)
	draft := Graph{}
	if data.Draft != nil {
		draft = *data.Draft
	} else if current != nil {
		draft = current.Graph
	}
	response := StateResponse{
		Project: data.Project,
		Current: current,
		Draft:   draft,
		Inputs:  data.Inputs,
		History: s.store.History(),
		Now:     time.Now().UTC(),
	}
	if len(data.ExtractionRuns) > 0 {
		last := data.ExtractionRuns[len(data.ExtractionRuns)-1]
		response.LastRun = &last
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleExtract(w http.ResponseWriter, r *http.Request) {
	var source SourceInput
	if err := decodeJSON(r, &source); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	source.Requirement = strings.TrimSpace(source.Requirement)
	source.TaskList = strings.TrimSpace(source.TaskList)
	source.Documents = strings.TrimSpace(source.Documents)
	if source.Requirement == "" {
		writeError(w, http.StatusBadRequest, "missing_requirement", "请填写需求描述")
		return
	}
	if source.TaskList == "" {
		writeError(w, http.StatusBadRequest, "missing_tasks", "请至少填写一项任务")
		return
	}
	if len(source.Requirement)+len(source.TaskList)+len(source.Documents) > 120000 {
		writeError(w, http.StatusRequestEntityTooLarge, "input_too_large", "提交内容过长")
		return
	}
	graph, run, diff, err := s.store.Extract(source, s.extractor)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "persist_failed", "无法保存提取结果")
		return
	}
	writeJSON(w, http.StatusOK, ExtractResponse{Draft: graph, Inputs: source, Run: run, Diff: diff})
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	var request struct {
		BaseRevisionID string `json:"baseRevisionId"`
		Graph          Graph  `json:"graph"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	result, err := s.store.SaveGraph(request.BaseRevisionID, request.Graph)
	if err != nil {
		switch {
		case errors.Is(err, ErrConflict):
			writeError(w, http.StatusConflict, "revision_conflict", "当前版本已变化，请刷新后重试")
		case errors.Is(err, ErrRevisionGone):
			writeError(w, http.StatusConflict, "no_revision", "当前项目还没有可用的版本基线")
		case errors.Is(err, ErrInvalidGraph):
			writeError(w, http.StatusBadRequest, "invalid_graph", err.Error())
		default:
			log.Printf("save graph: %v", err)
			writeError(w, http.StatusInternalServerError, "persist_failed", "版本保存失败")
		}
		return
	}
	if len(result.Blockers) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, APIError{
			Error:    "save_blocked",
			Message:  "保存被阻断：工作区存在需要先修正的问题",
			Blockers: result.Blockers,
			Diff:     result.Diff,
		})
		return
	}
	writeJSON(w, http.StatusOK, SavedResponse{Revision: result.Revision, Unchanged: result.Unchanged})
}

func (s *Server) handleHistory(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"history": s.store.History()})
}

func (s *Server) handleRevision(w http.ResponseWriter, r *http.Request) {
	revision, diff, ok := s.store.Revision(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "历史版本不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revision": revision, "diff": diff})
}

func (s *Server) staticHandler() http.Handler {
	files := http.FileServer(http.Dir(s.webDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-store")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		files.ServeHTTP(w, r)
	})
}

func findRevision(revisions []Revision, id string) *Revision {
	for i := range revisions {
		if revisions[i].ID == id {
			revision := cloneRevision(revisions[i])
			return &revision
		}
	}
	return nil
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求格式不正确: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("请求包含多余的 JSON 内容")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, APIError{Error: code, Message: message})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started).Round(time.Millisecond))
	})
}
