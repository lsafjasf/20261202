package main

import (
	"log"
	"net/http"
	"os"

	"tasktpl/internal/api"
	"tasktpl/internal/store"
)

func main() {
	statePath := envOr("STATE_FILE", "data/state.json")
	webDir := envOr("WEB_DIR", "web")

	st, err := store.New(statePath)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	if err := st.Seed(store.SeedTasks()); err != nil {
		log.Fatalf("seed: %v", err)
	}

	mux := http.NewServeMux()
	handler := &api.Handler{Store: st}
	mux.Handle("/api/", http.StripPrefix("/api", handler.Routes()))
	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	addr := envOr("ADDR", ":8080")
	log.Printf("task template tool listening on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
