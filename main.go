package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Broker fans out "refresh" events to all connected SSE clients so the UI
// re-sorts instantly when a new email arrives.
type Broker struct {
	mu      sync.Mutex
	clients map[chan struct{}]struct{}
}

func NewBroker() *Broker { return &Broker{clients: map[chan struct{}]struct{}{}} }

func (b *Broker) Subscribe() chan struct{} {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	b.clients[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *Broker) Unsubscribe(ch chan struct{}) {
	b.mu.Lock()
	delete(b.clients, ch)
	b.mu.Unlock()
}

func (b *Broker) Publish() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.clients {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

type Server struct {
	store  *Store
	broker *Broker
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) handleThreads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.store.List(r.URL.Query().Get("q")))
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var m Message
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if m.Subject == "" || m.From == "" {
		writeErr(w, http.StatusBadRequest, "subject and from are required")
		return
	}
	if m.Date.IsZero() {
		m.Date = time.Now()
	}
	t, changed, err := s.store.Ingest(m)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if changed {
		s.broker.Publish()
	}
	writeJSON(w, http.StatusOK, map[string]any{"thread": t, "changed": changed})
}

func (s *Server) handleOverride(w http.ResponseWriter, r *http.Request) {
	// /api/threads/{id}/override
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/threads/"), "/")
	if len(parts) != 2 || parts[1] != "override" {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	id := parts[0]
	switch r.Method {
	case http.MethodPut:
		var body struct {
			Priority Priority `json:"priority"`
			Reason   string   `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		switch body.Priority {
		case PriorityHigh, PriorityMedium, PriorityLow:
		default:
			writeErr(w, http.StatusBadRequest, "priority must be high|medium|low")
			return
		}
		t, err := s.store.SetOverride(id, body.Priority, body.Reason)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		s.broker.Publish()
		writeJSON(w, http.StatusOK, t)
	case http.MethodDelete:
		t, err := s.store.ClearOverride(id)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		s.broker.Publish()
		writeJSON(w, http.StatusOK, t)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch := s.broker.Subscribe()
	defer s.broker.Unsubscribe(ch)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			w.Write([]byte("data: refresh\n\n"))
			flusher.Flush()
		case <-time.After(25 * time.Second):
			w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}

func main() {
	store, err := NewStore("data.json")
	if err != nil {
		log.Fatalf("load store: %v", err)
	}
	srv := &Server{store: store, broker: NewBroker()}
	if len(store.List("")) == 0 {
		seed(store)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/threads", srv.handleThreads)
	mux.HandleFunc("/api/threads/", srv.handleOverride)
	mux.HandleFunc("/api/ingest", srv.handleIngest)
	mux.HandleFunc("/api/events", srv.handleEvents)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":" + getenv("PORT", "8080")
	log.Printf("listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
