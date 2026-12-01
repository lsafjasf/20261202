// Command goalflow runs the quarterly goal decomposition review loop:
// Go 1.24 standard library HTTP server, JSON file storage and an embedded
// vanilla HTML/JavaScript front end with a local mock suggestion model.
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"goalflow/internal/httpapi"
	"goalflow/internal/service"
	"goalflow/internal/store"
)

//go:embed web
var webEmbed embed.FS

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8090"), "HTTP listen address")
	dataDir := flag.String("data", envOr("DATA_DIR", "data"), "directory for store.json and audit.jsonl")
	flag.Parse()

	absData, err := filepath.Abs(*dataDir)
	if err != nil {
		log.Fatalf("resolve data dir: %v", err)
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := service.New(st)
	if err := svc.BootstrapSeed(); err != nil {
		log.Fatalf("seed demo data: %v", err)
	}

	webFS, err := fs.Sub(webEmbed, "web")
	if err != nil {
		log.Fatalf("embedded web fs: %v", err)
	}
	srv := httpapi.New(svc, webFS)

	fmt.Printf("GoalFlow 季度目标拆解已启动\n")
	fmt.Printf("  页面:   http://localhost%s/\n", portSuffix(*addr))
	fmt.Printf("  数据:   %s/store.json\n", absData)
	fmt.Printf("  审计:   %s/audit.jsonl\n", absData)
	fmt.Printf("  重置:   POST /api/admin/reset\n")
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

func portSuffix(addr string) string {
	if len(addr) > 0 && addr[0] == ':' {
		return addr
	}
	return ":" + addr
}
