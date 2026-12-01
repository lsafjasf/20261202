package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"triage/internal/store"
)

type Server struct {
	Store *store.Store
}

func NewServer(st *store.Store) *Server {
	return &Server{Store: st}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/teams", s.getTeams)
	mux.HandleFunc("GET /api/requests", s.search)
	mux.HandleFunc("POST /api/requests", s.submit)
	mux.HandleFunc("GET /api/requests/{id}", s.getRequest)
	mux.HandleFunc("POST /api/requests/{id}/lock", s.acquireLock)
	mux.HandleFunc("DELETE /api/requests/{id}/lock", s.releaseLock)
	mux.HandleFunc("POST /api/requests/{id}/confirm", s.confirm)
	mux.HandleFunc("POST /api/requests/{id}/reassign", s.reassign)
	mux.HandleFunc("POST /api/requests/{id}/supplement", s.supplement)
	mux.HandleFunc("POST /api/requests/{id}/rollback", s.rollback)
	mux.HandleFunc("PUT /api/teams/{id}/capacity", s.setCapacity)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, store.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, store.ErrInvalidInput), errors.Is(err, store.ErrInvalidStatus):
		status = http.StatusBadRequest
	case errors.Is(err, store.ErrLocked):
		status = http.StatusConflict
	case errors.Is(err, store.ErrQueueFull):
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体不是合法 JSON：" + err.Error()})
		return false
	}
	return true
}

// operator 优先取请求头，其次取 body 中的 operator 字段。
func operatorOf(r *http.Request, bodyOperator string) string {
	if v := strings.TrimSpace(r.Header.Get("X-Operator")); v != "" {
		return v
	}
	return strings.TrimSpace(bodyOperator)
}
