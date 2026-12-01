package main

import (
	"log"
	"net/http"
	"time"
)

func main() {
	store, err := OpenStore("data")
	if err != nil {
		log.Fatalf("打开数据目录失败: %v", err)
	}
	seed(store)

	srv := &server{store: store, model: mockModel{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/projects", srv.handleProjects)
	mux.HandleFunc("/api/projects/", srv.handleProject)
	mux.HandleFunc("/api/glossaries", srv.handleGlossaries)
	mux.HandleFunc("/api/glossaries/", srv.handleGlossary)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8080"
	log.Printf("术语统一工具已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// seed 在首次运行时写入演示术语表（含一对多译法）。
func seed(s *Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Glossaries) > 0 {
		return
	}
	terms := []Term{
		{ID: newID(), Source: "Apple", Targets: []Target{
			{Text: "苹果", Context: []string{"fruit", "eat", "pie", "orchard", "水果"}},
			{Text: "苹果公司", Context: []string{"iphone", "mac", "stock", "ceo", "公司", "手机"}},
		}, Note: "品牌名需按上下文区分"},
		{ID: newID(), Source: "server", Targets: []Target{
			{Text: "服务器", Context: []string{"cloud", "deploy", "api", "data", "网络", "部署"}},
			{Text: "服务员", Context: []string{"restaurant", "table", "order", "tip", "餐厅"}},
		}},
		{ID: newID(), Source: "cloud", Targets: []Target{
			{Text: "云", Context: []string{"computing", "server", "storage", "计算"}},
			{Text: "云朵", Context: []string{"sky", "rain", "weather", "天空"}},
		}},
		{ID: newID(), Source: "model", Targets: []Target{
			{Text: "模型"},
		}},
	}
	g := &Glossary{ID: newID(), Name: "演示术语表", Versions: []GlossaryVersion{
		{Version: 1, CreatedAt: time.Now(), Terms: terms},
	}}
	s.Glossaries[g.ID] = g
	if err := s.save(); err != nil {
		log.Printf("写入演示数据失败: %v", err)
	}
}
