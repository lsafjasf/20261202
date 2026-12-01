package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"briefgen/internal/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

type envelope struct {
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Data: data})
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrValidation):
		status = http.StatusBadRequest
	case errors.Is(err, service.ErrConflict):
		status = http.StatusConflict
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Error: err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, err)
		return false
	}
	return true
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/materials", h.listMaterials)
	mux.HandleFunc("POST /api/materials", h.createMaterial)
	mux.HandleFunc("POST /api/materials/{id}/versions", h.publishVersion)
	mux.HandleFunc("POST /api/materials/{id}/switch", h.switchVersion)
	mux.HandleFunc("POST /api/materials/{id}/status", h.setStatus)

	mux.HandleFunc("GET /api/briefings", h.listBriefings)
	mux.HandleFunc("POST /api/briefings", h.createBriefing)
	mux.HandleFunc("GET /api/briefings/{id}", h.getBriefing)
	mux.HandleFunc("POST /api/briefings/{id}/recompute", h.recomputeBriefing)

	mux.HandleFunc("GET /api/tasks", h.listTasks)
	mux.HandleFunc("POST /api/briefings/{id}/tasks", h.createTask)
	mux.HandleFunc("POST /api/tasks/{id}/merge", h.mergeTask)
}
