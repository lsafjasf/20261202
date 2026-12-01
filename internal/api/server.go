package api

import (
	"encoding/json"
	"log"
	"net/http"

	"groupcompare/internal/store"
)

type Server struct {
	Store *store.Store
}

func NewServer(st *store.Store) *Server {
	return &Server{Store: st}
}

// Routes 只使用 Go 1.24 标准库的 ServeMux，方法前缀做 REST 约束。
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("GET /api/groups", s.handleListGroups)
	mux.HandleFunc("POST /api/groups", s.handleCreateGroup)
	mux.HandleFunc("PUT /api/groups/{id}", s.handleUpdateGroup)
	mux.HandleFunc("GET /api/metrics", s.handleMetrics)
	mux.HandleFunc("POST /api/metrics/backfill", s.handleBackfill)
	mux.HandleFunc("POST /api/compare", s.handleCompare)
	mux.HandleFunc("GET /api/comparisons", s.handleListComparisons)
	mux.HandleFunc("GET /api/comparisons/{id}", s.handleGetComparison)
	mux.HandleFunc("POST /api/comparisons", s.handleSaveComparison)
	mux.HandleFunc("POST /api/comparisons/{id}/recompute", s.handleRecompute)
	mux.HandleFunc("POST /api/comparisons/{id}/mark", s.handleMark)
	mux.HandleFunc("DELETE /api/comparisons/{id}", s.handleDelete)
	return logMiddleware(mux)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("写响应失败: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func logMiddleware(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		h.ServeHTTP(w, r)
	})
}
