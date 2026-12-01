package main

import (
	"flag"
	"log"
	"net/http"

	"weeklyreport/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "./data", "directory for JSON data files")
	flag.Parse()

	handler, err := server.New(*dataDir)
	if err != nil {
		log.Fatalf("启动失败: %v", err)
	}

	log.Printf("周报草稿生成器已启动: http://localhost%s （数据目录: %s）", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("服务退出: %v", err)
	}
}
