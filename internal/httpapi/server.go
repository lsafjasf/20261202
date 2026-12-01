package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"

	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/service"
	"expenseclassifier/internal/store"
)

//go:embed static
var staticFS embed.FS

// Server wires the service to HTTP handlers using only the standard library.
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/import", s.handleImport)
	s.mux.HandleFunc("PUT /api/rows/{id}", s.handleEdit)
	s.mux.HandleFunc("POST /api/confirm", s.handleConfirm)
	s.mux.HandleFunc("POST /api/batches/{id}/undo", s.handleUndo)
	s.mux.HandleFunc("POST /api/split", s.handleSplit)
	s.mux.HandleFunc("POST /api/refund", s.handleRefund)
	s.mux.HandleFunc("GET /api/rules", s.handleGetRules)
	s.mux.HandleFunc("PUT /api/rules", s.handlePutRules)
	s.mux.HandleFunc("POST /api/recompute", s.handleRecompute)

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("/", http.FileServer(http.FS(sub)))
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.State())
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "表单解析失败: "+err.Error())
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "缺少上传文件 file")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	state, skipped, err := s.svc.Import(header.Filename, raw)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": state, "skipped": skipped})
}

func (s *Server) handleEdit(w http.ResponseWriter, r *http.Request) {
	var req service.EditRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效")
		return
	}
	state, err := s.svc.EditRow(r.PathValue("id"), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var req service.ConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效")
		return
	}
	state, locked, err := s.svc.ConfirmRows(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": state, "locked": locked})
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	state, restored, err := s.svc.UndoBatch(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": state, "restored": restored})
}

func (s *Server) handleSplit(w http.ResponseWriter, r *http.Request) {
	var req service.SplitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效")
		return
	}
	state, err := s.svc.SplitRow(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleRefund(w http.ResponseWriter, r *http.Request) {
	var req service.RefundRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效")
		return
	}
	state, err := s.svc.AddRefund(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleGetRules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.State().Rules)
}

func (s *Server) handlePutRules(w http.ResponseWriter, r *http.Request) {
	var rules domain.RuleSet
	_ = json.NewDecoder(r.Body).Decode(&rules)
	res, state, err := s.svc.UpdateRules(rules)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recompute": res, "state": state})
}

func (s *Server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	res, state, err := s.svc.Recompute()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recompute": res, "state": state})
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrLocked):
		writeError(w, http.StatusConflict, "该行已确认锁定，需先撤销批次再修改")
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
