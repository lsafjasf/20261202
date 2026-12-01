package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"metriccaliber/internal/seed"
	"metriccaliber/internal/server"
	"metriccaliber/internal/service"
	"metriccaliber/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP 监听地址")
	dataPath := flag.String("data", envOr("DATA_PATH", "data/db.json"), "JSON 数据文件路径")
	webDir := flag.String("web", envOr("WEB_DIR", "web"), "前端静态资源目录")
	flag.Parse()

	absData, err := filepath.Abs(*dataPath)
	if err != nil {
		log.Fatalf("解析数据路径失败: %v", err)
	}
	absWeb, err := filepath.Abs(*webDir)
	if err != nil {
		log.Fatalf("解析前端目录失败: %v", err)
	}

	db, err := store.Load(absData)
	if err != nil {
		log.Fatalf("加载数据失败: %v", err)
	}
	if err := seed.Seed(db); err != nil {
		log.Fatalf("初始化种子数据失败: %v", err)
	}

	svc := service.New(db)
	handler := server.New(db, svc, absWeb)

	log.Printf("指标口径变更分析服务已启动: http://localhost%s", *addr)
	log.Printf("数据文件: %s", absData)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("HTTP 服务退出: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
