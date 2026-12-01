// Command anomalyexplainer runs the metric anomaly explanation workbench:
// a Go 1.24 standard-library HTTP server, JSON-file state and a native
// HTML/JavaScript frontend backed by a deterministic local mock model.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"anomalyexplainer/internal/api"
	"anomalyexplainer/internal/mock"
	"anomalyexplainer/internal/model"
	"anomalyexplainer/internal/seed"
	"anomalyexplainer/internal/store"
	"anomalyexplainer/web"
)

func main() {
	addr := envOr("ADDR", "")
	port := envOr("PORT", "")
	dataDir := envOr("DATA_DIR", "./data")

	flagAddr := flag.String("addr", addr, "HTTP listen address (overrides ADDR/PORT)")
	flagData := flag.String("data", dataDir, "directory for state.json and model-calls.jsonl")
	flag.Parse()

	listenAddr := resolveAddr(*flagAddr, port, ":8080")

	st, err := store.Open(*flagData)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	if !st.HasState() {
		initial := seed.BuildRaw()
		mm := mock.New()
		calls := mm.AnalyzeAll(initial)
		if err := st.Replace(initial); err != nil {
			log.Fatalf("seed state: %v", err)
		}
		for _, cr := range calls {
			_ = st.AppendCall(model.ModelCall{
				ID:        fmt.Sprintf("mc-seed-%d", time.Now().UnixNano()),
				At:        store.Now(),
				Model:     mm.Name(),
				Op:        cr.Op,
				Prompt:    cr.Prompt,
				Output:    cr.Output,
				TokensIn:  cr.TokensIn,
				TokensOut: cr.TokensOut,
				LatencyMS: cr.LatencyMS,
			})
		}
		log.Printf("seeded demo workspace into %s", *flagData)
	}

	server := &http.Server{
		Addr:              listenAddr,
		Handler:           api.New(st, mock.New(), web.Files).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("指标异常解释工具已启动：http://localhost%s （数据目录 %s，模型 %s）",
			listenAddr, *flagData, model.ModelName)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutdown signal received, draining...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func resolveAddr(flagAddr, port, fallback string) string {
	if flagAddr != "" {
		return flagAddr
	}
	if port != "" {
		return ":" + port
	}
	return fallback
}
