package main

import (
	"flag"
	"log"
	"net/http"

	"feedback2card/internal/api"
	"feedback2card/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/db.json", "JSON 数据文件路径")
	webDir := flag.String("web", "web", "静态页面目录")
	flag.Parse()

	st, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	mux := http.NewServeMux()
	api.NewHandler(st).Register(mux)
	mux.Handle("GET /", http.FileServer(http.Dir(*webDir)))

	log.Printf("用户反馈转需求卡工具已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
