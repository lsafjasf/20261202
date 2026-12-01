package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/state.json", "课程状态 JSON 文件路径")
	webDir := flag.String("web", "web", "静态页面目录")
	seed := flag.Bool("seed", false, "数据为空时写入演示课程")
	flag.Parse()

	store := NewStore(*dataPath)
	if err := store.Load(); err != nil {
		log.Fatalf("加载状态文件失败: %v", err)
	}
	if *seed {
		if err := SeedDemo(store); err != nil {
			log.Fatalf("写入演示数据失败: %v", err)
		}
	}
	svc := NewService(store, NewGenerator())
	h := NewHandlers(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/courses", h.ListCourses)
	mux.HandleFunc("POST /api/courses", h.CreateCourse)
	mux.HandleFunc("GET /api/courses/{id}", h.GetCourse)
	mux.HandleFunc("POST /api/courses/{id}/chapters", h.AddChapter)
	mux.HandleFunc("PUT /api/courses/{id}/chapters/{chapId}", h.UpdateChapter)
	mux.HandleFunc("GET /api/courses/{id}/questions", h.ListQuestions)
	mux.HandleFunc("POST /api/courses/{id}/questions/generate", h.Generate)
	mux.HandleFunc("POST /api/courses/{id}/questions/regenerate", h.Regenerate)
	mux.HandleFunc("PUT /api/questions/{qid}", h.UpdateQuestion)
	mux.HandleFunc("DELETE /api/questions/{qid}", h.DeleteQuestion)
	mux.HandleFunc("GET /api/courses/{id}/papers", h.ListPapers)
	mux.HandleFunc("POST /api/courses/{id}/papers", h.CreatePaper)
	mux.HandleFunc("GET /api/papers/{pid}", h.GetPaper)
	mux.HandleFunc("DELETE /api/papers/{pid}", h.DeletePaper)

	absWeb, _ := filepath.Abs(*webDir)
	if _, err := os.Stat(filepath.Join(absWeb, "index.html")); err != nil {
		log.Printf("警告: 静态目录 %s 下未找到 index.html", absWeb)
	}
	mux.Handle("GET /", http.FileServer(http.Dir(absWeb)))

	log.Printf("课程测验生成器已启动: http://localhost%s (状态文件: %s)", *addr, *dataPath)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
