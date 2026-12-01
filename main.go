package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	repo, err := OpenRepository("data/store.json")
	if err != nil {
		log.Fatalf("打开数据存储失败: %v", err)
	}
	s := &server{repo: repo}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/questions", s.handleQuestions)
	mux.HandleFunc("POST /api/submissions", s.handleSubmit)
	mux.HandleFunc("GET /api/submissions", s.handleListSubmissions)
	mux.HandleFunc("POST /api/submissions/{id}/rejudge", s.handleRejudge)
	mux.HandleFunc("GET /api/questions/{id}/rule", s.handleGetRule)
	mux.HandleFunc("PUT /api/questions/{id}/rule", s.handleUpdateRule)
	mux.HandleFunc("PUT /api/questions/{id}/visibility", s.handleVisibility)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "static/student.html")
	})
	mux.HandleFunc("GET /teacher", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "static/teacher.html")
	})
	addr := ":8090"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	log.Printf("学生页面: http://localhost%s/  教师页面: http://localhost%s/teacher", addr, addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
