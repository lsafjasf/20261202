package main

import (
	"log"
	"net/http"
	"os"

	"briefgen/internal/httpapi"
	"briefgen/internal/service"
	"briefgen/internal/store"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}

	st, err := store.New(dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	svc := service.New(st)
	handler := httpapi.New(svc)

	mux := http.NewServeMux()
	handler.Register(mux)
	mux.Handle("GET /", http.FileServer(http.Dir("web")))

	log.Printf("搜索主题简报生成器已启动: http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
