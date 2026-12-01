package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"delegationpanel/internal/api"
	"delegationpanel/internal/delegation"
	"delegationpanel/internal/webui"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataPath := flag.String("data", envOr("DATA_PATH", "data/state.json"), "JSON data file")
	flag.Parse()

	service, err := delegation.NewService(*dataPath)
	if err != nil {
		log.Fatalf("initialize service: %v", err)
	}
	handler := api.New(service, webui.Handler())
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("任务委派建议面板：http://localhost%s（数据：%s）", *addr, *dataPath)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
