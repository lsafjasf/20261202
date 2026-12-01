package factcheck

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	store *Store
}

func NewServer(store *Store) *Server {
	return &Server{store: store}
}

func (s *Server) Handler(static fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/releases", s.handleList)
	mux.HandleFunc("POST /api/releases", s.handleCreate)
	mux.HandleFunc("GET /api/releases/{id}", s.handleGet)
	mux.HandleFunc("POST /api/releases/{id}/facts/{factID}/confirm", s.handleConfirm)
	mux.HandleFunc("POST /api/releases/{id}/facts/{factID}/sources", s.handleAddSource)
	mux.HandleFunc("PUT /api/releases/{id}/facts/{factID}/sources/{sourceID}", s.handleUpdateSource)
	mux.HandleFunc("DELETE /api/releases/{id}/facts/{factID}/sources/{sourceID}", s.handleDeleteSource)
	if static != nil {
		mux.Handle("GET /", http.FileServer(http.FS(static)))
	}
	return requestLogger(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"model":   "local-mock-v1",
		"time":    time.Now().UTC(),
		"runtime": "go-stdlib",
	})
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"releases": s.store.List()})
}

type createRequest struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	Editor string `json:"editor"`
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var input createRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.store.Create(r.Context(), input.Title, input.Body, input.Editor)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	view, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type confirmRequest struct {
	Editor string `json:"editor"`
	Note   string `json:"note"`
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var input confirmRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.store.Confirm(r.PathValue("id"), r.PathValue("factID"), input.Editor, input.Note)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type sourceRequest struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Kind  string `json:"kind"`
	Claim string `json:"claim"`
	Quote string `json:"quote"`
	Actor string `json:"actor"`
}

func (s *Server) handleAddSource(w http.ResponseWriter, r *http.Request) {
	var input sourceRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.store.AddSource(
		r.PathValue("id"),
		r.PathValue("factID"),
		SourceInput{Name: input.Name, URL: input.URL, Kind: input.Kind, Claim: input.Claim, Quote: input.Quote},
		actorOrDefault(input.Actor),
	)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleUpdateSource(w http.ResponseWriter, r *http.Request) {
	var input sourceRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.store.UpdateSource(
		r.PathValue("id"),
		r.PathValue("factID"),
		r.PathValue("sourceID"),
		SourceInput{Name: input.Name, URL: input.URL, Kind: input.Kind, Claim: input.Claim, Quote: input.Quote},
		actorOrDefault(input.Actor),
	)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleDeleteSource(w http.ResponseWriter, r *http.Request) {
	actor := actorOrDefault(r.URL.Query().Get("actor"))
	view, err := s.store.DeleteSource(r.PathValue("id"), r.PathValue("factID"), r.PathValue("sourceID"), actor)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func actorOrDefault(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "值班编辑"
	}
	return actor
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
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
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func writeStoreError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrSourceMissing):
		status = http.StatusNotFound
	case errors.Is(err, ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, ErrInvalidInput):
		status = http.StatusUnprocessableEntity
	default:
		log.Printf("store error: %v", err)
	}
	writeError(w, status, err)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}
