// Package api wires the JSON store, local mock model and embedded web
// assets into the HTTP API and the static frontend.
package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"time"

	"csvquality/internal/mock"
	"csvquality/internal/model"
	"csvquality/internal/store"
)

// Server holds the dependencies for all handlers.
type Server struct {
	store *store.Store
	model *mock.Model
	webFS fs.FS
	now   func() time.Time
}

// New creates an API server.
func New(st *store.Store, mm *mock.Model, webFS fs.FS) *Server {
	return &Server{store: st, model: mm, webFS: webFS, now: time.Now}
}

// Handler builds the routed http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/mock/info", s.handleMockInfo)
	mux.HandleFunc("POST /api/mock/insight", s.handleMockInsight)
	mux.HandleFunc("POST /api/mock/summary", s.handleMockSummary)
	mux.HandleFunc("GET /api/model-calls", s.handleModelCalls)
	mux.HandleFunc("POST /api/admin/reset", s.handleReset)

	mux.HandleFunc("GET /api/datasets", s.handleListDatasets)
	mux.HandleFunc("POST /api/datasets", s.handleCreateDataset)
	mux.HandleFunc("GET /api/datasets/{id}", s.handleGetDataset)
	mux.HandleFunc("POST /api/datasets/{id}/reimport", s.handleReimport)
	mux.HandleFunc("PUT /api/datasets/{id}/mapping", s.handleCommitMapping)
	mux.HandleFunc("PUT /api/datasets/{id}/fields/{fieldId}", s.handleUpdateField)

	mux.HandleFunc("GET /api/datasets/{id}/rules", s.handleListRules)
	mux.HandleFunc("POST /api/datasets/{id}/rules", s.handleCreateRule)
	mux.HandleFunc("PUT /api/datasets/{id}/rules/{ruleId}", s.handleUpdateRule)
	mux.HandleFunc("DELETE /api/datasets/{id}/rules/{ruleId}", s.handleDeleteRule)
	mux.HandleFunc("POST /api/datasets/{id}/run", s.handleRun)
	mux.HandleFunc("GET /api/datasets/{id}/run-plan", s.handleRunPlan)

	mux.HandleFunc("GET /api/datasets/{id}/issues", s.handleListIssues)
	mux.HandleFunc("POST /api/datasets/{id}/issues/ignore-bulk", s.handleBulkIgnore)
	mux.HandleFunc("POST /api/datasets/{id}/issues/{key}/ignore", s.handleIgnoreIssue)
	mux.HandleFunc("POST /api/datasets/{id}/issues/{key}/unignore", s.handleUnignoreIssue)
	mux.HandleFunc("GET /api/datasets/{id}/export", s.handleExport)
	mux.HandleFunc("GET /api/datasets/{id}/audit", s.handleAudit)

	mux.Handle("GET /", http.FileServer(http.FS(s.webFS)))

	return logRequests(recoverer(mux))
}

// HTTPError carries an HTTP status and a user-facing Chinese message.
type HTTPError struct {
	Status int
	Msg    string
}

func (e *HTTPError) Error() string { return e.Msg }

func httpError(status int, msg string) *HTTPError { return &HTTPError{Status: status, Msg: msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求体不是合法 JSON："+err.Error())
		return false
	}
	return true
}

// mutate runs fn inside the store write lock and persists on success.
func (s *Server) mutate(w http.ResponseWriter, r *http.Request, fn func(st *model.State) (any, error)) {
	err := s.store.Update(func(st *model.State) error {
		out, err := fn(st)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, out)
		return nil
	})
	if err != nil {
		var he *HTTPError
		if errors.As(err, &he) {
			writeAPIError(w, he.Status, he.Msg)
			return
		}
		log.Printf("mutation failed: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "服务器写入失败："+err.Error())
		return
	}
}

// readJSON runs a read-only handler body.
func (s *Server) readJSON(w http.ResponseWriter, r *http.Request, fn func(st *model.State) (any, error)) {
	var fnErr error
	s.store.Read(func(st *model.State) {
		out, err := fn(st)
		if err != nil {
			fnErr = err
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	if fnErr != nil {
		var he *HTTPError
		if errors.As(fnErr, &he) {
			writeAPIError(w, he.Status, he.Msg)
			return
		}
		log.Printf("read failed: %v", fnErr)
		writeAPIError(w, http.StatusInternalServerError, "服务器读取失败："+fnErr.Error())
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{
		"ok":      true,
		"service": "csv-quality-workbench",
		"model":   s.model.Name(),
		"time":    s.now().UTC().Format(time.RFC3339),
	}
	s.store.Read(func(st *model.State) {
		resp["datasets"] = len(st.Datasets)
		resp["auditEvents"] = len(st.Audit)
	})
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMockInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"model":  s.model.Name(),
		"local":  true,
		"online": false,
		"note":   "所有模型响应均由进程内确定性 Mock 生成，不访问网络。",
	})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	st := buildDemoState()
	if err := s.store.Replace(st); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "重置失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "已重置为内置示例数据"})
}

func datasetFromState(st *model.State, id string) (*model.Dataset, error) {
	ds, ok := st.Datasets[id]
	if !ok {
		return nil, httpError(http.StatusNotFound, "数据集不存在："+id)
	}
	return ds, nil
}
