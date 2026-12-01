package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type Server struct{ store *Store }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("请求体不是合法 JSON: %w", err))
		return false
	}
	return true
}

// POST /api/extract 提交讨论记录文本，返回 mock 模型提取的草稿（不落库）。
func (s *Server) handleExtract(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Topic string `json:"topic"`
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Topic) == "" || strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("主题与讨论内容不能为空"))
		return
	}
	writeJSON(w, http.StatusOK, MockExtract(strings.TrimSpace(req.Topic), strings.TrimSpace(req.Title), req.Text))
}

// POST /api/records 保存（可编辑后的）草稿为新记录。
func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Record Record `json:"record"`
		Actor  string `json:"actor"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Record.Topic) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("主题不能为空"))
		return
	}
	rec, err := s.store.Create(&req.Record, req.Actor)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

// GET /api/records?topic=&status=
func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, s.store.List(q.Get("topic"), q.Get("status")))
}

// GET /api/topics
func (s *Server) handleTopics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Topics())
}

// /api/records/{id} 及子动作 /revise。
func (s *Server) handleRecord(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/records/")
	id, sub, _ := strings.Cut(rest, "/")
	switch {
	case sub == "" && r.Method == http.MethodGet:
		s.handleGet(w, id)
	case sub == "" && r.Method == http.MethodPut:
		s.handleUpdate(w, r, id)
	case sub == "revise" && r.Method == http.MethodPost:
		s.handleRevise(w, r, id)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("不支持的操作"))
	}
}

func (s *Server) handleGet(w http.ResponseWriter, id string) {
	rec, err := s.store.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request, id string) {
	var req struct {
		Record Record `json:"record"`
		Actor  string `json:"actor"`
		Note   string `json:"note"`
	}
	if !decode(w, r, &req) {
		return
	}
	rec, err := s.store.Update(id, &req.Record, req.Actor, req.Note)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

// POST /api/records/{id}/revise 后续会议废止/修订决定，产生新版本并保留沿革。
func (s *Server) handleRevise(w http.ResponseWriter, r *http.Request, id string) {
	var req struct {
		Record Record `json:"record"`
		Actor  string `json:"actor"`
		Note   string `json:"note"`
	}
	if !decode(w, r, &req) {
		return
	}
	rec, err := s.store.Revise(id, &req.Record, req.Actor, req.Note)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

// GET /api/topics/{name}/merged 同一议题跨版本合并视图（异议不丢失）。
func (s *Server) handleMerged(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/topics/"), "/merged")
	m, err := s.store.Merged(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}
