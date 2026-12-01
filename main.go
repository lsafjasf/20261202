package main

import (
	"flag"
	"log"
	"net/http"

	"reqbreak/internal/server"
	"reqbreak/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/workspace.json", "JSON 数据文件路径")
	flag.Parse()

	st, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("打开数据文件失败: %v", err)
	}
	srv, err := server.New(st)
	if err != nil {
		log.Fatalf("初始化服务失败: %v", err)
	}
	log.Printf("需求拆解服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
