// Package api 提供预测假设检查工具的 HTTP 接口与静态页面服务。
package api

import (
	"encoding/json"
	"net/http"

	"hypocheck/internal/check"
	"hypocheck/internal/store"
)

// Server 持有存储与检查引擎。
type Server struct {
	store  *store.Store
	engine *check.Engine
}

func NewServer(st *store.Store) *Server {
	return &Server{store: st, engine: check.New()}
}

// Handler 注册全部路由，仅使用 Go 标准库的方法模式路由。
func (s *Server) Handler(webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.getState)
	mux.HandleFunc("POST /api/state", s.replaceState)
	mux.HandleFunc("POST /api/checks", s.runCheck)
	mux.HandleFunc("GET /api/reports", s.listReports)
	mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	mux.HandleFunc("PATCH /api/hypotheses/{key}", s.patchHypothesis)
	mux.HandleFunc("POST /api/hypotheses", s.addHypothesis)
	mux.HandleFunc("POST /api/hypotheses/{key}/lock", s.setLock(true))
	mux.HandleFunc("POST /api/hypotheses/{key}/unlock", s.setLock(false))
	mux.HandleFunc("GET /api/catalog", s.getCatalog)
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
