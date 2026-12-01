package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"time"
)

type server struct {
	store *Store
	mux   *http.ServeMux
}

func newServer(store *Store) *server {
	s := &server{store: store, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/threads", s.handleListThreads)
	s.mux.HandleFunc("GET /api/threads/{id}", s.handleGetThread)
	s.mux.HandleFunc("GET /api/threads/{id}/summary", s.handleGetSummary)
	s.mux.HandleFunc("POST /api/threads/{id}/summary", s.handleGenerateSummary)
	s.mux.HandleFunc("PUT /api/threads/{id}/summary", s.handleSaveSummary)
	s.mux.HandleFunc("POST /api/threads/{id}/summary/lock", s.handleLockSection)
	s.mux.HandleFunc("POST /api/threads/{id}/messages", s.handleNewMessage)
	s.mux.Handle("/", http.FileServer(http.Dir("static")))
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

type threadListEntry struct {
	ID           string `json:"id"`
	Subject      string `json:"subject"`
	MessageCount int    `json:"messageCount"`
}

func (s *server) handleListThreads(w http.ResponseWriter, r *http.Request) {
	threads, err := s.store.LoadThreads()
	if err != nil {
		writeErr(w, err)
		return
	}
	out := []threadListEntry{}
	for _, t := range threads {
		out = append(out, threadListEntry{ID: t.ID, Subject: t.Subject, MessageCount: len(t.Messages)})
	}
	writeJSON(w, http.StatusOK, out)
}

// messageView adds sentence splits so the UI can highlight a ref target.
type messageView struct {
	Message
	Sentences []string `json:"sentences"`
}

func (s *server) handleGetThread(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetThread(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	views := make([]messageView, 0, len(t.Messages))
	for _, m := range t.Messages {
		views = append(views, messageView{Message: m, Sentences: messageSentences(m)})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": t.ID, "subject": t.Subject, "messages": views,
	})
}

func (s *server) handleGetSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.store.LoadSummary(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// handleGenerateSummary regenerates the summary from the current thread,
// preserving locked sections of any previous summary.
func (s *server) handleGenerateSummary(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t, err := s.store.GetThread(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	prev, err := s.store.LoadSummary(id)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		writeErr(w, err)
		return
	}
	fresh := generateSummary(t)
	merged := mergeSummary(prev, fresh)
	if err := s.store.SaveSummary(merged); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, merged)
}

// handleSaveSummary persists user edits. Section keys/titles are normalized
// server-side; item text and lock flags come from the client.
func (s *server) handleSaveSummary(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var sum Summary
	if err := json.NewDecoder(r.Body).Decode(&sum); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	sum.ThreadID = id
	sum.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	normalizeSummary(&sum)
	if err := s.store.SaveSummary(&sum); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, &sum)
}

func (s *server) handleLockSection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Key    string `json:"key"`
		Locked bool   `json:"locked"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	sum, err := s.store.LoadSummary(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	found := false
	for i := range sum.Sections {
		if sum.Sections[i].Key == req.Key {
			sum.Sections[i].Locked = req.Locked
			found = true
		}
	}
	if !found {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown section key"})
		return
	}
	sum.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.store.SaveSummary(sum); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// handleNewMessage simulates a new reply arriving: it appends the message and
// regenerates only the unlocked sections.
func (s *server) handleNewMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var msg Message
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	msg.ThreadID = id
	if msg.ID == "" {
		msg.ID = "m-" + time.Now().UTC().Format("20060102150405")
	}
	if msg.SentAt == "" {
		msg.SentAt = time.Now().UTC().Format(time.RFC3339)
	}
	if err := s.store.AppendMessage(msg); err != nil {
		writeErr(w, err)
		return
	}
	t, err := s.store.GetThread(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	prev, _ := s.store.LoadSummary(id) // missing summary is fine
	merged := mergeSummary(prev, generateSummary(t))
	if err := s.store.SaveSummary(merged); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, merged)
}
