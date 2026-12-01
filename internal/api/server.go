// Package api wires the agenda domain, mock model and JSON store to HTTP.
package api

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"meeting-agenda/internal/mockmodel"
	"meeting-agenda/internal/store"
)

// Server holds HTTP dependencies.
type Server struct {
	store *store.Store
	model *mockmodel.Client
	webFS embed.FS
	log   *slog.Logger

	faultMu   sync.RWMutex
	saveFault bool
}

// NewServer constructs the API server.
func NewServer(st *store.Store, model *mockmodel.Client, webFS embed.FS, log *slog.Logger) *Server {
	return &Server{store: st, model: model, webFS: webFS, log: log}
}

type apiError struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiError{Error: errorBody{Code: code, Message: message}})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// statusRecorder captures the response status for request logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic recovered", "path", r.URL.Path, "panic", rec)
				writeError(w, http.StatusInternalServerError, "INTERNAL", "服务器内部错误，请重试")
			}
			s.log.Info("http", "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

// Routes builds the mux with all API and static routes.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("POST /api/agendas/generate", s.handleGenerate)
	mux.HandleFunc("POST /api/agendas/recalculate", s.handleRecalculate)
	mux.HandleFunc("POST /api/agendas", s.handleSave)
	mux.HandleFunc("GET /api/agendas", s.handleList)
	mux.HandleFunc("GET /api/agendas/{id}", s.handleGet)
	mux.HandleFunc("DELETE /api/agendas/{id}", s.handleDelete)
	mux.HandleFunc("GET /api/dev/faults", s.handleGetFaults)
	mux.HandleFunc("POST /api/dev/faults", s.handleSetFaults)
	mux.HandleFunc("GET /api/dev/model-calls", s.handleModelCalls)

	webSub, err := fs.Sub(s.webFS, "web")
	if err != nil {
		s.log.Error("embed web fs missing", "err", err)
	} else {
		mux.Handle("GET /", http.FileServer(http.FS(webSub)))
	}

	return s.middleware(mux)
}

// faultEnabled reports the global save-fault injection switch.
func (s *Server) faultEnabled(r *http.Request) bool {
	if strings.EqualFold(r.Header.Get("X-Fault-Save"), "1") ||
		strings.EqualFold(r.URL.Query().Get("fault"), "1") {
		return true
	}
	s.faultMu.RLock()
	defer s.faultMu.RUnlock()
	return s.saveFault
}
