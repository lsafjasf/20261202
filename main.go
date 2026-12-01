package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON state files")
	flag.Parse()

	store, err := NewStore(*dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	if _, err := store.LoadThreads(); err != nil {
		log.Fatalf("load threads: %v", err)
	}
	log.Printf("mail summary tool listening on http://%s (data: %s)", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, newServer(store)))
}
