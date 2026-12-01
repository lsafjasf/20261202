package main

import (
	"embed"
	"log/slog"
	"net/http"
	"os"
	"time"

	"meeting-agenda/internal/api"
	"meeting-agenda/internal/mockmodel"
	"meeting-agenda/internal/store"
)

//go:embed web
var webFS embed.FS

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	dataDir := envOr("DATA_DIR", "data")
	st, err := store.New(dataDir)
	if err != nil {
		logger.Error("failed to initialize JSON store", "err", err)
		os.Exit(1)
	}

	latency := 200 * time.Millisecond
	if ms := envOr("MOCK_LATENCY_MS", ""); ms != "" {
		if d, err := time.ParseDuration(ms + "ms"); err == nil {
			latency = d
		}
	}
	modelClient := mockmodel.New(logger, latency)

	srv := api.NewServer(st, modelClient, webFS, logger)
	addr := envOr("ADDR", ":8080")

	logger.Info("meeting agenda server starting",
		"addr", addr, "dataDir", dataDir, "model", "local-mock", "latencyMs", latency.Milliseconds())
	if err := http.ListenAndServe(addr, srv.Routes()); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
