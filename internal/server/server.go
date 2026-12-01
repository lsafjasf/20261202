package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"metriccaliber/internal/service"
	"metriccaliber/internal/store"
)

// Handler 持有服务依赖并注册全部 HTTP 路由。
type Handler struct {
	db  *store.DB
	svc *service.Service
	mux *http.ServeMux
}

func New(db *store.DB, svc *service.Service, webDir string) *Handler {
	h := &Handler{db: db, svc: svc, mux: http.NewServeMux()}
	h.routes(webDir)
	return h
}

func (h *Handler) routes(webDir string) {
	mux := h.mux
	mux.HandleFunc("GET /api/metrics", h.listMetrics)
	mux.HandleFunc("GET /api/metrics/{id}", h.getMetric)
	mux.HandleFunc("GET /api/assets", h.listAssets)
	mux.HandleFunc("POST /api/assets/{id}/republish", h.republish)
	mux.HandleFunc("GET /api/changes", h.listChanges)
	mux.HandleFunc("GET /api/changes/{id}", h.getChange)
	mux.HandleFunc("POST /api/changes", h.submitChange)
	mux.HandleFunc("POST /api/changes/{id}/exclude", h.exclude)
	mux.HandleFunc("POST /api/changes/{id}/confirm", h.confirmChange)
	mux.HandleFunc("GET /api/review-tasks", h.listReviewTasks)
	mux.HandleFunc("POST /api/review-tasks/{id}/complete", h.completeReview)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decodeBody(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.New("请求体不是合法 JSON: " + strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}
