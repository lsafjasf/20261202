// Command focusreview runs the personal focus review web app: a Go 1.24
// standard-library HTTP server, JSON-file storage, and a framework-free
// HTML/JS frontend with a local rule-based mock analysis model.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"focusreview/internal/httpapi"
	"focusreview/internal/seed"
	"focusreview/internal/store"
	"focusreview/web"
)

func main() {
	addr := flag.String("addr", envOr("FOCUS_ADDR", envOr("PORT", ":8080")), "HTTP listen address")
	dataPath := flag.String("data", envOr("FOCUS_DATA", "data/store.json"), "JSON data file path")
	reset := flag.Bool("reset", envOr("FOCUS_RESET", "") == "1", "overwrite the data file with demo seed data on startup")
	seedOnly := flag.Bool("seed-only", false, "write demo seed data to the data file and exit")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	st, err := store.Open(*dataPath)
	if err != nil {
		logger.Error("打开数据文件失败", "err", err)
		os.Exit(1)
	}

	fileExisted := true
	if _, err := os.Stat(*dataPath); errors.Is(err, os.ErrNotExist) {
		fileExisted = false
	}
	if *reset || *seedOnly || !fileExisted {
		if err := st.ReplaceAll(seed.Build()); err != nil {
			logger.Error("写入示例数据失败", "err", err)
			os.Exit(1)
		}
		logger.Info("已写入本地示例数据", "path", *dataPath)
	}
	if *seedOnly {
		logger.Info("seed-only 完成，退出")
		return
	}

	srv := httpapi.New(st, web.Assets())
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("专注复盘应用已启动", "addr", *addr, "data", *dataPath, "url", "http://localhost"+*addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP 服务失败", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	logger.Info("收到退出信号，正在关闭服务…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Error("关闭服务超时", "err", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
