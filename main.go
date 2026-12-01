package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"account-capability-control/internal/catalog"
	"account-capability-control/internal/httpapi"
	"account-capability-control/internal/service"
	"account-capability-control/internal/store"
	"account-capability-control/web"
)

func main() {
	dataDir := env("DATA_DIR", "data")
	catalogPath := env("CATALOG_PATH", filepath.Join(dataDir, "catalog.json"))
	statePath := env("STATE_PATH", filepath.Join(dataDir, "state.json"))
	addr := env("ADDR", ":8080")

	cat, err := catalog.Load(catalogPath)
	if err != nil {
		log.Fatalf("load catalog: %v", err)
	}
	st, err := store.Open(statePath)
	if err != nil {
		log.Fatalf("open state: %v", err)
	}
	svc, err := service.New(st, cat)
	if err != nil {
		log.Fatalf("initialize service: %v", err)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(svc, web.Handler()).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		display := addr
		if strings.HasPrefix(addr, ":") {
			display = "localhost" + addr
		}
		log.Printf("account capability console: http://%s", display)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
