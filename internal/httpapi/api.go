package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"trainingsupervision/internal/model"
	"trainingsupervision/internal/store"
	"trainingsupervision/internal/supervision"
)

type Handler struct {
	svc *supervision.Service
}

func New(svc *supervision.Service) *Handler {
	return &Handler{svc: svc}
}

// Mux registers all JSON API routes.
func (h *Handler) Mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", h.getState)
	mux.HandleFunc("GET /api/students", h.listStudents)
	mux.HandleFunc("POST /api/students/import", h.importStudents)
	mux.HandleFunc("POST /api/seed", h.resetSeed)
	mux.HandleFunc("POST /api/students/{id}/pause", h.pause)
	mux.HandleFunc("POST /api/students/{id}/resume", h.resume)
	mux.HandleFunc("POST /api/students/{id}/submit", h.submit)
	mux.HandleFunc("POST /api/students/{id}/owner", h.changeOwner)
	mux.HandleFunc("POST /api/courses/{id}/version", h.courseVersion)
	mux.HandleFunc("GET /api/tasks", h.listTasks)
	mux.HandleFunc("POST /api/tasks", h.createTask)
	mux.HandleFunc("POST /api/tasks/{id}/complete", h.completeTask)
	mux.HandleFunc("GET /api/export", h.export)
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (h *Handler) getState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.State())
}

func (h *Handler) listStudents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, h.svc.Search(q.Get("q"), q.Get("status")))
}

type importReq struct {
	Students []model.Student `json:"students"`
}

func (h *Handler) importStudents(w http.ResponseWriter, r *http.Request) {
	var req importReq
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体解析失败: " + err.Error()})
		return
	}
	n, err := h.svc.ImportStudents(req.Students)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": n, "state": h.svc.State()})
}

func (h *Handler) resetSeed(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.ResetSeed(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.svc.State())
}
