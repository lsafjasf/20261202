package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"invoiceaudit/internal/server"
	"invoiceaudit/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataPath := flag.String("data", envOr("DATA_FILE", "data/invoices.json"), "JSON data file path")
	webDir := flag.String("web", envOr("WEB_DIR", "web"), "static web assets directory")
	flag.Parse()

	st, err := store.New(*dataPath)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", server.New(st).Handler())
	mux.Handle("/", http.FileServer(http.Dir(filepath.Clean(*webDir))))

	log.Printf("发票审核服务已启动: http://localhost%s (数据文件: %s)", *addr, *dataPath)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
