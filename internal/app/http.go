package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(webDir string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/rules", h.getRules)
	mux.HandleFunc("GET /api/projects", h.listProjects)
	mux.HandleFunc("POST /api/projects", h.createProject)
	mux.HandleFunc("GET /api/projects/{id}", h.getProject)
	mux.HandleFunc("POST /api/projects/{id}/candidates/{cid}/rewrite", h.rewrite)
	mux.HandleFunc("POST /api/projects/{id}/candidates/{cid}/rollback", h.rollback)
	mux.HandleFunc("POST /api/projects/{id}/comparisons", h.saveComparison)
	mux.HandleFunc("POST /api/projects/{id}/final-choices", h.saveFinalChoice)
	mux.HandleFunc("POST /api/projects/{id}/bump-scoring-rule", h.bumpScoring)
	mux.HandleFunc("POST /api/projects/{id}/bump-fact-rule", h.bumpFactRule)

	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return logRequest(mux)
}

func (h *Handler) getRules(w http.ResponseWriter, r *http.Request) {
	scoring, fact := h.svc.RuleVersions()
	writeJSON(w, http.StatusOK, map[string]int{
		"scoringRuleVersion": scoring,
		"factRuleVersion":    fact,
	})
}

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.ListProjects())
}

type createRequest struct {
	Summary string `json:"summary"`
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	project, err := h.svc.CreateProject(req.Summary)
	respondProject(w, err, project)
}

func (h *Handler) getProject(w http.ResponseWriter, r *http.Request) {
	project, err := h.svc.GetProject(r.PathValue("id"))
	respondProject(w, err, project)
}

type rewriteRequest struct {
	Instruction string `json:"instruction"`
}

func (h *Handler) rewrite(w http.ResponseWriter, r *http.Request) {
	var req rewriteRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	project, err := h.svc.RewriteCandidate(r.PathValue("id"), r.PathValue("cid"), req.Instruction)
	respondProject(w, err, project)
}

type rollbackRequest struct {
	Version int `json:"version"`
}

func (h *Handler) rollback(w http.ResponseWriter, r *http.Request) {
	var req rollbackRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	project, err := h.svc.RollbackCandidate(r.PathValue("id"), r.PathValue("cid"), req.Version)
	respondProject(w, err, project)
}

func (h *Handler) saveComparison(w http.ResponseWriter, r *http.Request) {
	var req ComparisonRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	project, err := h.svc.SaveComparison(r.PathValue("id"), req)
	respondProject(w, err, project)
}

func (h *Handler) saveFinalChoice(w http.ResponseWriter, r *http.Request) {
	var req FinalChoiceRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	project, err := h.svc.SaveFinalChoice(r.PathValue("id"), req)
	respondProject(w, err, project)
}

func (h *Handler) bumpScoring(w http.ResponseWriter, r *http.Request) {
	project, err := h.svc.BumpScoringRule(r.PathValue("id"))
	respondProject(w, err, project)
}

func (h *Handler) bumpFactRule(w http.ResponseWriter, r *http.Request) {
	project, err := h.svc.BumpFactRule(r.PathValue("id"))
	respondProject(w, err, project)
}

func respondProject(w http.ResponseWriter, err error, project any) {
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrValidation):
			status = http.StatusBadRequest
		case IsNotFound(err):
			status = http.StatusNotFound
		case errors.Is(err, ErrConflict):
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return errors.New("请求体不能为空")
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return errors.New("请求体不是合法 JSON")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}
