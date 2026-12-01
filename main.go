package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed data/tasks.json
var seedData []byte

//go:embed web
var webAssets embed.FS

func main() {
	dataPath := os.Getenv("TRACEBOARD_DATA")
	ts, err := loadStore(dataPath, seedData)
	if err != nil {
		log.Fatal(err)
	}

	webFS, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatal(err)
	}

	addr := os.Getenv("TRACEBOARD_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		log.Printf("Traceboard listening on http://localhost%s", addr)
	} else {
		log.Printf("Traceboard listening on http://%s", addr)
	}
	log.Fatal(http.ListenAndServe(addr, newMux(ts, webFS)))
}

func newMux(ts *store, webFS fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now()})
	})
	mux.HandleFunc("GET /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, ts.overview())
	})
	mux.HandleFunc("GET /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		view, ok := ts.taskView(r.PathValue("id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, apiError{Error: "未找到任务"})
			return
		}
		writeJSON(w, http.StatusOK, view)
	})
	mux.HandleFunc("POST /api/mock/run", func(w http.ResponseWriter, r *http.Request) {
		view, err := runMockScenario(ts)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, apiError{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, view)
	})

	fileServer := http.FileServer(http.FS(webFS))
	mux.Handle("GET /", fileServer)
	return withHeaders(mux)
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil && !errors.Is(err, http.ErrAbortHandler) {
		log.Printf("write json: %v", err)
	}
}
