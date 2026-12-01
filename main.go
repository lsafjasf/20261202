package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"semanticcache/internal/cache"
	"semanticcache/internal/knowledge"
	"semanticcache/internal/store"
)

type server struct {
	svc  *cache.Service
	st   *store.Store
	know *knowledge.Knowledge
}

func main() {
	dataDir := env("DATA_DIR", "data")
	webDir := env("WEB_DIR", "web")

	know, err := knowledge.Load(filepath.Join(dataDir, "knowledge.json"))
	if err != nil {
		log.Fatalf("load knowledge: %v", err)
	}
	st, err := store.New(filepath.Join(dataDir, "runtime"))
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	srv := &server{svc: cache.New(st, know), st: st, know: know}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/query", srv.handleQuery)
	mux.HandleFunc("POST /api/invalidate", srv.handleInvalidate)
	mux.HandleFunc("GET /api/cache", srv.handleListCache)
	mux.HandleFunc("GET /api/audits", srv.handleListAudits)
	mux.HandleFunc("GET /api/meta", srv.handleMeta)
	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	addr := ":" + env("PORT", "8080")
	log.Printf("semantic cache server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *server) handleQuery(w http.ResponseWriter, r *http.Request) {
	var req store.QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	resp, err := s.svc.Answer(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleInvalidate(w http.ResponseWriter, r *http.Request) {
	var req store.InvalidateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.svc.Invalidate(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *server) handleListCache(w http.ResponseWriter, r *http.Request) {
	tenantID := r.URL.Query().Get("tenantId")
	entries := s.st.ListEntries()
	filtered := make([]*store.CacheEntry, 0, len(entries))
	for _, e := range entries {
		if tenantID != "" && e.TenantID != tenantID {
			continue
		}
		filtered = append(filtered, e)
	}
	writeJSON(w, http.StatusOK, filtered)
}

func (s *server) handleListAudits(w http.ResponseWriter, r *http.Request) {
	tenantID := r.URL.Query().Get("tenantId")
	events := s.st.ListAudits(tenantID, 200)
	writeJSON(w, http.StatusOK, events)
}

func (s *server) handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.know.File())
}
