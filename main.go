package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed web/*
var webAssets embed.FS

func main() {
	addr := flag.String("addr", ":8088", "HTTP listen address")
	dataPath := flag.String("data", "data/mock.json", "local mock dataset JSON")
	storePath := flag.String("store", "data/evaluations.json", "evaluation JSON store")
	minSamples := flag.Int("min-samples", 12, "minimum deduplicated samples for a conclusion")
	minModelDecisions := flag.Int("min-model-decisions", 3, "minimum decisions per anonymous model")
	minDimensionVotes := flag.Int("min-dimension-votes", 8, "minimum decided votes per dimension")
	flag.Parse()

	if *minSamples < 1 || *minModelDecisions < 1 || *minDimensionVotes < 1 {
		log.Fatal("sample thresholds must be positive")
	}
	library, err := LoadLibrary(*dataPath)
	if err != nil {
		log.Fatalf("load mock dataset: %v", err)
	}
	store, err := NewStore(*storePath)
	if err != nil {
		log.Fatalf("open evaluation store: %v", err)
	}
	web, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("open embedded web assets: %v", err)
	}
	config := SummaryConfig{
		RequiredSamples: *minSamples,
		ModelDecisions:  *minModelDecisions,
		DimensionVotes:  *minDimensionVotes,
	}
	app := NewApp(library, store, config, web)
	server := &http.Server{
		Addr:              *addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("盲评台已启动：%s（数据版本 %s）", displayURL(*addr), library.DatasetVersion())
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}
}

func displayURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
}
