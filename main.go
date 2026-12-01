package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
)

type server struct {
	store *Store
	mux   *http.ServeMux
}

func main() {
	store, err := OpenStore("data/store.json")
	if err != nil {
		log.Fatal(err)
	}
	s := &server{store: store, mux: http.NewServeMux()}
	s.routes()
	log.Println("listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", s.mux))
}

func (s *server) routes() {
	s.mux.Handle("/", http.FileServer(http.Dir("static")))
	s.mux.HandleFunc("GET /api/questions", s.handleList)
	s.mux.HandleFunc("POST /api/meetings/import", s.handleImport)
	s.mux.HandleFunc("POST /api/questions/{id}/answer", s.handleAnswer)
	s.mux.HandleFunc("POST /api/questions/{id}/close", s.handleClose)
	s.mux.HandleFunc("POST /api/questions/{id}/reopen", s.handleReopen)
	s.mux.HandleFunc("POST /api/questions/{id}/restore", s.handleRestore)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *server) handleList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListQuestions())
}

func (s *server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Content) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("title and content are required"))
		return
	}
	items := ExtractQuestions(req.Content)
	res, err := s.store.ImportMeeting(strings.TrimSpace(req.Title), req.Content, items)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Answer string `json:"answer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Answer(r.PathValue("id"), strings.TrimSpace(req.Answer)); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) handleClose(w http.ResponseWriter, r *http.Request) {
	s.simpleAction(w, r, s.store.Close)
}

func (s *server) handleReopen(w http.ResponseWriter, r *http.Request) {
	s.simpleAction(w, r, s.store.Reopen)
}

func (s *server) handleRestore(w http.ResponseWriter, r *http.Request) {
	s.simpleAction(w, r, s.store.Restore)
}

func (s *server) simpleAction(w http.ResponseWriter, r *http.Request, fn func(string) error) {
	if err := fn(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
