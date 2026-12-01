package main

import (
	"flag"
	"log"
	"net/http"

	"expenseclassifier/internal/httpapi"
	"expenseclassifier/internal/service"
	"expenseclassifier/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	statePath := flag.String("state", "data/state.json", "JSON 状态文件路径")
	flag.Parse()

	st, err := store.Open(*statePath)
	if err != nil {
		log.Fatalf("打开状态文件失败: %v", err)
	}
	svc := service.New(st)
	srv := httpapi.New(svc)

	log.Printf("费用自动分类工具已启动: http://localhost%s (状态: %s)", *addr, *statePath)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
