package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"groupcompare/internal/api"
	"groupcompare/internal/store"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 状态文件目录")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	srv := api.NewServer(st)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("静态资源加载失败: %v", err)
	}
	apiHandler := srv.Routes()
	fileHandler := http.FileServer(http.FS(static))
	root := http.NewServeMux()
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		fileHandler.ServeHTTP(w, r)
	})

	log.Printf("群组对比服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, root); err != nil {
		log.Fatal(err)
	}
}
