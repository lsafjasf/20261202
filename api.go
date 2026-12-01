package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
)

type API struct {
	service *Service
}

type jobRequest struct {
	Title        string       `json:"title"`
	Competencies []Competency `json:"competencies"`
}

type experienceRequest struct {
	Experience string `json:"experience"`
}

type generateRequest struct {
	Experience    string   `json:"experience"`
	CompetencyIDs []string `json:"competencyIds"`
}

type favoriteRequest struct {
	Favorite bool `json:"favorite"`
}

type replaceRequest struct {
	Experience string `json:"experience"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func NewAPI(service *Service) *API {
	return &API{service: service}
}

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("GET /api/state", a.state)
	mux.HandleFunc("PUT /api/job", a.updateJob)
	mux.HandleFunc("PUT /api/candidate", a.updateCandidate)
	mux.HandleFunc("POST /api/generate", a.generate)
	mux.HandleFunc("PUT /api/questions/{id}/favorite", a.favorite)
	mux.HandleFunc("POST /api/questions/{id}/replace", a.replace)
	mux.HandleFunc("DELETE /api/questions/{id}", a.delete)
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) state(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.service.State())
}

func (a *API) updateJob(w http.ResponseWriter, r *http.Request) {
	var request jobRequest
	if !decodeJSON(w, r, &request, false) {
		return
	}
	state, err := a.service.UpdateJob(request.Title, request.Competencies)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (a *API) updateCandidate(w http.ResponseWriter, r *http.Request) {
	var request experienceRequest
	if !decodeJSON(w, r, &request, false) {
		return
	}
	state, err := a.service.SetCandidateExperience(request.Experience)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (a *API) generate(w http.ResponseWriter, r *http.Request) {
	var request generateRequest
	if !decodeJSON(w, r, &request, false) {
		return
	}
	result, err := a.service.Generate(request.Experience, request.CompetencyIDs)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (a *API) favorite(w http.ResponseWriter, r *http.Request) {
	var request favoriteRequest
	if !decodeJSON(w, r, &request, false) {
		return
	}
	state, err := a.service.SetFavorite(r.PathValue("id"), request.Favorite)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (a *API) replace(w http.ResponseWriter, r *http.Request) {
	var request replaceRequest
	if !decodeJSON(w, r, &request, true) {
		return
	}
	result, err := a.service.Replace(r.PathValue("id"), request.Experience)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (a *API) delete(w http.ResponseWriter, r *http.Request) {
	state, err := a.service.Delete(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any, allowEmpty bool) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if allowEmpty && r.ContentLength == 0 {
		return true
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if allowEmpty && errors.Is(err, io.EOF) {
			return true
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "请求内容不是有效的 JSON"})
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "请求只能包含一个 JSON 对象"})
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	var appErr *appError
	if errors.As(err, &appErr) {
		writeJSON(w, appErr.Status, errorResponse{Error: appErr.Message})
		return
	}
	log.Printf("internal error: %v", err)
	writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "服务暂时不可用，请稍后重试"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}
