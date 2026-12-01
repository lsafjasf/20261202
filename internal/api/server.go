// Package api implements the JSON HTTP API and serves the embedded native
// HTML/JavaScript frontend. It uses only the Go 1.24 standard library.
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"gapanalysis/internal/analyze"
	"gapanalysis/internal/model"
	"gapanalysis/internal/seed"
	"gapanalysis/internal/store"
)

// Server wires the store, mock advisor and HTTP routes.
type Server struct {
	store   *store.Store
	advisor *analyze.MockAdvisor
	mux     *http.ServeMux
}

// New creates an API server backed by the given store.
func New(st *store.Store) *Server {
	s := &Server{
		store:   st,
		advisor: analyze.NewMockAdvisor(),
		mux:     http.NewServeMux(),
	}
	s.routes()
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)

	s.mux.HandleFunc("POST /api/articles/import", s.handleArticleImport)
	s.mux.HandleFunc("POST /api/articles/{id}/decision", s.handleArticleDecision)

	s.mux.HandleFunc("POST /api/topics/import", s.handleTopicImport)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	s.mux.HandleFunc("POST /api/topics/{id}/not-applicable", s.handleTopicNA)
	s.mux.HandleFunc("POST /api/topics/{id}/activate", s.handleTopicActivate)

	s.mux.HandleFunc("POST /api/topics/merge", s.handleMerge)
	s.mux.HandleFunc("POST /api/merge-ops/{id}/undo", s.handleMergeUndo)
	s.mux.HandleFunc("POST /api/topics/{id}/split", s.handleSplit)
	s.mux.HandleFunc("POST /api/split-ops/{id}/undo", s.handleSplitUndo)

	s.mux.HandleFunc("POST /api/reports/recompute", s.handleRecompute)
	s.mux.HandleFunc("GET /api/reports", s.handleReports)
	s.mux.HandleFunc("GET /api/reports/{id}", s.handleReportGet)

	s.mux.HandleFunc("GET /api/audit", s.handleAudit)
	s.mux.HandleFunc("GET /api/model-calls", s.handleModelCalls)

	s.mux.HandleFunc("POST /api/demo/load", s.handleDemoLoad)
	s.mux.HandleFunc("POST /api/reset", s.handleReset)

	s.mux.Handle("GET /", frontendHandler())
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"model": analyze.MockModelName,
		"store": "json",
	})
}

type bootstrapResponse struct {
	State       *model.State            `json:"state"`
	Latest      *model.Report           `json:"latest"`
	ModelCalls  []model.ModelCallRecord `json:"modelCalls"`
	Departments []string                `json:"departments"`
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	var st *model.State
	s.store.View(func(cur *model.State) {
		cp := *cur
		st = &cp
	})
	latest, err := s.store.LatestReport()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, bootstrapResponse{
		State:       st,
		Latest:      latest,
		ModelCalls:  s.store.ReadModelCalls(60),
		Departments: departmentsOf(st),
	})
}

// SeedDemo replaces the workspace with the bundled sample data and produces
// the first report snapshot.
func (s *Server) SeedDemo() (*model.Report, error) {
	if err := s.store.ReplaceState(seed.Build()); err != nil {
		return nil, err
	}
	return s.recompute(analyze.TriggerDemoLoad, "载入内置示例数据并生成首版缺口报告")
}

// recompute builds a fresh report from the current state, persists an
// immutable snapshot and appends mock model call records. Old snapshots are
// never overwritten or deleted.
func (s *Server) recompute(trigger, detail string) (*model.Report, error) {
	var rep *model.Report
	s.store.View(func(st *model.State) {
		rep = analyze.BuildReport(st, trigger, detail, s.advisor)
	})
	if rep == nil {
		return nil, errors.New("report build failed")
	}
	if err := s.store.PersistSnapshot(rep); err != nil {
		return nil, err
	}
	if err := s.store.AppendModelCalls(rep.ModelCalls); err != nil {
		log.Printf("append model calls: %v", err)
	}
	return rep, nil
}

// addRecomputeAudit records a manual/system recompute in the audit trail.
func (s *Server) addRecomputeAudit(rep *model.Report) {
	_ = s.store.Mutate(func(st *model.State) error {
		s.store.AddAudit(rep.Trigger, "report", rep.ID,
			"重新计算缺口报告 #"+itoa(rep.Seq),
			rep.TriggerDetail,
			map[string]any{"reportId": rep.ID, "summary": rep.Summary})
		return nil
	})
}

func departmentsOf(st *model.State) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range st.Topics {
		d := strings.TrimSpace(t.Department)
		if d == "" {
			d = "未分配部门"
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "请求 JSON 解析失败: "+err.Error())
		return false
	}
	return true
}

func pathID(r *http.Request, name string) string {
	return r.PathValue(name)
}
