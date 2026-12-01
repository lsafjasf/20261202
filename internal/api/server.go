// Package api 提供内容审批工作流的 HTTP 接口，全部基于 Go 1.24 标准库。
package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"contentapproval/internal/store"
)

// Server 聚合存储与静态前端资源。
type Server struct {
	Store        *store.Store
	StaticFS     fs.FS
	MaxBodyBytes int64
}

// New 创建 API Server；staticFS 为嵌入的 web 目录子文件系统，可为 nil（测试）。
func New(st *store.Store, staticFS fs.FS) *Server {
	return &Server{Store: st, StaticFS: staticFS, MaxBodyBytes: 1 << 20}
}

// Routes 构建带日志与恢复中间件的路由。
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/articles", s.listArticles)
	mux.HandleFunc("POST /api/articles", s.createArticle)
	mux.HandleFunc("GET /api/articles/{id}", s.getArticle)
	mux.HandleFunc("PUT /api/articles/{id}", s.saveArticle)
	mux.HandleFunc("POST /api/articles/{id}/submit", s.submitArticle)
	mux.HandleFunc("POST /api/articles/{id}/reviews", s.addReview)
	mux.HandleFunc("POST /api/articles/{id}/rollback", s.rollback)
	mux.HandleFunc("GET /api/articles/{id}/analysis", s.getAnalysis)
	mux.HandleFunc("POST /api/reset", s.reset)

	if s.StaticFS != nil {
		mux.Handle("GET /", http.FileServer(http.FS(s.StaticFS)))
	}

	return recoverer(requestLogger(mux))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now()})
}

func (s *Server) listArticles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"articles": s.Store.List()})
}

func (s *Server) createArticle(w http.ResponseWriter, r *http.Request) {
	var in store.CreateInput
	if !decodeBody(w, r, &in, s.MaxBodyBytes) {
		return
	}
	a, err := s.Store.Create(in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"article": a})
}

func (s *Server) getArticle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a, err := s.Store.Get(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": a})
}

func (s *Server) saveArticle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in store.ContentInput
	if !decodeBody(w, r, &in, s.MaxBodyBytes) {
		return
	}
	a, conflict, err := s.Store.SaveContent(id, in, false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if conflict != nil {
		writeConflict(w, conflict)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": a})
}

func (s *Server) submitArticle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in store.ContentInput
	if !decodeBody(w, r, &in, s.MaxBodyBytes) {
		return
	}
	a, conflict, err := s.Store.SaveContent(id, in, true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if conflict != nil {
		writeConflict(w, conflict)
		return
	}
	analysis := a.Analyses[strconv.Itoa(a.VersionNo)]
	writeJSON(w, http.StatusOK, map[string]any{"article": a, "analysis": analysis})
}

func (s *Server) addReview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in store.ReviewInput
	if !decodeBody(w, r, &in, s.MaxBodyBytes) {
		return
	}
	review, conflict, err := s.Store.AddReview(id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if conflict != nil {
		writeConflict(w, conflict)
		return
	}
	a, err := s.Store.Get(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"review": review, "article": a})
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		TargetVersion int    `json:"targetVersion"`
		BaseRevision  int64  `json:"baseRevision"`
		Author        string `json:"author"`
		Note          string `json:"note"`
	}
	if !decodeBody(w, r, &in, s.MaxBodyBytes) {
		return
	}
	a, conflict, err := s.Store.Rollback(id, in.TargetVersion, in.BaseRevision, in.Author, in.Note)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if conflict != nil {
		writeConflict(w, conflict)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": a})
}

func (s *Server) getAnalysis(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a, err := s.Store.Get(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	key := r.URL.Query().Get("version")
	if key == "" {
		key = strconv.Itoa(a.VersionNo)
	}
	an, ok := a.Analyses[key]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error":   "analysis_not_found",
			"message": "版本 v" + key + " 尚未生成 AI 分析，请重新提交以生成",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"analysis": an})
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Store.ResetSeed(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "reset_failed", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- 辅助 ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any, max int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "bad_request", "message": "请求体不是合法 JSON: " + err.Error(),
		})
		return false
	}
	return true
}

func writeConflict(w http.ResponseWriter, c *store.Conflict) {
	writeJSON(w, http.StatusConflict, map[string]any{"error": "conflict", "message": "检测到并发修改，存在字段级冲突", "conflict": c})
}

func writeStoreError(w http.ResponseWriter, err error) {
	var ve *store.ValidationError
	if errors.As(err, &ve) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": ve.Code, "message": ve.Message})
		return
	}
	var se *store.StatusError
	if errors.As(err, &se) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": se.Code, "message": se.Message})
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found", "message": "文章不存在"})
		return
	}
	log.Printf("store error: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal", "message": err.Error()})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "panic", "message": "服务器内部错误"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
