package main

import (
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"newsroom/factdesk/internal/factcheck"
)

//go:embed web
var webFiles embed.FS

func main() {
	dataFile := envOr("DATA_FILE", "data/releases.json")
	addr := envOr("ADDR", ":8080")

	store, err := factcheck.NewStore(dataFile, factcheck.NewLocalMock())
	if err != nil {
		log.Fatalf("load store: %v", err)
	}
	static, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("mount web files: %v", err)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           factcheck.NewServer(store).Handler(static),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("FactDesk listening on http://localhost%s (data: %s)", addr, dataFile)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
