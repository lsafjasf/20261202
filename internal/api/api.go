// Package api 使用 net/http 标准库暴露 REST 接口与静态页面。
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"matchapp/internal/service"
	"matchapp/internal/store"
)

type Handler struct {
	svc  *service.Service
	data *store.Store
}

func New(svc *service.Service, data *store.Store) *Handler {
	return &Handler{svc: svc, data: data}
}

// Routes 注册全部路由，静态资源由 web 目录提供。
func (h *Handler) Routes(webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/candidates", h.listCandidates)
	mux.HandleFunc("GET /api/jobs", h.listJobs)
	mux.HandleFunc("GET /api/matches", h.listMatches)
	mux.HandleFunc("POST /api/matches", h.createMatch)
	mux.HandleFunc("GET /api/matches/{candidateID}/{jobID}", h.getMatch)
	mux.HandleFunc("POST /api/matches/{candidateID}/{jobID}/recalculate", h.recalculate)
	mux.HandleFunc("PUT /api/matches/{candidateID}/{jobID}/marks", h.updateMarks)
	mux.HandleFunc("PUT /api/matches/{candidateID}/{jobID}/manual", h.saveManual)
	mux.HandleFunc("GET /api/candidates/{candidateID}/overview", h.overview)
	mux.HandleFunc("POST /api/jobs/{jobID}/version", h.bumpVersion)
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return logging(mux)
}

func (h *Handler) listCandidates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.data.ListCandidates())
}

func (h *Handler) listJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.data.ListJobs())
}

func (h *Handler) listMatches(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.MatchViews())
}

type createReq struct {
	CandidateID string `json:"candidate_id"`
	JobID       string `json:"job_id"`
}

func (h *Handler) createMatch(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := h.svc.CreateMatch(req.CandidateID, req.JobID)
	h.respond(w, view, err)
}

func (h *Handler) getMatch(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.GetView(r.PathValue("candidateID"), r.PathValue("jobID"))
	h.respond(w, view, err)
}

type recalcReq struct {
	Weights map[string]int `json:"weights"`
}

func (h *Handler) recalculate(w http.ResponseWriter, r *http.Request) {
	var req recalcReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := h.svc.Recalculate(r.PathValue("candidateID"), r.PathValue("jobID"), req.Weights)
	h.respond(w, view, err)
}

type marksReq struct {
	Marks []string `json:"marks"`
}

func (h *Handler) updateMarks(w http.ResponseWriter, r *http.Request) {
	var req marksReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := h.svc.UpdateMarks(r.PathValue("candidateID"), r.PathValue("jobID"), req.Marks)
	h.respond(w, view, err)
}

type manualReq struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
	By       string `json:"by"`
}

func (h *Handler) saveManual(w http.ResponseWriter, r *http.Request) {
	var req manualReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := h.svc.SaveManual(r.PathValue("candidateID"), r.PathValue("jobID"),
		req.Decision, req.Note, req.By)
	h.respond(w, view, err)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.OverviewForCandidate(r.PathValue("candidateID"))
	h.respond(w, view, err)
}

type versionReq struct {
	Note         string                   `json:"note"`
	Requirements []store.SkillRequirement `json:"requirements"`
}

func (h *Handler) bumpVersion(w http.ResponseWriter, r *http.Request) {
	var req versionReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	job, err := h.svc.BumpJobVersion(r.PathValue("jobID"), req.Note, req.Requirements)
	h.respond(w, job, err)
}

func (h *Handler) respond(w http.ResponseWriter, v any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrInvalidInput), errors.Is(err, service.ErrBadDecision):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
