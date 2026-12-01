package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"hypocheck/internal/api"
	"hypocheck/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("HYPOCHECK_ADDR", ":8080"), "HTTP 监听地址")
	dataDir := flag.String("data", envOr("HYPOCHECK_DATA", "data"), "JSON 状态目录")
	webDir := flag.String("web", envOr("HYPOCHECK_WEB", "web"), "静态页面目录")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("打开数据目录失败: %v", err)
	}

	server := &http.Server{
		Addr:    *addr,
		Handler: api.NewServer(st).Handler(*webDir),
	}
	log.Printf("预测假设检查工具已启动: http://localhost%s", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
