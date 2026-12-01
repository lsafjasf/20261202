// Command gapanalysis runs the content-topic gap analysis workbench:
// Go 1.24 standard library HTTP server, JSON file state, local mock model and
// a native HTML/JavaScript single-page frontend.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gapanalysis/internal/api"
	"gapanalysis/internal/store"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	dataDir := envOr("DATA_DIR", "data")
	addr := envOr("ADDR", ":8080")
	if port := os.Getenv("PORT"); port != "" && os.Getenv("ADDR") == "" {
		addr = ":" + port
	}

	st, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	srv := api.New(st)
	if st.WasNew() {
		rep, err := srv.SeedDemo()
		if err != nil {
			log.Printf("seed demo data failed: %v (server continues with empty state)", err)
		} else {
			log.Printf("seeded demo workspace: report %s (seq %d)", rep.ID, rep.Seq)
		}
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		log.Printf("内容主题缺口分析工作台已启动: http://localhost%s (data=%s)", addr, dataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-stop
	log.Printf("shutting down…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
