package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"trainingsupervision/internal/httpapi"
	"trainingsupervision/internal/store"
	"trainingsupervision/internal/supervision"
)

//go:embed all:web
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataFile := flag.String("data", "data/state.json", "JSON state file path")
	seed := flag.Bool("seed", false, "load local mock data on startup if state is empty")
	flag.Parse()

	st, err := store.New(*dataFile)
	if err != nil {
		log.Fatalf("打开状态文件失败: %v", err)
	}
	svc := supervision.New(st)

	if *seed && len(st.Snapshot().Students) == 0 {
		if err := svc.ResetSeed(); err != nil {
			log.Fatalf("初始化 mock 数据失败: %v", err)
		}
		log.Println("已载入本地 mock 数据")
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", httpapi.New(svc).Mux())

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(static)))

	log.Printf("培训进度督导服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
