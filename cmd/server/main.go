package main

import (
	"flag"
	"log"
	"net/http"

	"duplicate-todos/internal/api"
	"duplicate-todos/internal/dedup"
	"duplicate-todos/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataPath := flag.String("data", "data/todos.json", "JSON data file path")
	webDir := flag.String("web", "web", "static web assets directory")
	flag.Parse()

	st, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	db := st.Snapshot()
	if len(db.Tasks) == 0 {
		log.Printf("seeding initial tasks into %s", *dataPath)
		if err := st.Mutate(func(d *store.Database) error {
			d.Tasks = seedTasks()
			return nil
		}); err != nil {
			log.Fatalf("seed: %v", err)
		}
	}

	svc := dedup.New(st)
	if _, err := svc.Scan(); err != nil {
		log.Fatalf("initial scan: %v", err)
	}

	mux := http.NewServeMux()
	api.New(st, svc).Register(mux)
	mux.Handle("GET /", http.FileServer(http.Dir(*webDir)))

	log.Printf("duplicate-todos listening on http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
