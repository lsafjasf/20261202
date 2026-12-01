package main

import (
	"flag"
	"log"
	"net/http"

	"matchapp/internal/api"
	"matchapp/internal/service"
	"matchapp/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	webDir := flag.String("web", "web", "静态页面目录")
	flag.Parse()

	data := store.New(*dataDir)
	if err := data.Load(); err != nil {
		log.Fatalf("加载数据失败: %v", err)
	}
	svc := service.New(data)
	handler := api.New(svc, data).Routes(*webDir)

	log.Printf("候选人岗位匹配服务启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
