package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataPath := flag.String("data", envOr("DATA_PATH", "data/app.json"), "JSON persistence path")
	flag.Parse()

	app, err := NewApp(*dataPath)
	if err != nil {
		log.Fatalf("初始化应用失败: %v", err)
	}
	handler := newServer(app)
	server := &http.Server{
		Addr:              *addr,
		Handler:           loggingMiddleware(handler),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("课程版本影响中心已启动，监听 %s", *addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务退出: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}

func newServer(app *App) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok", "model": localModelInfo(), "time": time.Now().UTC(),
		})
	})
	mux.HandleFunc("GET /api/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, app.Bootstrap())
	})
	mux.HandleFunc("POST /api/reviews", func(w http.ResponseWriter, r *http.Request) {
		var request SelectReviewRequest
		if err := readJSON(w, r, &request); err != nil {
			writeError(w, err)
			return
		}
		comparison, err := app.SelectReview(request)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, comparison)
	})
	mux.HandleFunc("GET /api/reviews/{id}", func(w http.ResponseWriter, r *http.Request) {
		comparison, err := app.ReviewComparison(r.PathValue("id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, comparison)
	})
	mux.HandleFunc("POST /api/reviews/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		var request ReviewActionRequest
		if err := readJSON(w, r, &request); err != nil {
			writeError(w, err)
			return
		}
		result, err := app.ApplyAction(r.PathValue("id"), request)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("POST /api/reviews/{id}/undo", func(w http.ResponseWriter, r *http.Request) {
		result, err := app.ApplyAction(r.PathValue("id"), ReviewActionRequest{Type: "undo"})
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("PATCH /api/tasks/{id}", updateTaskHandler(app))
	mux.HandleFunc("POST /api/tasks/{id}/status", updateTaskHandler(app))
	mux.HandleFunc("GET /api/mock/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, localModelInfo())
	})

	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServerFS(assets)
	mux.Handle("GET /static/", http.StripPrefix("/static/", fileServer))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		page, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			http.Error(w, "页面资源缺失", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	})
	return securityMiddleware(mux)
}

func updateTaskHandler(app *App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Status string `json:"status"`
		}
		if err := readJSON(w, r, &request); err != nil {
			writeError(w, err)
			return
		}
		result, err := app.UpdateTaskStatus(r.PathValue("id"), request.Status)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		return &AppError{Status: http.StatusBadRequest, Message: "请求内容不是有效 JSON"}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("写出响应失败: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		writeJSON(w, appErr.Status, map[string]string{"error": appErr.Message})
		return
	}
	log.Printf("内部错误: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "服务暂时不可用"})
}

func securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'")
		next.ServeHTTP(w, r)
	})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
