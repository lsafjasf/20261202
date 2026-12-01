package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed static
var staticFiles embed.FS

type server struct {
	store *Store
}

func main() {
	store, err := NewStore(filepath.Join("data", "store.json"))
	if err != nil {
		log.Fatal(err)
	}
	app := &server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/bootstrap", app.handleBootstrap)
	mux.HandleFunc("GET /api/submissions", app.handleSubmissions)
	mux.HandleFunc("POST /api/submissions", app.handleCreateSubmission)
	mux.HandleFunc("POST /api/summaries/generate", app.handleGenerate)
	mux.HandleFunc("PUT /api/summaries/{id}", app.handleUpdateSummary)
	mux.HandleFunc("GET /api/drafts", app.handleDrafts)
	mux.HandleFunc("POST /api/drafts", app.handleCreateDraft)
	mux.HandleFunc("GET /api/drafts/{id}", app.handleDraft)
	mux.HandleFunc("DELETE /api/drafts/{id}", app.handleDeleteDraft)

	assets, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServer(http.FS(assets)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           requestLog(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("standup summary app listening on http://localhost:%s", port)
	log.Fatal(httpServer.ListenAndServe())
}

func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

func (s *server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Bootstrap(r.URL.Query().Get("date")))
}

func (s *server) handleSubmissions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Submissions(r.URL.Query().Get("date")))
}

func (s *server) handleCreateSubmission(w http.ResponseWriter, r *http.Request) {
	var input Submission
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Person = strings.TrimSpace(input.Person)
	input.Timezone = strings.TrimSpace(input.Timezone)
	input.Date = strings.TrimSpace(input.Date)
	input.Yesterday = cleanLines(input.Yesterday)
	input.Today = cleanLines(input.Today)
	if input.Person == "" {
		writeError(w, http.StatusBadRequest, "请填写汇报人")
		return
	}
	if input.Date == "" {
		writeError(w, http.StatusBadRequest, "请选择汇报日期")
		return
	}
	if input.Timezone == "" {
		input.Timezone = "Asia/Shanghai"
	}
	if len(input.Yesterday) == 0 && len(input.Today) == 0 && len(input.Blockers) == 0 {
		writeError(w, http.StatusBadRequest, "请至少填写一条进展、计划或阻塞")
		return
	}
	created, err := s.store.AddSubmission(input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var input GenerateRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	summary, err := s.store.Generate(strings.TrimSpace(input.Date))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *server) handleUpdateSummary(w http.ResponseWriter, r *http.Request) {
	var summary Summary
	if err := decodeJSON(r, &summary); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	summary.ID = r.PathValue("id")
	if summary.ID == "" {
		writeError(w, http.StatusBadRequest, "缺少摘要 ID")
		return
	}
	updated, err := s.store.UpdateSummary(summary)
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, "摘要不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *server) handleDrafts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Drafts())
}

func (s *server) handleCreateDraft(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DraftID string  `json:"draftId"`
		Title   string  `json:"title"`
		Summary Summary `json:"summary"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.Summary.ID == "" {
		latest, ok := s.store.LatestSummary(input.Summary.Date)
		if !ok {
			writeError(w, http.StatusBadRequest, "没有可保存的摘要")
			return
		}
		input.Summary = latest.Summary
	}
	draft, err := s.store.SaveDraft(input.Summary, input.DraftID, strings.TrimSpace(input.Title))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, draft)
}

func (s *server) handleDraft(w http.ResponseWriter, r *http.Request) {
	draft, err := s.store.Draft(r.PathValue("id"))
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, "草稿不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (s *server) handleDeleteDraft(w http.ResponseWriter, r *http.Request) {
	err := s.store.DeleteDraft(r.PathValue("id"))
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, "草稿不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func cleanLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	seen := map[string]bool{}
	for _, line := range lines {
		line = strings.TrimLeft(strings.TrimSpace(line), "-•")
		line = strings.TrimSpace(line)
		key := normalizeText(line)
		if line == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, line)
	}
	return out
}

func decodeJSON(r *http.Request, value any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	if err := decoder.Decode(value); err != nil {
		return errors.New("请求内容不是有效的 JSON")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
