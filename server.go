package main

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"proofread/internal/store"
)

type apiServer struct {
	store *store.Store
	web   http.Handler
}

func newHandler(st *store.Store, webFS fs.FS) http.Handler {
	api := &apiServer{
		store: st,
		web:   http.FileServer(http.FS(webFS)),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", api.handleHealth)
	mux.HandleFunc("GET /api/state", api.handleState)
	mux.HandleFunc("PUT /api/document", api.handleDocument)
	mux.HandleFunc("POST /api/check", api.handleCheck)
	mux.HandleFunc("POST /api/issues/{id}/action", api.handleAction)
	mux.HandleFunc("POST /api/reset", api.handleReset)
	mux.Handle("/", api.web)
	return withHeaders(withLogging(mux))
}

func (a *apiServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	report := a.store.Report()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"model":  report.Model,
	})
}

func (a *apiServer) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.store.Report())
}

func (a *apiServer) handleDocument(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title *string `json:"title"`
		Text  *string `json:"text"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Title == nil && body.Text == nil {
		writeError(w, http.StatusBadRequest, "title or text is required")
		return
	}
	current := a.store.Document()
	title := current.Title
	text := current.Text
	if body.Title != nil {
		title = strings.TrimSpace(*body.Title)
		if title == "" {
			writeError(w, http.StatusBadRequest, "title cannot be empty")
			return
		}
	}
	if body.Text != nil {
		text = *body.Text
	}
	report, err := a.store.SetDocument(title, text)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *apiServer) handleCheck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text *string `json:"text"`
	}
	err := decodeJSON(w, r, &body)
	if err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	text := a.store.Document().Text
	if body.Text != nil {
		text = *body.Text
	}
	report, err := a.store.Check(text)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *apiServer) handleAction(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("id")
	if issueID == "" || len(issueID) > 80 {
		writeError(w, http.StatusBadRequest, "invalid issue id")
		return
	}
	var body struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err := a.store.Action(issueID, body.Action, body.Note)
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusNotFound, "issue not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a.store.Report())
}

func (a *apiServer) handleReset(w http.ResponseWriter, _ *http.Request) {
	report, err := a.store.Reset()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, recorder.status, time.Since(started).Round(time.Millisecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
