package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 状态文件目录")
	webDir := flag.String("web", "web", "前端静态资源目录")
	flag.Parse()

	store, err := NewFileStore(*dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	server := NewServer(store, *webDir)

	fmt.Printf("多模型一致性仲裁服务已启动: http://localhost%s\n", *addr)
	fmt.Printf("数据目录: %s，前端目录: %s\n", *dataDir, *webDir)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		log.Fatalf("服务退出: %v", err)
	}
}
