package main

import (
	"flag"
	"log"
	"net/http"

	"skillgap/internal/api"
	"skillgap/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	webDir := flag.String("web", "web", "静态页面目录")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	mux := http.NewServeMux()
	api.New(st).Register(mux)
	mux.Handle("GET /", http.FileServer(http.Dir(*webDir)))

	log.Printf("团队技能差距分析服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
