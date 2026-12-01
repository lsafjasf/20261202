package main

import (
	"flag"
	"log"
	"net/http"

	"iterationplanner/internal/api"
	"iterationplanner/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	webDir := flag.String("web", "web", "静态页面目录")
	flag.Parse()

	s, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化数据失败: %v", err)
	}

	handler := api.New(s, *webDir)
	log.Printf("迭代计划辅助服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
