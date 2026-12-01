package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	store, err := OpenStore("data/store.json")
	if err != nil {
		log.Fatal(err)
	}
	srv := &Server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/extract", srv.handleExtract)
	mux.HandleFunc("POST /api/records", srv.handleCreate)
	mux.HandleFunc("GET /api/records", srv.handleList)
	mux.HandleFunc("/api/records/", srv.handleRecord)
	mux.HandleFunc("GET /api/topics", srv.handleTopics)
	mux.HandleFunc("GET /api/topics/", srv.handleMerged)
	mux.HandleFunc("GET /api/export", srv.handleExport)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}
	log.Println("decisionlog listening on http://localhost" + addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
