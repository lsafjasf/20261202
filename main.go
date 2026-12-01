// Command csvquality runs the CSV data quality workbench: a Go 1.24
// standard-library HTTP server, JSON-file state, a native no-framework
// HTML/JS frontend and a deterministic local mock model.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"csvquality/internal/api"
	"csvquality/internal/mock"
	"csvquality/internal/seed"
	"csvquality/internal/store"
	"csvquality/web"
)

func main() {
	defaultAddr := envOr("ADDR", "")
	port := envOr("PORT", "")
	defaultData := envOr("DATA_DIR", "./data")

	addrFlag := flag.String("addr", defaultAddr, "HTTP listen address (overrides ADDR/PORT)")
	dataDir := flag.String("data", defaultData, "directory for state.json and audit.jsonl")
	flag.Parse()

	listenAddr := resolveAddr(*addrFlag, port, ":8080")

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	if st.DatasetCount() == 0 {
		if err := st.Replace(seed.BuildDemo()); err != nil {
			log.Fatalf("seed demo state: %v", err)
		}
		log.Printf("已写入内置示例数据集到 %s", *dataDir)
	}

	server := &http.Server{
		Addr:              listenAddr,
		Handler:           api.New(st, mock.New(), web.Files()).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("CSV 数据质量检查台已启动：http://%s （数据目录 %s，模型 %s）",
			listenAddr, *dataDir, mock.ModelName)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("收到退出信号，正在关闭服务...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅关闭失败：%v", err)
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
