package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"feedbackrewrite/internal/catalog"
	"feedbackrewrite/internal/httpapi"
	"feedbackrewrite/internal/rewrite"
	"feedbackrewrite/internal/service"
	"feedbackrewrite/internal/store"
)

//go:embed web
var webFiles embed.FS

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	catalogPath := envOrDefault("FEEDBACK_CATALOG", "data/catalog.json")
	dataPath := envOrDefault("FEEDBACK_DATA", "data/feedback.json")
	addr := envOrDefault("FEEDBACK_ADDR", ":8080")

	cat, err := catalog.Load(catalogPath)
	if err != nil {
		logger.Error("load catalog", "error", err, "path", catalogPath)
		os.Exit(1)
	}
	feedbackStore, err := store.OpenFile(dataPath)
	if err != nil {
		logger.Error("open feedback store", "error", err, "path", dataPath)
		os.Exit(1)
	}
	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		logger.Error("load web assets", "error", err)
		os.Exit(1)
	}

	svc := service.New(cat, rewrite.NewMock(), feedbackStore)
	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(svc, assets, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownSignal.Done()
		logger.Info("shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			logger.Error("shutdown server", "error", err)
		}
	}()

	logger.Info("feedback rewrite workbench started",
		"address", addr,
		"catalog", cat.Version,
		"model", cat.Model.Name,
		"data", dataPath,
	)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("serve", "error", err)
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
