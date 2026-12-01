// Package httpapi exposes the GoalFlow use cases as a JSON HTTP API and
// serves the embedded vanilla HTML/JS front end. No third-party framework.
package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"time"

	"goalflow/internal/domain"
	"goalflow/internal/service"
)

// Server bundles dependencies and the root handler.
type Server struct {
	svc   *service.Service
	webFS fs.FS
	mux   *http.ServeMux
}

// New constructs the HTTP server with all routes.
func New(svc *service.Service, webFS fs.FS) *Server {
	s := &Server{svc: svc, webFS: webFS, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler returns the instrumented root handler.
func (s *Server) Handler() http.Handler {
	return s.logging(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/audit", s.handleAudit)
	s.mux.HandleFunc("POST /api/admin/reset", s.handleReset)

	s.mux.HandleFunc("POST /api/mock/suggest", s.handleSuggest)

	s.mux.HandleFunc("POST /api/goals", s.handleCreateGoal)
	s.mux.HandleFunc("PUT /api/goals/{id}", s.handleUpdateGoal)
	s.mux.HandleFunc("DELETE /api/goals/{id}", s.handleDeleteGoal)
	s.mux.HandleFunc("POST /api/goals/{id}/submit", s.handleSubmit)
	s.mux.HandleFunc("POST /api/goals/{id}/withdraw", s.handleWithdraw)
	s.mux.HandleFunc("POST /api/goals/{id}/approve", s.handleApprove)
	s.mux.HandleFunc("POST /api/goals/{id}/reject", s.handleReject)
	s.mux.HandleFunc("POST /api/goals/{id}/checkins", s.handleCheckin)
	s.mux.HandleFunc("DELETE /api/checkins/{id}", s.handleDeleteCheckin)

	s.mux.HandleFunc("POST /api/goals/{id}/preview-change", s.handlePreviewChange)
	s.mux.HandleFunc("POST /api/goals/{id}/apply-change", s.handleApplyChange)
	s.mux.HandleFunc("POST /api/conflicts/{id}/resolve", s.handleResolveConflict)

	// Static front end (index.html, styles.css, js/*.js).
	fileServer := http.FileServer(http.FS(s.webFS))
	s.mux.Handle("GET /", fileServer)
}

// actorID resolves the mock session actor from header/query. The front end
// sends X-Actor-Id from its role switcher; curl can pass the same header.
func actorID(r *http.Request) string {
	if v := r.Header.Get("X-Actor-Id"); v != "" {
		return v
	}
	if v := r.URL.Query().Get("actorId"); v != "" {
		return v
	}
	return "u-linlan"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var se *service.Error
	if errors.As(err, &se) {
		writeJSON(w, se.Status, map[string]any{"error": map[string]any{"message": se.Msg}})
		return
	}
	log.Printf("internal error: %v", err)
	writeJSON(w, 500, map[string]any{"error": map[string]any{"message": "服务器内部错误：" + err.Error()}})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, 400, map[string]any{"error": map[string]any{"message": "请求 JSON 解析失败：" + err.Error()}})
		return false
	}
	return true
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s, actor=%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond), actorID(r))
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.svc.State())
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	evs, err := s.svc.AuditLog()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"events": evs})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.ResetDemo(); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "state": s.svc.State()})
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	var req domain.SuggestionRequest
	if !decodeBody(w, r, &req) {
		return
	}
	sug, err := s.svc.Suggest(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, sug)
}

type createGoalRequest struct {
	domain.GoalPatch
	Origin string `json:"origin"`
}

func (s *Server) handleCreateGoal(w http.ResponseWriter, r *http.Request) {
	var req createGoalRequest
	if !decodeBody(w, r, &req) {
		return
	}
	g, err := s.svc.CreateGoal(actorID(r), req.GoalPatch, req.Origin)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, g)
}

func (s *Server) handleUpdateGoal(w http.ResponseWriter, r *http.Request) {
	var patch domain.GoalPatch
	if !decodeBody(w, r, &patch) {
		return
	}
	g, err := s.svc.UpdateGoal(actorID(r), r.PathValue("id"), patch)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, g)
}

func (s *Server) handleDeleteGoal(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeleteGoal(actorID(r), r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	g, err := s.svc.SubmitGoal(actorID(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, g)
}

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	g, err := s.svc.WithdrawGoal(actorID(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, g)
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	var req domain.ReviewRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	g, err := s.svc.ApproveGoal(actorID(r), r.PathValue("id"), req.Note)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, g)
}

func (s *Server) handleReject(w http.ResponseWriter, r *http.Request) {
	var req domain.ReviewRequest
	if !decodeBody(w, r, &req) {
		return
	}
	g, err := s.svc.RejectGoal(actorID(r), r.PathValue("id"), req.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, g)
}

func (s *Server) handleCheckin(w http.ResponseWriter, r *http.Request) {
	var req domain.CheckinRequest
	if !decodeBody(w, r, &req) {
		return
	}
	rec, err := s.svc.AddCheckin(actorID(r), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, rec)
}

func (s *Server) handleDeleteCheckin(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeleteCheckin(actorID(r), r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handlePreviewChange(w http.ResponseWriter, r *http.Request) {
	var patch domain.GoalPatch
	if !decodeBody(w, r, &patch) {
		return
	}
	report, err := s.svc.PreviewChange(r.PathValue("id"), patch)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, report)
}

type applyChangeRequest struct {
	Patch   domain.GoalPatch `json:"patch"`
	Note    string           `json:"note"`
	Approve bool             `json:"approve"`
}

func (s *Server) handleApplyChange(w http.ResponseWriter, r *http.Request) {
	var req applyChangeRequest
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.svc.ApplyChange(actorID(r), r.PathValue("id"), req.Patch, req.Note, req.Approve)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, result)
}

func (s *Server) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	var req domain.ResolveRequest
	if !decodeBody(w, r, &req) {
		return
	}
	c, g, err := s.svc.ResolveConflict(actorID(r), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"conflict": c, "goal": g})
}
