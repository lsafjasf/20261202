// Command contentapproval 启动无框架内容审批工作流：Go 标准库 HTTP API + 内嵌原生前端 + JSON 文件存储。
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"contentapproval/internal/api"
	"contentapproval/internal/store"
)

//go:embed all:web
var webFS embed.FS

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP 监听地址（也可用 ADDR 环境变量）")
	dataFile := flag.String("data", envOr("DATA_FILE", "data/store.json"), "JSON 状态文件路径（也可用 DATA_FILE 环境变量）")
	staticDir := flag.String("static", "", "可选：从磁盘目录提供前端（默认使用内嵌 web）")
	flag.Parse()

	st, err := store.Open(*dataFile)
	if err != nil {
		log.Fatalf("初始化 JSON 存储失败: %v", err)
	}

	var staticFS fs.FS
	if *staticDir != "" {
		staticFS = os.DirFS(*staticDir)
		log.Printf("前端资源目录: %s（磁盘模式）", *staticDir)
	} else {
		webSub, err := fs.Sub(webFS, "web")
		if err != nil {
			log.Fatalf("加载内嵌前端失败: %v", err)
		}
		staticFS = webSub
	}

	handler := api.New(st, staticFS).Routes()
	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("内容审批工作流已启动")
	log.Printf("  页面地址: http://localhost%s/", *addr)
	log.Printf("  接口根址: http://localhost%s/api/health", *addr)
	log.Printf("  数据文件: %s (JSON 文件存储，首次启动自动写入演示数据)", *dataFile)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务器退出: %v", err)
	}
}
