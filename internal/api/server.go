// Package api wires the JSON store, local mock model and embedded web
// assets into the HTTP API and static file server.
package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"time"

	"anomalyexplainer/internal/mock"
	"anomalyexplainer/internal/model"
	"anomalyexplainer/internal/store"
)

// Server holds the dependencies for all handlers.
type Server struct {
	store *store.Store
	model *mock.Model
	webFS fs.FS
}

// New creates an API server.
func New(st *store.Store, mm *mock.Model, webFS fs.FS) *Server {
	return &Server{store: st, model: mm, webFS: webFS}
}

// Handler builds the routed http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/audit", s.handleAudit)
	mux.HandleFunc("GET /api/model-calls", s.handleModelCalls)
	mux.HandleFunc("GET /api/anomalies/{id}", s.handleGetAnomaly)
	mux.HandleFunc("POST /api/anomalies/{id}/causes/{causeId}/decision", s.handleDecision)
	mux.HandleFunc("POST /api/anomalies/{id}/notes", s.handleAddNote)
	mux.HandleFunc("POST /api/anomalies/{id}/conclude", s.handleConclude)
	mux.HandleFunc("POST /api/anomalies/{id}/reopen", s.handleReopen)
	mux.HandleFunc("POST /api/data/backfill", s.handleBackfill)
	mux.HandleFunc("POST /api/events/{id}/withdraw", s.handleWithdrawEvent)
	mux.HandleFunc("POST /api/reset", s.handleReset)

	mux.Handle("GET /", http.FileServer(http.FS(s.webFS)))

	return logRequests(recoverer(mux))
}

// HTTPError carries an HTTP status code for handler errors.
type HTTPError struct {
	Status int
	Msg    string
}

func (e *HTTPError) Error() string { return e.Msg }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求体不是合法 JSON："+err.Error())
		return false
	}
	return true
}

// mutate runs fn inside the store write lock and persists on success. The
// success response is encoded while the lock is held so returned state
// pointers cannot race with later writes.
func (s *Server) mutate(w http.ResponseWriter, r *http.Request, fn func(st *model.State) (any, error)) {
	err := s.store.Update(func(st *model.State) error {
		out, err := fn(st)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, out)
		return nil
	})
	if err != nil {
		var he *HTTPError
		if errors.As(err, &he) {
			writeAPIError(w, he.Status, he.Msg)
			return
		}
		log.Printf("mutation failed: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "服务器写入失败："+err.Error())
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{
		"ok":      true,
		"service": "metric-anomaly-explainer",
		"model":   s.model.Name(),
		"time":    store.Now(),
	}
	s.store.Read(func(st *model.State) {
		resp["dataVersion"] = st.DataVersion
		resp["anomalies"] = len(st.Anomalies)
		resp["events"] = len(st.Events)
	})
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.store.Read(func(st *model.State) {
		writeJSON(w, http.StatusOK, st)
	})
}

func (s *Server) handleGetAnomaly(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.store.Read(func(st *model.State) {
		a := store.FindAnomaly(st, id)
		if a == nil {
			writeAPIError(w, http.StatusNotFound, "异常不存在："+id)
			return
		}
		writeJSON(w, http.StatusOK, a)
	})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	limit := 100
	s.store.Read(func(st *model.State) {
		entries := make([]model.AuditEntry, 0, len(st.Audit))
		for i := len(st.Audit) - 1; i >= 0; i-- {
			entries = append(entries, st.Audit[i])
			if len(entries) >= limit {
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
	})
}

func (s *Server) handleModelCalls(w http.ResponseWriter, r *http.Request) {
	calls := s.store.ModelCalls(50)
	writeJSON(w, http.StatusOK, map[string]any{"calls": calls})
}

// logCall appends one mock invocation to the JSONL telemetry log.
func (s *Server) logCall(cr mock.CallRecord) {
	if cr.Op == "" {
		return
	}
	call := model.ModelCall{
		ID:        "mc-" + time.Now().Format("20060102T150405.000000000"),
		At:        store.Now(),
		Model:     s.model.Name(),
		Op:        cr.Op,
		Prompt:    cr.Prompt,
		Output:    cr.Output,
		TokensIn:  cr.TokensIn,
		TokensOut: cr.TokensOut,
		LatencyMS: cr.LatencyMS,
	}
	if err := s.store.AppendCall(call); err != nil {
		log.Printf("append model call: %v", err)
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic serving %s: %v", r.URL.Path, rec)
				writeAPIError(w, http.StatusInternalServerError, "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
