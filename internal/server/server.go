package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"course-notes/internal/notes"
)

type Server struct {
	service *notes.Service
	web     fs.FS
	mux     *http.ServeMux
}

func New(service *notes.Service, webFiles fs.FS) (*Server, error) {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, fmt.Errorf("open web assets: %w", err)
	}
	s := &Server{service: service, web: web, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return recoverMiddleware(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().UTC()})
	})
	s.mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.service.View())
	})
	s.mux.HandleFunc("POST /api/imports", s.handleImport)
	s.mux.HandleFunc("PATCH /api/course", s.handleRenameCourse)
	s.mux.HandleFunc("PATCH /api/concepts/{conceptID}", s.handleUpdateSummary)
	s.mux.HandleFunc("POST /api/concepts/{conceptID}/highlight", s.handleHighlight)
	s.mux.HandleFunc("POST /api/materials", s.handleAddMaterial)
	s.mux.HandleFunc("PUT /api/concepts/{conceptID}/materials/{materialID}", s.handleMaterialLink)
	s.mux.HandleFunc("PATCH /api/checklist/{conceptID}/{itemID}", s.handleChecklist)
	s.mux.HandleFunc("POST /api/concepts/{conceptID}/conflicts/{conflictID}/acknowledge", s.handleAcknowledge)
	s.mux.HandleFunc("/", s.handleStatic)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req notes.ImportRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	view, result, err := s.service.Import(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		notes.StateView
		ImportResult notes.ImportOutcome `json:"importResult"`
	}{StateView: view, ImportResult: result})
}

func (s *Server) handleUpdateSummary(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Summary string `json:"summary"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	view, err := s.service.UpdateSummary(r.PathValue("conceptID"), req.Summary)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleHighlight(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Highlighted *bool  `json:"highlighted"`
		Reason      string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Highlighted == nil {
		writeError(w, http.StatusBadRequest, "highlighted 字段不能为空")
		return
	}
	view, err := s.service.SetHighlight(r.PathValue("conceptID"), *req.Highlighted, req.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAddMaterial(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title    string `json:"title"`
		Kind     string `json:"kind"`
		URL      string `json:"url"`
		Citation string `json:"citation"`
		Chapter  string `json:"chapter"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	view, material, err := s.service.AddMaterial(req.Title, req.Kind, req.URL, req.Citation, req.Chapter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		notes.StateView
		Material notes.Material `json:"material"`
	}{StateView: view, Material: material})
}

func (s *Server) handleMaterialLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Linked *bool `json:"linked"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Linked == nil {
		writeError(w, http.StatusBadRequest, "linked 字段不能为空")
		return
	}
	view, err := s.service.SetMaterialLink(
		r.PathValue("conceptID"),
		r.PathValue("materialID"),
		*req.Linked,
	)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleChecklist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Done *bool `json:"done"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Done == nil {
		writeError(w, http.StatusBadRequest, "done 字段不能为空")
		return
	}
	view, err := s.service.SetChecklistDone(
		r.PathValue("conceptID"),
		r.PathValue("itemID"),
		*req.Done,
	)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAcknowledge(w http.ResponseWriter, r *http.Request) {
	view, err := s.service.AcknowledgeConflict(
		r.PathValue("conceptID"),
		r.PathValue("conflictID"),
	)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleRenameCourse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	view, err := s.service.RenameCourse(req.Name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	if _, err := fs.Stat(s.web, path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		writeError(w, http.StatusInternalServerError, "读取页面失败")
		return
	}
	if strings.HasPrefix(path, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.FileServer(http.FS(s.web)).ServeHTTP(w, r)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "请求 JSON 格式无效")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		writeError(w, http.StatusBadRequest, "请求只能包含一个 JSON 对象")
		return false
	} else if !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "请求 JSON 包含多余内容")
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, notes.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, notes.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		log.Printf("request failed: %v", err)
		writeError(w, http.StatusInternalServerError, "保存失败，请稍后重试")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic: %v", recovered)
				writeError(w, http.StatusInternalServerError, "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
