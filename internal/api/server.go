// Package api 提供 HTTP JSON 接口与原生前端静态资源服务。
package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"formhelp/internal/engine"
	"formhelp/internal/mockgen"
	"formhelp/internal/model"
	"formhelp/internal/seed"
	"formhelp/internal/store"
)

// Server 聚合存储、Mock 模型与静态资源。
type Server struct {
	store *store.Store
	gen   *mockgen.Generator
	webFS fs.FS
	mux   *http.ServeMux
}

// New 创建 API 服务器并注册路由。
func New(st *store.Store, gen *mockgen.Generator, webFS fs.FS) *Server {
	s := &Server{store: st, gen: gen, webFS: webFS, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回带日志中间件的处理器。
func (s *Server) Handler() http.Handler {
	apiHandler := s.mux
	var staticHandler http.Handler = http.NotFoundHandler()
	if s.webFS != nil {
		staticHandler = http.FileServerFS(s.webFS)
	}
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		staticHandler.ServeHTTP(w, r)
	})
	return logging(root)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/logs/model", s.handleModelLogs)
	s.mux.HandleFunc("POST /api/reset", s.handleReset)

	s.mux.HandleFunc("POST /api/fields", s.handleCreateField)
	s.mux.HandleFunc("PUT /api/fields/{id}", s.handleUpdateField)
	s.mux.HandleFunc("PUT /api/fields/{id}/rules", s.handleUpdateRules)
	s.mux.HandleFunc("POST /api/fields/{id}/generate", s.handleGenerate)
	s.mux.HandleFunc("POST /api/fields/{id}/adopt", s.handleAdopt)
	s.mux.HandleFunc("PUT /api/fields/{id}/copy", s.handleSaveCopy)
	s.mux.HandleFunc("POST /api/fields/{id}/conflict/resolve", s.handleResolveConflict)

	s.mux.HandleFunc("POST /api/impact", s.handleImpact)
	s.mux.HandleFunc("POST /api/recompute", s.handleRecompute)

	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在："+r.Method+" "+r.URL.Path)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "model": mockgen.ModelName, "time": time.Now(),
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) handleModelLogs(w http.ResponseWriter, r *http.Request) {
	calls := s.store.ModelCalls()
	if r.URL.Query().Get("order") == "desc" {
		for i, j := 0, len(calls)-1; i < j; i, j = i+1, j-1 {
			calls[i], calls[j] = calls[j], calls[i]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"calls": calls, "total": len(calls)})
}

type createFieldRequest struct {
	engine.FieldInput
	Generate bool `json:"generate"`
}

func (s *Server) handleCreateField(w http.ResponseWriter, r *http.Request) {
	var req createFieldRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var calls []model.ModelCall
	err := s.store.Mutate(func(st *model.State) error {
		f, err := engine.CreateField(st, req.FieldInput, time.Now())
		if err != nil {
			return err
		}
		if req.Generate {
			calls = append(calls, engine.GenerateFor(st, f, s.gen))
		}
		return nil
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	s.appendCalls(calls)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "state": s.store.Snapshot()})
}

func (s *Server) handleUpdateField(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in engine.FieldInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.store.Mutate(func(st *model.State) error {
		_, err := engine.UpdateFieldMeta(st, id, in, time.Now())
		return err
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.store.Snapshot()})
}

type rulesRequest struct {
	Rules model.Rules `json:"rules"`
}

func (s *Server) handleUpdateRules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req rulesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var summary []string
	var impact model.ImpactReport
	err := s.store.Mutate(func(st *model.State) error {
		var err error
		summary, impact, err = engine.UpdateRules(st, id, req.Rules, time.Now())
		return err
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "summary": summary, "impact": impact, "state": s.store.Snapshot(),
	})
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var call model.ModelCall
	err := s.store.Mutate(func(st *model.State) error {
		f := engine.FindField(st, id)
		if f == nil {
			return engine.ErrFieldNotFound
		}
		call = engine.GenerateFor(st, f, s.gen)
		return nil
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	_ = s.store.AppendModelCall(call)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.store.Snapshot()})
}

func (s *Server) handleAdopt(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Mutate(func(st *model.State) error {
		_, err := engine.AdoptProposal(st, id)
		return err
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.store.Snapshot()})
}

type copyRequest struct {
	Help    string `json:"help"`
	Example string `json:"example"`
}

func (s *Server) handleSaveCopy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req copyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.store.Mutate(func(st *model.State) error {
		_, err := engine.SaveManualCopy(st, id, req.Help, req.Example)
		return err
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.store.Snapshot()})
}

type resolveRequest struct {
	Decision string `json:"decision"` // adopt | keep | edit
	Help     string `json:"help"`
	Example  string `json:"example"`
}

func (s *Server) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req resolveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.store.Mutate(func(st *model.State) error {
		switch req.Decision {
		case "adopt":
			_, err := engine.AdoptProposal(st, id)
			return err
		case "keep":
			_, err := engine.ResolveConflictKeep(st, id)
			return err
		case "edit":
			_, err := engine.SaveManualCopy(st, id, req.Help, req.Example)
			return err
		default:
			return errors.New("decision 必须是 adopt / keep / edit")
		}
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.store.Snapshot()})
}

type impactRequest struct {
	FieldID string `json:"fieldId"`
}

func (s *Server) handleImpact(w http.ResponseWriter, r *http.Request) {
	var req impactRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var report model.ImpactReport
	snap := s.store.Snapshot()
	report, err := engine.Analyze(snap, req.FieldID)
	if err != nil {
		writeMutateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

type recomputeRequest struct {
	ChangedFieldID string `json:"changedFieldId"`
}

func (s *Server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	var req recomputeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var result model.RecomputeResult
	var calls []model.ModelCall
	err := s.store.Mutate(func(st *model.State) error {
		var err error
		result, calls, err = engine.Recompute(st, req.ChangedFieldID, s.gen)
		return err
	})
	if err != nil {
		writeMutateError(w, err)
		return
	}
	s.appendCalls(calls)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": result, "state": s.store.Snapshot()})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetModelCalls(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.Replace(seed.DefaultState()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var calls []model.ModelCall
	if err := s.store.Mutate(func(st *model.State) error {
		calls = engine.Bootstrap(st, s.gen)
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.appendCalls(calls)
	log.Printf("工作区已重置为内置示例")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.store.Snapshot()})
}

func (s *Server) appendCalls(calls []model.ModelCall) {
	for _, c := range calls {
		if err := s.store.AppendModelCall(c); err != nil {
			log.Printf("追加模型调用日志失败: %v", err)
		}
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("请求 JSON 解析失败：" + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func writeMutateError(w http.ResponseWriter, err error) {
	if errors.Is(err, engine.ErrFieldNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}
