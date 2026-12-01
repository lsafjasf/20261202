// Package httpapi 用 Go 标准库 net/http 暴露 JSON 接口并托管静态页面。
package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"newsletter/internal/service"
)

//go:embed web
var webFS embed.FS

type Server struct {
	svc *service.Service
}

func New(svc *service.Service) http.Handler {
	s := &Server{svc: svc}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/articles", s.listArticles)
	mux.HandleFunc("GET /api/briefing", s.getBriefing)
	mux.HandleFunc("POST /api/briefing/generate", s.generate)
	mux.HandleFunc("POST /api/briefing/regenerate", s.regenerate)
	mux.HandleFunc("PUT /api/briefing", s.updateBriefing)

	mux.HandleFunc("PUT /api/sections/{id}", s.renameSection)
	mux.HandleFunc("POST /api/sections/reorder", s.reorderSections)
	mux.HandleFunc("DELETE /api/sections/{id}", s.removeSection)
	mux.HandleFunc("POST /api/sections/{id}/refs", s.addRef)

	mux.HandleFunc("POST /api/refs/reorder", s.reorderRefs)
	mux.HandleFunc("POST /api/refs/{id}/move", s.moveRef)
	mux.HandleFunc("PATCH /api/refs/{id}", s.updateRef)
	mux.HandleFunc("DELETE /api/refs/{id}", s.removeRef)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, service.ErrNoBriefing):
		status = http.StatusConflict
	default:
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return false
	}
	return true
}
