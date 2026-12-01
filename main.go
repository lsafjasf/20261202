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

	"handbook/internal/checker"
	"handbook/internal/httpapi"
	"handbook/internal/policy"
	"handbook/internal/service"
	"handbook/internal/store"
)

//go:embed web
var webFiles embed.FS

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	policyPath := envOrDefault("HANDBOOK_POLICY", "data/handbook.json")
	checksPath := envOrDefault("HANDBOOK_CHECKS", "data/checks.json")
	addr := envOrDefault("HANDBOOK_ADDR", ":8080")

	handbook, err := policy.Load(policyPath)
	if err != nil {
		logger.Error("load handbook policy", "error", err, "path", policyPath)
		os.Exit(1)
	}
	checks, err := store.OpenFile(checksPath)
	if err != nil {
		logger.Error("open check store", "error", err, "path", checksPath)
		os.Exit(1)
	}
	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		logger.Error("load web assets", "error", err)
		os.Exit(1)
	}

	svc := service.New(handbook, checker.NewMock(), checks)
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

	logger.Info("handbook checker started",
		"address", addr,
		"policy", handbook.Version,
		"policy_digest", handbook.Digest[:12],
		"checks", checksPath,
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
