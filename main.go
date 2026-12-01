package main

import (
	"flag"
	"log"
	"net/http"

	"promptlang/internal/config"
	"promptlang/internal/engine"
	"promptlang/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory containing registry.json and locale JSON files")
	flag.Parse()

	store, err := config.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	resolver := config.NewResolver(store)
	eng := engine.New()
	srv := server.New(store, resolver, eng)

	log.Printf("multilingual prompt admin listening on http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
