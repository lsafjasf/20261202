package main

import (
	"flag"
	"log"
	"net/http"
	"path/filepath"

	"titlecompare/internal/app"
	"titlecompare/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataFile := flag.String("data", "data/db.json", "JSON 数据文件路径")
	webDir := flag.String("web", "web", "静态页面目录")
	flag.Parse()

	absData, err := filepath.Abs(*dataFile)
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.New(absData)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	svc := app.New(st)
	handler := app.NewHandler(svc).Routes(*webDir)

	log.Printf("标题候选比较服务已启动: http://localhost%s (数据: %s)", *addr, absData)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
