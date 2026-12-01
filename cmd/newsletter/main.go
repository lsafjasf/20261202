package main

import (
	"flag"
	"log"
	"net/http"

	"newsletter/internal/httpapi"
	"newsletter/internal/llm"
	"newsletter/internal/service"
	"newsletter/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	data := flag.String("data", "data/newsletter.json", "JSON 内容文件路径")
	flag.Parse()

	svc, err := service.New(store.New(*data), llm.New())
	if err != nil {
		log.Fatalf("初始化服务失败: %v", err)
	}

	log.Printf("邮件简报编排工具已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, httpapi.New(svc)); err != nil {
		log.Fatal(err)
	}
}
