package main

import (
	"flag"
	"log"
	"net/http"
	"strings"

	"triage/internal/api"
	"triage/internal/model"
	"triage/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/triage.json", "JSON 数据文件路径")
	webDir := flag.String("web", "web", "静态页面目录")
	flag.Parse()

	classifier := model.NewMockClassifier()
	st, err := store.New(*dataPath, classifier.Classify)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	mux := http.NewServeMux()
	apiHandler := api.NewServer(st).Routes()
	fileHandler := http.FileServer(http.Dir(*webDir))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		fileHandler.ServeHTTP(w, r)
	})

	log.Printf("内部请求分流服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
